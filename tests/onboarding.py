"""Run the built CLI against a disposable home, workspace and stdio server."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

with tempfile.TemporaryDirectory(prefix="takumi smoke ") as tmp:
    home = Path(tmp).resolve()
    tmp = str(home)
    binary = home / "takumi"
    shutil.copy2("build/takumi", binary)
    env = dict(HOME=tmp, CODEX_HOME=str(home/".codex"), PATH=tmp+os.pathsep+"/usr/bin:/bin")
    client = shutil.which("codex")

    def run(*args, ok=True):
        p = subprocess.run([binary, *args], cwd=home, env=env, text=True, capture_output=True, timeout=15)
        assert (p.returncode == 0) == ok, (args,p.stdout,p.stderr)
        return p.stdout

    run("init","--agent","codex")
    agents = home/"AGENTS.md"
    guide = home/".takumi/TAKUMI.md"
    assert "Read .takumi/TAKUMI.md" in agents.read_text()
    run("validate")
    run("init","--agent","codex",ok=False)
    original = b"Keep my Kiro settings\r\n"
    agents.write_bytes(original)
    agents.chmod(0o640)
    guide.unlink()
    cmd = ["agent","setup","codex"]
    preview = run(*cmd,"--dry-run")
    assert not guide.exists() and agents.read_bytes()==original
    applied = run(*cmd)
    for file in [agents,guide]:
        assert str(file.resolve()) in preview and str(file.resolve()) in applied
    after = agents.read_bytes()
    assert after.startswith(original) and after.count(b"TAKUMI.md")==1
    assert agents.stat().st_mode & 0o777 == 0o640
    assert b"\n" not in after.replace(b"\r\n",b"")
    run(*cmd)
    assert agents.read_bytes()==after
    agents.write_text("<!-- takumi:begin -->")
    run(*cmd,ok=False)
    agents.unlink()
    agents.symlink_to(home/"target")
    run(*cmd,ok=False)
    assert not (home/"target").exists()
    agents.unlink()
    agents.write_bytes(original)
    run(*cmd)
    add = ["mcp","install","--agent","codex"]
    run(*add,"--dry-run",ok=False)
    config=home/".claude/claude_desktop_config.json"
    run("mcp","install","--dry-run")
    assert not config.exists()
    run("mcp","install")
    run("mcp","install")
    for invalid in ["{", "null", '{"mcpServers":[]}', '{"mcpServers":{"takumi":{}}}']:
        config.write_text(invalid)
        run("mcp","install",ok=False)
        assert config.read_text()==invalid

    fake=home/"codex"
    fake.write_text("""#!/bin/sh
case "$2" in
list) if test -f client.json; then cat client.json; else echo '[]'; fi;;
add) test "$4" = -- && test "$5" = "$HOME/takumi" && test "$6 $7" = 'mcp serve' || exit 1
echo '[{"name":"takumi","enabled":true,"transport":{"type":"stdio","command":"'"$5"'","args":["mcp","serve"]}}]' > client.json;;
*) exit 1;;
esac
""")
    fake.chmod(0o755)
    state=home/"client.json"
    run(*add,"--dry-run")
    assert not state.exists()
    run(*add)
    run(*add)
    state.write_text('[{"name":"takumi","transport":{"command":"another"}}]')
    run(*add,ok=False)
    state.write_text("malformed")
    run(*add,ok=False)
    if client and os.getenv("TEST_INSTALLED_CODEX")=="1":
        fake.unlink()
        env["PATH"]=str(Path(client).parent)+os.pathsep+env["PATH"]
        (home/".codex").mkdir(exist_ok=True)
        run(*add)
        run(*add)
        subprocess.run([client,"mcp","remove","takumi"],env=env,cwd=home,check=True)
        print("Installed Codex CLI registration verified in temporary home")
    def mcp_session(calls, *flags, expected_warning=None):
        initialize = {
            "protocolVersion": "2024-11-05",
            "capabilities": {},
            "clientInfo": {"name": "smoke", "version": "1"},
        }
        requests = [
            {"id": "init", "method": "initialize", "params": initialize},
            {"method": "notifications/initialized", "params": {}},
        ]
        for request_id, method, params in calls:
            requests.append({"id": request_id, "method": method, "params": params})

        lines = [json.dumps({"jsonrpc": "2.0", **request}) for request in requests]
        reply = subprocess.run(
            [binary, "mcp", "serve", *flags],
            input="\n".join(lines) + "\n",
            cwd=home, env=env, text=True, capture_output=True, timeout=15, check=True,
        )
        if expected_warning:
            assert expected_warning in reply.stderr, reply.stderr
        responses = [json.loads(line) for line in reply.stdout.splitlines()]
        messages = {message["id"]: message for message in responses}
        assert messages["init"]["result"]["protocolVersion"]
        return messages

    messages = mcp_session([
        ("tools", "tools/list", {}),
        ("status", "tools/call", {"name": "takumi_status", "arguments": {}}),
    ])
    tools = messages["tools"]["result"]["tools"]
    assert "takumi_status" in [tool["name"] for tool in tools]
    status = messages["status"]["result"]
    assert not status.get("isError") and home.name in str(status["content"]), status
    print("Instruction setup, mock registration and MCP stdio passed")

    (home / "takumi-pkg.yaml").write_text("""package: {name: app, version: 1.0.0}
