"""Disposable history preview. Never writes refs to the source repository."""
import csv
import os
from pathlib import Path
import subprocess
import sys

from release import chain, git, releases


def invoke(*args,cwd=None,env=None):
    return subprocess.check_output(["git",*args],cwd=cwd,text=True,env=env).strip()


def preview(folder):
    root=Path(folder).resolve()
    root.mkdir(parents=True,exist_ok=False,mode=0o700)
    if git("rev-parse","--is-shallow-repository")!="false":
        raise ValueError("fetch full history before previewing")
    clone=root/"full.git"
    restore=root/"restored.git"
    subprocess.run(["git","clone","--mirror","--no-local",".",str(clone)],check=True)
    bundle=root/"all.bundle"
    def run(*args):
        return invoke(*args,cwd=clone)
    run("bundle","create",str(bundle),"--all")
    run("bundle","verify",str(bundle))
    subprocess.run(["git","clone","--mirror",str(bundle),str(restore)],check=True)
    refs=run("show-ref")
    (root/"refs.txt").write_text(refs+"\n")
    if refs!=invoke("show-ref",cwd=restore):
        raise ValueError("restore mismatch")
    invoke("fsck","--full",cwd=restore)
    # Prevent any push or fetch from this preview.
    run("config","--remove-section","remote.origin")
    invoke("config","--remove-section","remote.origin",cwd=restore)
    before=Path.cwd()
    try:
        os.chdir(clone)
        main=chain("refs/remotes/origin/main")
        tags=releases(main)
        release_count = len(tags)
        last_release = next(reversed(tags))
        if main[-1] not in tags:
            tags[main[-1]]="unreleased"
        (root/"authors.txt").write_text(git("shortlog","-sne","--all")+"\n")
        (root/"signatures.txt").write_text(git("log","--all","--format=%H %G?")+"\n")
        (root/"tags.txt").write_text(git("for-each-ref","--format=%(refname) %(objecttype) %(objectname) %(*objectname)","refs/tags")+"\n")
        links=set()
        for sha in git("rev-list","--all").splitlines():
            for entry in git("ls-tree","-r",sha).splitlines():
                if entry.startswith("160000"):
                    links.add(entry)
        (root/"gitlinks.txt").write_text("\n".join(sorted(links))+"\n")
        lfs=subprocess.run(["git","log","--all","-S","version https://git-lfs.github.com/spec/v1","--format=%H"],capture_output=True,text=True,check=True)
        (root/"lfs-pointers.txt").write_text(lfs.stdout or "No pointer changes detected in Git text history\n")
        parent=[]
        previous=None
        with (root/"mapping.csv").open("w") as output:
            table=csv.writer(output)
            table.writerow(["release","original","preview","tree","equal"])
            for sha,tag in tags.items():
                tree=git("rev-parse",sha+"^{tree}")
                authors=git("log","--format=%an <%ae>",previous+".."+sha if previous else sha)
                env=os.environ.copy()
                for key,fmt in [("NAME","%an"),("EMAIL","%ae"),("DATE","%aI")]:
                    env["GIT_AUTHOR_"+key]=git("show","-s","--format="+fmt,sha)
                    env["GIT_COMMITTER_"+key]=env["GIT_AUTHOR_"+key]
                title = f"Release {tag}" if tag != "unreleased" else "Stage changes since " + tags[last_release]
                author = env["GIT_AUTHOR_NAME"] + " <" + env["GIT_AUTHOR_EMAIL"] + ">"
                others = sorted(set(authors.splitlines()) - {author})
                msg = f"{title}\n\nOriginal-commit: {sha}"
                for person in others:
                    msg += "\nCo-authored-by: " + person
                commit=invoke("commit-tree",tree,*parent,"-m",msg,env=env)
                if git("rev-parse",commit+"^{tree}")!=tree:
                    raise ValueError("tree mismatch")
                table.writerow([tag,sha,commit,tree,"yes"])
                if sha == last_release:
                    release_tip = commit
                previous=sha
                parent=["-p",commit]
        git("update-ref","refs/heads/local-preview",commit,"0"*40)
        if git("rev-parse","local-preview^{tree}")!=git("rev-parse","origin/main^{tree}"):
            raise ValueError("tip mismatch")
        for line in refs.splitlines():
            oid,ref=line.split()
            if git("rev-parse",ref)!=oid:
                raise ValueError("source ref changed")
        # Keep the graph separate from all historical refs, including the original tags.
        clean = root / "releases.git"
        invoke("init", "--bare", "--initial-branch=main", str(clean))
        invoke("fetch", "--no-tags", "--no-write-fetch-head", str(clone),
               release_tip + ":refs/heads/main", commit + ":refs/heads/staging", cwd=clean)
        if invoke("rev-list", "--count", "main", cwd=clean) != str(release_count):
            raise ValueError("expected one commit per release")
        if invoke("rev-parse", "staging^{tree}", cwd=clean) != git("rev-parse", "origin/main^{tree}"):
            raise ValueError("staging tree mismatch")
        invoke("fsck", "--full", cwd=clean)
        print((root/"mapping.csv").read_text())
    finally:
        os.chdir(before)


if __name__=="__main__":
    preview(sys.argv[1])
