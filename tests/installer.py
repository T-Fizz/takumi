import hashlib
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile
import zipfile


with tempfile.TemporaryDirectory() as tmp:
    root = Path(tmp)
    dest = root / "bin with spaces"
    dest.mkdir()
    env = dict(PATH=tmp+":"+os.environ["PATH"], HOME=tmp, TAKUMI_INSTALL_DIR=str(dest))
    for name, script in {"uname": 'case "$1" in -s) echo "${OS:-Linux}";; -m) echo amd64;; esac',
                         "curl": """
case "$*" in
  */latest*) echo https://github.com/T-Fizz/takumi/releases/tag/v1.0.3; exit;;
esac
while [ "$1" != -o ]; do url=$1; shift; done
case "$url" in */download/v*/checksums.txt|*/download/v*/takumi_*_linux_amd64.tar.gz) ;; *) exit 2;; esac
cp "$HOME/${url##*/}" "$2"
test -z "$INTERRUPT"
"""}.items():
        (root/name).write_text("#!/bin/sh\n"+script)
        (root/name).chmod(0o755)

    def archive(version, member="takumi"):
        file = root / f"takumi_{version}_linux_amd64.tar.gz"
        (root/"payload").write_text(version)
        with tarfile.open(file, "w:gz") as tar:
            tar.add(root/"payload", arcname=member)
        entry = hashlib.sha256(file.read_bytes()).hexdigest()+"  "+file.name+"\n"
        checks.write_text(entry)
        return file, entry

    def invoke(script="install.sh", success=True, **settings):
        result = subprocess.run(["sh", script], env=dict(env, **settings), capture_output=True)
        assert (result.returncode == 0) == success, result

    checks = root/"checksums.txt"
    (dest/"t").write_text("mine")
    archive("1.0.3")
    invoke()
    invoke()
    exe = dest/"takumi"
    assert exe.read_text() == "1.0.3"
    for manifest in ["", "bad  takumi_1.0.3_linux_amd64.tar.gz", checks.read_text()*2]:
        checks.write_text(manifest)
        invoke(success=False)
    file, _ = archive("1.0.3")
    file.write_bytes(b"corrupt")
    invoke(success=False)
    archive("1.0.3", "other/takumi")
    invoke(success=False)
    archive("1.0.3")
    invoke(success=False, INTERRUPT="1")
    invoke(success=False, OS="unsupported")
    invoke(success=False, TAKUMI_VERSION="../etc")
    assert exe.read_text() == "1.0.3"
    archive("1.0.4")
    invoke(TAKUMI_VERSION="v1.0.4")
    assert exe.read_text() == "1.0.4"
    invoke("uninstall.sh")
    assert not exe.exists() and (dest/"t").read_text() == "mine"
    exe.write_text("mine")
    invoke("uninstall.sh", False)
    invoke(success=False)
    assert exe.read_text() == "mine"
    (dest/"t").unlink()
    (dest/"t").symlink_to("other-takumi")
    exe.unlink()
    archive("1.0.3")
    invoke()
    invoke("uninstall.sh")
    assert os.readlink(dest/"t") == "other-takumi"
    with zipfile.ZipFile(root/"takumi_1.0.3_windows_amd64.zip", "w") as z:
        z.writestr("takumi.exe", b"MZfixture")
    with zipfile.ZipFile(z.filename) as z:
        assert z.namelist() == ["takumi.exe"] and z.read("takumi.exe").startswith(b"MZ")
    print("POSIX installer fixtures and synthetic Windows layout passed")
