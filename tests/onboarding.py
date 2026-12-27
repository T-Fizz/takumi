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
    requests = [("initialize",dict(protocolVersion="2024-11-05",capabilities={},clientInfo=dict(name="smoke",version="1"))),
                ("notifications/initialized",{}),("tools/list",{}),("tools/call",dict(name="takumi_status",arguments={}))]
    payload = "".join(json.dumps(dict(jsonrpc="2.0",method=m,params=p,**({} if i==1 else {"id":i})))+"\n" for i,(m,p) in enumerate(requests))
    reply=subprocess.run([binary,"mcp","serve"],input=payload,env=env,cwd=home,text=True,capture_output=True,timeout=15,check=True)
    results={r["id"]:r["result"] for r in map(json.loads, reply.stdout.splitlines())}
    assert results[0]["protocolVersion"]
    assert "takumi_status" in [t["name"] for t in results[2]["tools"]]
    assert not results[3].get("isError") and home.name in str(results[3]["content"]),results[3]
    print("Instruction setup, mock registration and MCP stdio passed")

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
  roadmap:
    commands: ['echo ROADMAP.md']
    cache: false
    mcp: {name: roadmap, description: Print the path, read_only: true}
  deploy:
    commands: ['touch deployed']
""")
    run("validate")
    for args in [("roadmap",), ("run", "roadmap"), ("pipeline", "preview")]:
        assert "ROADMAP.md" in run(*args)
    assert "cache disabled" in run("roadmap", "--dry-run")
    assert not (home / ".takumi/cache/app.roadmap.json").exists()
    assert run("mcp", "resources", "roadmap") == "Current priorities\n"
    run("mcp", "serve", ok=False)
    run("mcp", "serve", "--agent", "unknown", ok=False)
    calls = requests[:3] + [
        ("tools/call", {"name": "takumi_roadmap", "arguments": {}}),
        ("resources/list", {}),
        ("resources/read", {"uri": "takumi://workspace/roadmap"}),
        ("tools/call", {"name": "takumi_deploy", "arguments": {}}),
    ]
    payload = "".join(
        json.dumps(dict(jsonrpc="2.0", method=m, params=p, **({} if i == 1 else {"id": i}))) + "\n"
        for i, (m, p) in enumerate(calls)
    )
    reply = subprocess.run([binary, "mcp", "serve", "--agent", "reader"], cwd=home, env=env,
                           input=payload, text=True, capture_output=True, timeout=15, check=True)
    messages = {r["id"]: r for r in map(json.loads, reply.stdout.splitlines())}
    assert [t["name"] for t in messages[2]["result"]["tools"]] == ["takumi_roadmap"]
    assert messages[3]["result"]["content"][0]["text"] == "ROADMAP.md\n"
    assert messages[4]["result"]["resources"][0]["uri"] == "takumi://workspace/roadmap"
    assert messages[5]["result"]["contents"][0]["text"] == "Current priorities\n"
    assert "error" in messages[6] and not (home / "deployed").exists()
    print("Uncached phases, MCP tools, resources and profile restrictions passed")
