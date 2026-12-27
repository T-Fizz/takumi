"""Production adapter. Used only after the gated main workflow authorizes publication."""
import base64
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile

from archives import check
from release import git, chain, version


def require(value, msg):
    if not value:
        raise RuntimeError(msg)


def gh(*args, tap=False, data=None):
    env = {"PATH": os.environ["PATH"], "HOME": os.environ["HOME"],
           "GH_TOKEN": os.environ["TAP_TOKEN" if tap else "GH_TOKEN"],
           "GH_REPO": os.environ["GITHUB_REPOSITORY"]}
    return subprocess.check_output(["gh", *args], env=env, input=data)


def homebrew_formula(tag, files):
    """Use the current tap recipe even when reconciling an older release."""
    version(tag)
    recipe = Path(__file__).with_name("takumi.rb.in").read_text()
    recipe = recipe.replace("@VERSION@", tag[1:])
    for platform in ("darwin_amd64", "darwin_arm64", "linux_amd64", "linux_arm64"):
        name = f"takumi_{tag[1:]}_{platform}.tar.gz"
        digest = files.get(name, "")
        require(re.fullmatch(r"[0-9a-f]{64}", digest), "missing or invalid checksum: " + name)
        url = f"https://github.com/T-Fizz/takumi/releases/download/{tag}/{name}"
        recipe = recipe.replace(f"@{platform}_URL@", url)
        recipe = recipe.replace(f"@{platform}_SHA256@", digest)
        require(re.search(rf'url "{re.escape(url)}"\s+sha256 "{digest}"', recipe), "tap digest mismatch")
    require("@" not in recipe, "unresolved tap template field")
    return recipe.encode()


