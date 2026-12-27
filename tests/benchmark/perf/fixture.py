"""Synthetic discovery pilot. Trusted setup and grading run as separate processes."""
import json
from pathlib import Path
import subprocess
import sys

if sys.argv[1] == "mcp":
    messages = [
        ("initialize", {"protocolVersion": "2024-11-05", "capabilities": {}, "clientInfo": {"name": "pilot", "version": "1"}}),
        ("notifications/initialized", {}), ("tools/list", {}),
        ("tools/call", {"name": "takumi_status", "arguments": {}})]
    requests = []
    for i, (method, params) in enumerate(messages):
        req = dict(jsonrpc="2.0", method=method, params=params)
        if i != 1:
            req["id"] = i
        requests.append(json.dumps(req))
    reply = subprocess.check_output(["takumi", "mcp", "serve"], cwd="/tmp/ws",
                                    input="\n".join(requests)+"\n", text=True, timeout=12)
    init, listing, status = [json.loads(line)["result"] for line in reply.splitlines()]
    assert init["protocolVersion"] and any(t["name"] == "takumi_status" for t in listing["tools"])
    assert not status.get("isError") and "shared" in str(status["content"])
    print(status["content"])
    sys.exit()

scenario, lang, arm = sys.argv[1:]
root = Path("/tmp/ws")
suffix, original, fixed, feature = {
    "go": ("go", 'package app\nvar port int = "80"', 'package app\nvar port int = 80', 'func Double(x int) int { return x * 2 }'),
    "python": ("py", 'port = 80 + "0"', 'port = 80', 'def double(x): return x * 2'),
    "ts": ("ts", 'const port: number = "80";', 'const port: number = 80;', 'function double(x: number) { return x * 2; }'),
    "rust": ("rs", 'const PORT: i32 = "80";', 'const PORT: i32 = 80;', 'fn double(x: i32) -> i32 { x * 2 }'),
    "java": ("java", 'class App { int port = "80"; }', 'class App { int port = 80; }', 'class MathUtil { static int twice(int x) { return x * 2; } }')
}[lang]
tasks = {
    "fix-build-error": ("Repair app/port." + suffix + " using the canonical port assignment from shared/port." + suffix + ". Return fixed.", "fixed"),
    "scoped-rebuild": ("shared changed. Build only shared and its consumer. Return their names sorted.", "app shared"),
    "understand-structure": ("Return all package names sorted, separated by spaces.", "app shared unrelated"),
    "find-utility": ("Return the relative path of the existing doubling utility.", "shared/math." + suffix),
    "implement-feature": ("Expose the existing doubling utility by copying it verbatim to app/math." + suffix + ". Return implemented.", "implemented")}
prompt, expected = tasks[scenario]
files = {"shared/port."+suffix: fixed, "shared/math."+suffix: feature,
         "app/port."+suffix: original if scenario == "fix-build-error" else fixed,
         "unrelated/port."+suffix: fixed}
packages = ("shared", "app", "unrelated")
if arm == "grade":
    if scenario == "fix-build-error":
        files["app/port."+suffix] = fixed
    if scenario == "implement-feature":
        files["app/math."+suffix] = feature
    ok = sys.stdin.read().strip() == expected
    for path, value in files.items():
        file = root / path
        ok &= file.is_file() and not file.is_symlink() and file.stat().st_size == len((value+"\n").encode()) and file.read_bytes() == (value+"\n").encode()
    if scenario == "scoped-rebuild":
        ok &= {p for p in packages if (root/p/"built").exists()} == {"shared", "app"}
    print("pass" if ok else "incorrect")
    sys.exit()

root.mkdir()
for path, value in files.items():
    (root/path).parent.mkdir(exist_ok=True)
    (root/path).write_text(value + "\n")
for pkg in packages:
    command = "touch built"
    if pkg == "app":
        command = "test -f ../shared/built && touch built"
    (root/pkg/"build.sh").write_text(command+"\n")
    if arm in "CD":
        deps = "dependencies:\n  - shared\n" if pkg == "app" else ""
        (root/pkg/"takumi-pkg.yaml").write_text(f"package:\n  name: {pkg}\n  version: 1.0.0\n{deps}phases:\n  build:\n    commands:\n      - sh build.sh\n")
if arm == "B":
    (root/"AGENTS.md").write_text("Run sh build.sh in shared before app. unrelated is independent.\n")
if arm in "CD":
    subprocess.run(["takumi", "init", "--agent", "none"], cwd=root, check=True, stdout=subprocess.DEVNULL)
    (root/"takumi-pkg.yaml").unlink()
    (root/"takumi.yaml").write_text("workspace:\n  name: ws\n")
    (root/"AGENTS.md").write_text("Read .takumi/TAKUMI.md before working.\n")
    prompt += " Read AGENTS.md. Use takumi build for builds."
if arm == "D":
    prompt += " Send MCP alone to call takumi_status via the registered stdio tool."
print(prompt, "Send one shell command per turn, or FINAL followed by the answer. Read AGENTS.md if present.")
