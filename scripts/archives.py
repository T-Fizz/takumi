"""Check all five local GoReleaser artifacts, including the Windows executable."""
from pathlib import Path
import hashlib
import tarfile
import zipfile
import sys


def check(folder):
    sums = (folder / "checksums.txt").read_text().splitlines()
    for platform in ("linux_amd64", "linux_arm64", "darwin_amd64", "darwin_arm64", "windows_amd64"):
        windows = platform.startswith("windows")
        ext = ".zip" if windows else ".tar.gz"
        file, = folder.glob("takumi_*_"+platform+ext)
        digest, = [line.split()[0] for line in sums if line.split()[1:] == [file.name]]
        if digest != hashlib.sha256(file.read_bytes()).hexdigest():
            raise ValueError(file)
        if windows:
            with zipfile.ZipFile(file) as bundle:
                if bundle.namelist().count("takumi.exe") != 1 or bundle.read("takumi.exe")[:2] != b"MZ":
                    raise ValueError(file)
        else:
            with tarfile.open(file) as bundle:
                if bundle.getnames().count("takumi") != 1 or not bundle.getmember("takumi").isfile():
                    raise ValueError(file)
        print("verified",file.name)


if __name__=="__main__":
    check(Path(sys.argv[1]))
