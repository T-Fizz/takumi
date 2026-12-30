"""Render the landing page and GitHub Wiki from repository Markdown."""
import argparse
from hashlib import sha256
from html import escape
import json
from pathlib import Path
import re
import tempfile
from urllib.parse import unquote, urlsplit

ROOT = Path(__file__).resolve().parents[1]
REPO = "https://github.com/T-Fizz/takumi"
MANIFEST = ".takumi-wiki.json"
LINK = re.compile(r"\]\(([^)\s]+)\)")
GUIDES = {
    "Get started": {
        "Install Takumi": "docs/user/getting-started.md",
        "Existing repositories": "docs/user/onboarding-existing-project.md",
        "Three-package demo": "examples/quickstart/README.md",
    },
    "Use Takumi": {
        "Command reference": "docs/user/commands.md",
        "Configuration": "docs/user/configuration.md",
        "YAML examples": "docs/user/config-reference.md",
        "Workspace packages": "docs/user/packages.md",
        "Affected packages": "docs/user/commands/takumi_affected.md",
        "Caching": "docs/user/cache.md",
        "Agent setup and MCP": "docs/user/ai-skills.md",
        "Troubleshooting": "docs/user/troubleshooting.md",
    },
    "Development": {
        "Contributing": "docs/dev/contributing.md",
        "Architecture": "docs/dev/architecture.md",
        "Diagrams": "docs/dev/architecture-diagram.md",
        "Go packages": "docs/dev/packages.md",
        "Testing": "docs/dev/testing.md",
        "Test cases": "docs/dev/test-improvements.md",
        "Benchmarks": "docs/dev/benchmarks.md",
        "Documentation": "docs/dev/documentation.md",
        "Releases": "docs/dev/releasing.md",
    },
}


def navigation(pages):
    sections = []
    for heading, guides in GUIDES.items():
        links = [f"- [{label}]({pages[Path(path)]})" for label, path in guides.items()]
        sections.append(f"## {heading}\n\n" + "\n".join(links))
    return "\n\n".join(sections) + "\n"


def title(path):
    return "-".join(path.with_suffix("").parts).replace("_","-").title()


def anchors(body):
    found=set()
    for line in body.splitlines():
        if re.match(r"^#+ ",line):
            slug=re.sub(r"[^\w -]", "",line.lstrip("# ").lower()).replace(" ","-")
            found.add(slug)
    return found


def generate(root=ROOT):
    sources=[Path("README.md"),Path("examples/quickstart/README.md")]
    sources+=sorted(p.relative_to(root) for p in (root/"docs").rglob("*.md"))
    pages={path:title(path) for path in sources}
    if len({n.casefold() for n in pages.values()})!=len(pages):
        raise ValueError("duplicate wiki title")
    content={p:(root/p).read_text() for p in pages}
    result={}
    for path,body in content.items():
        def rewrite(m):
            url=urlsplit(m[1])
            if url.scheme in ("https","http","mailto"):
                return m[0]
            if url.scheme or url.netloc:
                raise ValueError(m[1])
            target=(root/path.parent/unquote(url.path)).resolve().relative_to(root) if url.path else path
            if not (root/target).exists():
                raise ValueError(f"{path} missing {target}")
            if url.fragment and unquote(url.fragment) not in anchors(content.get(target,"")):
                raise ValueError(f"{path} missing anchor {m[1]}")
            if target in pages:
                link=pages[target]
            else:
                kind="tree" if (root/target).is_dir() else "blob"
                link=f"{REPO}/{kind}/main/{target}"
            return "]("+link+("#"+url.fragment if url.fragment else "")+")"
        result[pages[path]+".md"]="[All guides](Home)\n\n"+LINK.sub(rewrite,body)
    # Keep older wiki links working after moving guides into subdirectories.
    for alias,slug in [("Ai-Skills","docs/user/ai-skills.md"),("AI-Agent-Setup","docs/user/ai-skills.md"),
                       ("Benchmarks","docs/dev/benchmarks.md"),("Getting-Started","docs/user/getting-started.md")]:
        result[alias+".md"]=result[pages[Path(slug)]+".md"]
    for original in sources:
        if original.parent in (Path("docs/user"),Path("docs/dev")) and original.stem!="packages":
            result[title(Path(original.name))+".md"]=result[pages[original]+".md"]
    result["Packages.md"]="[Workspace packages](Docs-User-Packages) · [Go packages](Docs-Dev-Packages)\n"
    menu = navigation(pages)
    result["_Sidebar.md"] = "[Takumi](Home)\n\n" + menu
    intro = content[Path("README.md")].splitlines()[2]
    result["Home.md"] = f"# [Takumi](Readme)\n\n{intro}\n\n{menu}"
    for name,body in result.items():
        for link in LINK.findall(body):
            if not urlsplit(link).scheme and link.partition("#")[0]+".md" not in result:
                raise ValueError(f"{name} invalid link {link}")
    return result


