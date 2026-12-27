"""Compare a proposed flat Wiki with an offline mirror without changing the mirror."""
from difflib import unified_diff
from pathlib import Path
import subprocess
import sys


def compare(mirror,preview):
    def read(*args):
        return subprocess.check_output(["git","--git-dir="+str(mirror),*args],text=True)
    names=set(read("ls-tree","--name-only","HEAD").splitlines())
    for page in sorted(preview.glob("*.md")):
        name=page.name
        old=read("show","HEAD:"+name) if name in names else ""
        yield from unified_diff(old.splitlines(True),page.read_text().splitlines(True),
                                fromfile="existing/"+name,tofile="proposed/"+name)


if __name__=="__main__":
    preview=Path(sys.argv[2])
    (preview.parent/"wiki.diff").write_text("".join(compare(Path(sys.argv[1]),preview)))