class GitHub:
    def __init__(self):
        require(os.environ.get("GITHUB_REF")=="refs/heads/main" and os.environ.get("GITHUB_ACTIONS")=="true",
                "only run in approved main workflow")
        self.repo=os.environ["GITHUB_REPOSITORY"]
        self.files={}
        self.releases={}
        self.duplicates=set()

    def refresh(self):
        subprocess.run(["git","fetch","origin","refs/heads/main:refs/remotes/origin/main","--tags"],check=True)
        items=json.loads(gh("api","--paginate","--slurp",f"repos/{self.repo}/releases?per_page=100"))
        for page in items:
            for item in page:
                name=item["tag_name"]
                if name in self.releases:
                    self.duplicates.add(name)
                else:
                    self.releases[name]=item

    def target(self,tag):
        version(tag)
        require(tag not in self.duplicates,"duplicate releases for "+tag)
        exists=git("tag","--list",tag)
        require(exists or tag not in self.releases,"release without a tag")
        return git("rev-parse","refs/tags/"+tag+"^{commit}") if exists else None

    def check(self,sha):
        require(sha in chain("origin/main"),"candidate off main")
        if sha==os.environ["TARGET"]:
            return  # Exact candidate already passed the reusable workflow
        # A coalesced run must wait for the older push's aggregate result.
        runs=json.loads(gh("api",f"repos/{self.repo}/commits/{sha}/check-runs?per_page=100"))
        require(runs["total_count"]<=100,"ambiguous checks")
        gates=[r for r in runs["check_runs"] if r["head_sha"]==sha and r["app"]["slug"]=="github-actions"
               and r["name"] in ("required","verify / required")]
        require(gates and all(r["conclusion"]=="success" for r in gates),"missing or failed checks on "+sha)

    def tag(self,tag,sha):
        gh("api",f"repos/{self.repo}/git/refs","-f","ref=refs/tags/"+tag,"-f","sha="+sha)
        subprocess.run(["git","fetch","origin","refs/tags/"+tag+":refs/tags/"+tag],check=True)

    def complete(self,tag,sha):
        info=self.releases.get(tag)
        if not info or info["draft"]:
            return False
        # Verify the same manifests on every retry, including a tap-only repair.
        require(not info["prerelease"] and info["tag_name"]==tag,"unexpected release")
        items={a["name"]:a for a in info["assets"]}
        require(len(items)==len(info["assets"]),"duplicate asset names")
        if tag not in self.files:
            self.prepare(tag,sha)
        assets=self.files[tag]
        require(set(items)<=assets.keys(),"unknown release asset")
        for name,asset in items.items():
            require(asset["state"]=="uploaded" and asset["digest"]=="sha256:"+assets[name],"asset mismatch: "+name)
        return set(items)==assets.keys()

    def prepare(self,tag,sha):
        # A separate clone prevents a historical checkout from replacing the running planner.
        with tempfile.TemporaryDirectory() as tmp:
            wd=Path(tmp)/"candidate"
            subprocess.run(["git","clone","--no-local","--no-checkout",".",wd],check=True)
            subprocess.run(["git","checkout","--detach",sha],cwd=wd,check=True)
            subprocess.run(["git","remote","set-url","origin","https://github.com/"+self.repo+".git"],cwd=wd,check=True)
            env={k:os.environ[k] for k in ("PATH","HOME","RUNNER_TEMP")}
            env.update(GORELEASER_CURRENT_TAG=tag,CGO_ENABLED="0")
            subprocess.run(["goreleaser","release","--clean","--skip=publish","--skip=validate"],env=env,cwd=wd,check=True)
            check(wd/"dist")
            version_text=subprocess.check_output([next((wd/"dist").glob("takumi_linux_amd64*/takumi")),"--version"],text=True)
            require(version_text.strip()=="takumi version "+tag[1:],"incorrect binary version")
            target=Path(os.environ["RUNNER_TEMP"])/tag
            shutil.copytree(wd/"dist",target)
            files={f.name:hashlib.sha256(f.read_bytes()).hexdigest() for f in target.iterdir()
                   if f.name=="checksums.txt" or f.name.endswith((".zip",".tar.gz"))}
            require(len(files)==6 and all(n=="checksums.txt" or n.startswith("takumi_"+tag[1:]+"_") for n in files),"invalid release filenames")
            self.files[tag]=files

    def resume(self,tag,sha):
        if tag not in self.files:
            self.prepare(tag,sha)
        if tag not in self.releases:
            notes=git("show","-s","--format=%s%n%n%an%n%(trailers:key=Co-authored-by)",sha)
            gh("release","create",tag,"--verify-tag","--draft","--title",tag,"--notes",notes)
            # A public tag lookup can miss an unpublished draft.
            pages=json.loads(gh("api","--paginate","--slurp",f"repos/{self.repo}/releases?per_page=100"))
            created,=[item for page in pages for item in page if item["tag_name"]==tag]
            require(created["draft"],"concurrent publication")
            self.releases[tag]=created
        route=f"repos/{self.repo}/releases/{self.releases[tag]['id']}"
        def read():
            result=json.loads(gh("api",route))
            require(result["tag_name"]==tag and not result["prerelease"],"release conflict")
            return result
        info=read()
        assets={entry["name"]:entry["digest"] for entry in info["assets"]}
        expected=self.files[tag]
        require(len(assets)==len(info["assets"]),"duplicate draft assets")
        require(all(name in expected and digest=="sha256:"+expected[name] for name,digest in assets.items()),"asset conflict")
        for name in sorted(expected.keys()-assets.keys()):
            gh("release","upload",tag,str(Path(os.environ["RUNNER_TEMP"])/tag/name))
        info=read()
        require({a["name"]:a["digest"] for a in info["assets"]}=={n:"sha256:"+d for n,d in expected.items()},"incomplete upload")
        if info["draft"]:
            gh("release","edit",tag,"--draft=false")
        self.releases[tag]=read()

    def tap(self,tag):
        repo=self.repo.split("/")[0]+"/homebrew-tap"
        route=f"repos/{repo}/contents/Formula/takumi.rb"
        current=json.loads(gh("api",route,tap=True))
        old=base64.b64decode(current["content"])
        formula=homebrew_formula(tag,self.files[tag])
        require(b'bin.install "takumi"' in formula and b'install_symlink' not in formula,"inspect tap installer")
        if old==formula:
            return
        prior,=re.findall(rb'^  version "([0-9.]+)"',old,re.M)
        if version("v"+prior.decode())>version(tag):
            return
        require(version("v"+prior.decode())<version(tag),"same-version tap mismatch")
        payload=dict(message="Update takumi "+tag,sha=current["sha"],content=base64.b64encode(formula).decode())
        gh("api","--method","PUT",route,"--input","-",tap=True,data=json.dumps(payload).encode())
        require(base64.b64decode(json.loads(gh("api",route,tap=True))["content"])==formula,"tap update failed")
