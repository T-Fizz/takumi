"""Install the stable main release for Glama or check a local binary or Linux archive in CI."""
import argparse
import hashlib
import io
import json
import platform
import re
import subprocess
import tarfile
import tempfile
from pathlib import Path
from urllib.request import urlopen


REPO = "T-Fizz/takumi"
TOOLS = {
    "takumi_status", "takumi_graph", "takumi_validate",
    "takumi_affected", "takumi_build", "takumi_test",
    "takumi_env_setup", "takumi_env_clean",
}


def github(path):
    with urlopen(f"https://api.github.com/repos/{REPO}/{path}", timeout=30) as response:
        return json.load(response)


def stable_asset(arch):
    release = github("releases/latest")
    tag = release["tag_name"]
    if release["draft"] or release["prerelease"] or not re.fullmatch(r"v\d+\.\d+\.\d+", tag):
        raise ValueError(f"Expected a stable release, got {tag!r}")
    # Resolve the tag itself. GitHub's target_commitish may just be a branch name.
    commit = github(f"commits/{tag}")["sha"]
    if commit != github("commits/main")["sha"]:
        raise ValueError(f"{tag} does not point to the current main commit")
    version = tag[1:]
    name = f"takumi_{version}_linux_{arch}.tar.gz"
    matches = [a for a in release["assets"] if a["name"] == name and a["state"] == "uploaded"]
    if len(matches) != 1:
        raise ValueError(f"Expected one uploaded {name}")
    url = f"https://github.com/{REPO}/releases/download/{tag}/{name}"
    return version, url, matches[0]["digest"]


def check_tools(binary, version):
    messages = [
        {"id": 1, "method": "initialize", "params": {
            "protocolVersion": "2024-11-05", "capabilities": {},
            "clientInfo": {"name": "release-check", "version": "1"},
        }},
        {"method": "notifications/initialized"},
        {"id": 2, "method": "tools/list", "params": {}},
    ]
    payload = "".join(json.dumps({"jsonrpc": "2.0", **msg}) + "\n" for msg in messages)
    # Glama must discover the built-ins even without a configured workspace.
    with tempfile.TemporaryDirectory() as empty:
        output = subprocess.check_output(
            [binary.resolve(), "mcp", "serve"], cwd=empty, input=payload, text=True, timeout=15,
        )
    replies = {m["id"]: m for m in map(json.loads, output.splitlines()) if "id" in m}
    for request_id in (1, 2):
        if "result" not in replies.get(request_id, {}):
            raise ValueError(f"Failed MCP request {request_id}: {replies.get(request_id)}")
    info = replies[1]["result"].get("serverInfo", {})
    if info.get("name") != "takumi" or info.get("version") != version:
        raise ValueError(f"Expected MCP server takumi {version}, got {info}")
    if "tools" not in replies[1]["result"]["capabilities"]:
        raise ValueError("MCP server did not advertise tools")
    tools = replies[2]["result"]["tools"]
    names = [t["name"] for t in tools]
    if len(names) != len(set(names)) or set(names) != TOOLS:
        raise ValueError(f"Unexpected MCP tools: {names}")
    for tool in tools:
        if not tool.get("description", "").strip() or tool.get("inputSchema", {}).get("type") != "object":
            raise ValueError(f"Incomplete definition for {tool['name']}")
    print("Verified MCP tools:", ", ".join(sorted(names)))


def install(data, directory, version=None):
    binary = directory / "takumi"
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as archive:
        member = archive.getmember("takumi")
        if not member.isfile():
            raise ValueError("Expected a regular takumi executable")
        with binary.open("xb") as output:
            output.write(archive.extractfile(member).read())
    binary.chmod(0o755)
    check_binary(binary, version)


def check_binary(binary, version=None):
    actual = subprocess.check_output([binary.resolve(), "--version"], text=True, timeout=10).strip()
    match = re.fullmatch(r"takumi version (\S+)", actual)
    if not match or (version and match[1] != version):
        raise ValueError(f"Unexpected CLI version: {actual!r} (expected {version or 'a build version'})")
    print(actual)
    check_tools(binary, match[1])


def install_stable(arch):
    version, url, digest = stable_asset(arch)
    with urlopen(url, timeout=60) as response:
        data = response.read()
    if "sha256:" + hashlib.sha256(data).hexdigest() != digest:
        raise ValueError(f"Checksum mismatch for {url}")
    install(data, Path.cwd(), version)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--binary", type=Path, metavar="EXECUTABLE")
    mode.add_argument("--check", type=Path, metavar="ARCHIVE")
    mode.add_argument("--install", action="store_true")
    args = parser.parse_args()
    if args.binary:
        check_binary(args.binary)
        return
    if args.check:
        with tempfile.TemporaryDirectory() as tmp:
            install(args.check.read_bytes(), Path(tmp))
        return

    arch = {"x86_64": "amd64", "aarch64": "arm64"}.get(platform.machine())
    if not arch or platform.system() != "Linux":
        parser.error("--install requires Linux amd64 or arm64")
    install_stable(arch)


if __name__ == "__main__":
    main()