def sync(folder,pages):
    folder.mkdir(exist_ok=True,parents=True)
    manifest=folder/MANIFEST
    if folder.is_symlink() or manifest.is_symlink():
        raise ValueError("unsafe manifest")
    old=json.loads(manifest.read_text()) if manifest.exists() else {}
    allowed=re.compile(r"[\w.-]+\.md")
    existing={p.name.casefold():p.name for p in folder.iterdir()}
    if len(existing)!=len(list(folder.iterdir())) or len(set(n.casefold() for n in pages))!=len(pages):
        raise ValueError("case collision")
    for name in old.keys()|pages.keys():
        if not allowed.fullmatch(name):
            raise ValueError("invalid managed name")
        path=folder/name
        if path.is_symlink() or name.casefold() in existing and existing[name.casefold()]!=name:
            raise ValueError("unsafe target "+name)
        if path.exists() and (name not in old or sha256(path.read_bytes()).hexdigest()!=old[name]):
            raise ValueError("manually maintained or edited "+name)
    for name in old.keys()-pages.keys():
        (folder/name).unlink(missing_ok=True)
    for name,body in pages.items():
        (folder/name).write_bytes(body.encode())
    manifest.write_text(json.dumps({n:sha256(b.encode()).hexdigest() for n,b in pages.items()},sort_keys=True,indent=2)+"\n")


def landing():
    readme=(ROOT/"README.md").read_text()
    intro = readme.splitlines()[2].strip("*").replace("`", "")
    install,=re.findall(r"^brew install [^\n]+",readme,re.M)[:1]
    commands=re.search(r"\x60\x60\x60sh\n(git clone[^\x60]+)\x60\x60\x60",readme)[1].strip()
    output=re.search(r"\x60\x60\x60text\n([^\x60]+)\x60\x60\x60",readme)[1].strip()
    return f"""<!doctype html>
<html lang="en"><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Takumi · One test command across your repos</title>
<meta name="description" content="Give each repository its own commands, dependencies and agent instructions. Try a cached build in a temporary Git repo.">
<meta property="og:title" content="Takumi · Install once, configure each repo">
<meta property="og:type" content="website">
<meta property="og:url" content="{REPO}">
<meta property="og:description" content="{escape(intro)}">
<meta name="twitter:card" content="summary_large_image">
<meta property="og:image" content="https://opengraph.githubassets.com/1/T-Fizz/takumi">
<style>
body{{margin:auto;padding:5vw;max-width:62rem;font:1.12rem/1.55 system-ui;color:#1b2d27;background:#f7f6ef}}
header,nav{{display:flex;gap:1.3rem;flex-wrap:wrap;align-items:center}}
header{{justify-content:space-between;border-bottom:1px solid #a6b1ab;padding-bottom:1em}}
h1{{font:5rem/1 Georgia,serif;font-size:clamp(2.5rem,7vw,5rem);max-width:16ch;letter-spacing:-.04em;margin:.6em 0 .3em}}
a{{color:#14604b;text-underline-offset:.2em}}a:focus-visible{{outline:3px solid #ad421f}}
pre{{padding:1em;background:#132f29;color:#f7f6ef;white-space:pre-wrap;overflow-wrap:anywhere;font:1rem/1.6 monospace}}
section{{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,22rem),1fr));gap:2em}}
article{{min-width:0}}p{{max-width:60ch}}strong{{font-size:1.35rem}}
</style>
<header><strong>匠 Takumi</strong><nav><a href="#demo">Try the demo</a><a href="{REPO}">GitHub</a><a href="{REPO}/blob/main/CONTRIBUTING.md">Contribute</a></nav></header>
<main><h1>One test command across your repos</h1>
<p>Set test commands once per repo. Run <code>takumi test</code> in the service, then again in the client. Each checkout uses its own commands, logs and cache.</p>
<pre>{escape(install)}</pre>
<p>macOS or Linux with Homebrew. <a href="{REPO}/blob/main/docs/user/getting-started.md">Initialize your first repo</a></p>
<section id="demo"><article><h2>Try an isolated build</h2>
<p>With Takumi installed, use Git 2.28+ and a POSIX shell. The example runs in a temporary directory.</p>
<pre>{escape(commands)}</pre></article>
<article><h2>Change one library</h2>
<p>The app depends on the shared library. The third package builds independently. The demo verifies each step with an execution log.</p>
<pre>{escape(output)}</pre>
<a href="{REPO}/tree/main/examples/quickstart">Read the example</a></article></section>
<p><a href="{REPO}/blob/main/docs/user/cache.md">How caching works</a> · <a href="{REPO}/contribute">Good first issues</a></p>
<nav><a href="{REPO}">Star Takumi on GitHub</a><a href="{REPO}/issues/new/choose">Report a problem</a></nav></main></html>"""


if __name__ == "__main__":
    parser=argparse.ArgumentParser()
    parser.add_argument("--check",action="store_true")
    parser.add_argument("--wiki",type=Path)
    parser.add_argument("--pages",type=Path)
    args=parser.parse_args()
    pages=generate()
    if args.wiki:
        sync(args.wiki,pages)
    site=landing()
    if args.pages:
        args.pages.mkdir(exist_ok=True,parents=True)
        (args.pages/"index.html").write_text(site)
    if args.check:
        with tempfile.TemporaryDirectory() as d:
            sync(Path(d),pages)
            sync(Path(d),generate())
            if site!=landing():
                raise ValueError("non-repeatable landing page")
    print(f"Validated {len(pages)} wiki pages and landing page")