runtime:
  setup:
    - mkdir -p "{{env_dir}}"
    - echo installation-output && touch "{{env_dir}}/ready"
""")
    def environment_call(tool, confirm):
        args = {"package": "app", "confirm": confirm}
        result = mcp_session([("env", "tools/call", {"name": tool, "arguments": args})])["env"]["result"]
        assert not result.get("isError"), result
        return result["content"][0]["text"]

    marker = home / ".takumi/envs/app/ready"
    assert "mkdir" in environment_call("takumi_env_setup", False)
    assert not marker.exists()
    assert "Completed 2" in environment_call("takumi_env_setup", True)
    assert marker.is_file()
    assert str(marker.parent) in environment_call("takumi_env_clean", False)
    assert marker.is_file()
    assert "Removed" in environment_call("takumi_env_clean", True)
    assert not marker.parent.exists()
    print("MCP setup and cleanup passed in a workspace with spaces")

    (home / "ROADMAP.md").write_text("Current priorities\n")
    (home / "takumi.yaml").write_text("""workspace:
  name: app
  mcp:
    resources:
      roadmap: {path: ROADMAP.md, description: Current priorities}
    agents:
      reader:
        tools: [takumi_roadmap]
        resources: [roadmap]
  pipelines:
    preview:
      stages:
        show: {phase: roadmap, cache: true}
""")
    (home / "takumi-pkg.yaml").write_text("""package: {name: app, version: 1.0.0}
phases:
  build:
    cache: true
    commands: ['echo built >> .takumi/builds']
  roadmap:
    commands: ['echo ROADMAP.md']
    cache: false
    mcp: {name: roadmap, description: Print the path, read_only: true}
  deploy:
    commands: ['touch deployed']
""")
    run("validate")
    # Count executions outside the hashed tree so the command cannot invalidate itself.
    builds = home / ".takumi/builds"
    run("build")
    run("build")
    assert builds.read_text() == "built\n"
    assert "cache disabled" in run("build", "--dry-run", "--no-cache")
    assert builds.read_text() == "built\n"
    run("build", "--no-cache")
    assert builds.read_text() == "built\nbuilt\n"
    run("build")
    assert builds.read_text() == "built\nbuilt\n"

    for _ in range(2):
        assert "ROADMAP.md" in run("roadmap").splitlines()
    assert "ROADMAP.md" in run("run", "roadmap")
    assert "ROADMAP.md" in run("pipeline", "preview")
    assert "cache disabled" in run("roadmap", "--dry-run")
    assert not (home / ".takumi/cache/app.roadmap.json").exists()
    assert run("mcp", "resources") == "roadmap\tCurrent priorities\n"
    run("mcp", "resources", "missing", ok=False)
    assert run("mcp", "resources", "roadmap") == "Current priorities\n"
    run("mcp", "serve", ok=False)
    run("mcp", "serve", "--agent", "unknown", ok=False)
    uri = "takumi://workspace/roadmap"
    messages = mcp_session([
        ("tools", "tools/list", {}),
        ("path", "tools/call", {"name": "takumi_roadmap", "arguments": {}}),
        ("resources", "resources/list", {}),
        ("document", "resources/read", {"uri": uri}),
        ("deploy", "tools/call", {"name": "takumi_deploy", "arguments": {}}),
    ], "--agent", "reader")
    tools = messages["tools"]["result"]["tools"]
    assert [tool["name"] for tool in tools] == ["takumi_roadmap"]
    assert messages["path"]["result"]["content"][0]["text"] == "ROADMAP.md\n"
    assert messages["resources"]["result"]["resources"][0]["uri"] == uri
    assert messages["document"]["result"]["contents"][0]["text"] == "Current priorities\n"
    assert "error" in messages["deploy"]
    assert not (home / "deployed").exists()
    print("Uncached phases, MCP tools, resources and profile restrictions passed")

    # Block writes with directories so these checks also work as root.
    cache_entry = home / ".takumi/cache/app.build.json"
    cache_entry.unlink()
    cache_entry.mkdir()
    result = subprocess.run(
        [binary, "build"], cwd=home, env=env, text=True, capture_output=True, timeout=15, check=True,
    )
    assert "Could not read cache entry" in result.stderr, result.stderr
    assert "Could not cache successful phase" in result.stderr, result.stderr
    assert builds.read_text() == "built\nbuilt\nbuilt\n"

    metrics = home / ".takumi/metrics.json"
    metrics.unlink()
    metrics.mkdir()
    messages = mcp_session(
        [("path", "tools/call", {"name": "takumi_roadmap", "arguments": {}})],
        "--agent", "reader", expected_warning="Could not record phase metrics",
    )
    assert messages["path"]["result"]["content"][0]["text"] == "ROADMAP.md\n"
    assert metrics.is_dir()
    print("Cache and metrics warnings preserved command output and MCP stdio")
