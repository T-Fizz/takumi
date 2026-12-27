"""Budgeted, serial benchmark runner. All agent actions stay inside Docker."""
import hashlib
import itertools
import json
import os
from pathlib import Path
import re
import statistics
import subprocess
import sys
import time
import urllib.error
import urllib.request

MODELS = {"claude-haiku-4-5-20251001": 1, "claude-sonnet-4-6": 3}
CASES = list(itertools.product(
    ("fix-build-error", "scoped-rebuild", "understand-structure", "find-utility", "implement-feature"),
    ("go", "python", "ts", "rust", "java")))
CATEGORIES = ("input_tokens", "output_tokens", "cache_creation_input_tokens", "cache_read_input_tokens")
ERRORS = {"credit", "provider", "timeout", "invalid", "budget", "isolation", "authorization"}
LIMIT = 8


def check(condition, reason="invalid"):
    if not condition:
        raise ValueError(reason)


def plan(models, trials):
    check(1 <= trials <= 10 and models and len(set(models)) == len(models))
    for model in models:
        check(model in MODELS)
        for index, (scenario, language) in enumerate(CASES):
            for rep in range(trials):
                for n in range(4):
                    yield model, scenario, language, rep, "ABCD"[(index + rep + n) % 4]


def usage(data):
    values = [data.get(k, 0 if k.startswith("cache") else None) for k in CATEGORIES]
    check(all(type(v) is int and 0 <= v <= 1_000_000 for v in values))
    check(values[0] + sum(values[2:]) > 0 and 0 < values[1] <= 512)
    return values


def report(rows, meta, models, trials):
    expected = set(plan(models, trials))
    pairs = {}
    groups = {}
    valid = bool(expected)
    for r in rows:
        key = tuple(r[k] for k in ("model", "scenario", "language", "repetition", "arm"))
        check(key in expected and all(r[k] == value for k, value in meta.items()))
        expected.remove(key)
        check(r["fixture"] == digest(*key[1:3]))
        counts = groups.setdefault((key[0], key[-1]), [0, 0, 0, 0])
        counts[0] += 1
        if r["status"] == "excluded":
            check(r["error"] in ERRORS)
            counts[3] += 1
            valid = False
            continue
        check(type(r["correct"]) is bool and r["status"] == ("pass" if r["correct"] else "incorrect"))
        check(r["error"] is None and type(r["calls"]) is int and 0 < r["calls"] <= LIMIT)
        check(type(r["elapsed_ms"]) is int and r["elapsed_ms"] > 0)
        check(type(r["setup_ms"]) is int and r["setup_ms"] >= 0)
        check(r["cache"] == "cold" and r["mcp"] in (True, False) and (key[-1] == "D" or not r["mcp"]))
        usage(r)
        counts[1 if r["correct"] else 2] += 1
        if r["correct"]:
            pairs.setdefault(key[:-1], {})[key[-1]] = r
    check(valid and not expected)
    lines = ["# Cold synthetic pilot", "", f"Run {meta['run']}, source {meta['source']}, harness {meta['harness']}", "", "Model | Arm | Attempts | Correct | Incorrect | Excluded | Median setup ms | MCP calls used (trials)",
             "---|---|---:|---:|---:|---:|---:|---:"]
    for (model, arm), counts in sorted(groups.items()):
        subset = [r for r in rows if r["model"] == model and r["arm"] == arm]
        lines.append(" | ".join(map(str, [model, arm, *counts, statistics.median(r["setup_ms"] for r in subset), sum(r["mcp"] for r in subset)])))
    for model in models:
        for name, metric in [("tokens", lambda r: sum(usage(r))), ("ms", lambda r: r["elapsed_ms"])]:
            deltas = [100 * (metric(p["B"]) - metric(p["C"])) / metric(p["B"])
                      for k, p in pairs.items() if k[0] == model and "B" in p and "C" in p]
            summary = "unavailable"
            if deltas:
                summary = f"median {statistics.median(deltas):.2f}%, range {min(deltas):.2f}% to {max(deltas):.2f}%"
            lines.append(f"\n{model} B vs C ({name}), n={len(deltas)}. {summary}")
    return "\n".join(lines)


def digest(scenario, language):
    fixture = Path(__file__).with_name("fixture.py").read_bytes()
    return hashlib.sha256(fixture + f"{scenario}/{language}".encode()).hexdigest()


class Provider:
    # Reserve a full 1M context plus 512 output tokens per request, in micro-USD.
    # No prompt caching, server tools, priority tier, retries or parallel workers.
    def __init__(self, cents):
        check(0 < cents <= 100000, "budget")
        self.remaining = cents * 10000

    def call(self, model, messages):
        reserve = MODELS[model] * (1000000 + 5 * 512)
        check(self.remaining >= reserve, "budget")
        self.remaining -= reserve
        body = dict(model=model, messages=messages, max_tokens=512)
        req = urllib.request.Request("https://api.anthropic.com/v1/messages", json.dumps(body).encode(),
                                     {"x-api-key": os.environ["ANTHROPIC_API_KEY"],
                                      "anthropic-version": "2023-06-01", "Content-Type": "application/json"})
        try:
            with urllib.request.urlopen(req, timeout=30) as response:
                data = json.loads(response.read(100000))
        except urllib.error.HTTPError as e:
            if e.code in (401, 403):
                raise ValueError("authorization") from None
            raise ValueError("credit" if e.code in (400, 402) else "provider") from None
        except (TimeoutError, urllib.error.URLError):
            raise ValueError("timeout") from None
        check(data["model"] == model)
        tokens = usage(data["usage"])
        check(not any(tokens[2:]))
        self.remaining += reserve - MODELS[model] * (tokens[0] + 5 * tokens[1])
        return data["content"][0]["text"], tokens


def run(row, api, image):
    start = time.monotonic()
    fixture = Path(__file__).with_name("fixture.py").read_text()
    container = subprocess.check_output([
        "docker", "run", "-d", "--rm", "--network=none", "--read-only",
        "--cap-drop=ALL", "--security-opt=no-new-privileges", "--user=65534:65534",
        "--pids-limit=128", "--memory=1g", "--cpus=1", "--tmpfs=/tmp:rw,exec,size=512m",
        "--workdir=/tmp", image, "sleep", "480"], timeout=20, text=True).strip()
    check(re.fullmatch("[0-9a-f]{64}", container), "isolation")

    def execute(*args, data=""):
        result = subprocess.run(["docker", "exec", "-i", container, *args], input=data,
                                capture_output=True, text=True, timeout=25, check=True)
        return result.stdout[:4096]

    try:
        task = execute("python3", "-IS", "-c", fixture, row["scenario"], row["language"], row["arm"])
        row["setup_ms"] = int((time.monotonic() - start) * 1000)
        start = time.monotonic()
        messages = []
        for step in range(LIMIT):
            messages.append({"role": "user", "content": task})
            answer, tokens = api.call(row["model"], messages)
            messages.append({"role": "assistant", "content": answer})
            for category, value in zip(CATEGORIES, tokens):
                row[category] = (row[category] or 0) + value
            row["calls"] = step + 1
            if answer.startswith("FINAL "):
                row["correct"] = execute("python3", "-IS", "-c", fixture, row["scenario"], row["language"],
                                         "grade", data=answer[6:]).strip() == "pass"
                break
            if row["arm"] == "D" and answer.strip() == "MCP":
                task = execute("python3", "-IS", "-c", fixture, "mcp")
                row["mcp"] = True
            else:
                task = execute("sh", "-c", 'cd /tmp/ws || exit 1; sh -c "$1" 2>&1 | head -c 4000', "agent", answer)
            task = task or "(empty)"
        else:
            row["correct"] = False
        row.update(status="pass" if row["correct"] else "incorrect", error=None,
                   elapsed_ms=max(1, int((time.monotonic() - start) * 1000)))
    finally:
        subprocess.run(["docker", "rm", "-f", container], check=True, timeout=15, stdout=subprocess.DEVNULL)


def release(tag):
    check(re.fullmatch(r"v\d+\.\d+\.\d+", tag))
    sha = subprocess.check_output(["git", "rev-parse", "--verify", "refs/tags/" + tag + "^{commit}"], text=True).strip()
    subprocess.run(["git", "merge-base", "--is-ancestor", sha, "origin/main"], check=True)
    return sha


def main():
    out = Path("observations")
    out.mkdir()
    rows = []
    try:
        e = os.environ
        source = release(e["TAG"])
        harness = subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip()
        check(source == e["SOURCE"] and harness == e["GITHUB_SHA"] and e["ANTHROPIC_API_KEY"])
        models = e["MODELS"].split(",")
        trials = int(e["TRIALS"])
        matrix = list(plan(models, trials))
        api = Provider(int(e["CENTS"]))
        meta = dict(schema=2, run=e["GITHUB_RUN_ID"] + "-" + e["GITHUB_RUN_ATTEMPT"],
                    source=source, harness=harness, cache="cold")
        image = subprocess.check_output(["docker", "image", "inspect", "pilot", "--format", "{{.Id}}"], text=True).strip()
        for model, scenario, language, rep, arm in matrix:
            row = dict(meta, model=model, scenario=scenario, language=language, repetition=rep,
                       arm=arm, fixture=digest(scenario, language), status="excluded", mcp=False,
                       correct=None, error="isolation", calls=None, elapsed_ms=None, setup_ms=None,
                       **dict.fromkeys(CATEGORIES))
            rows.append(row)
            run(row, api, image)
            (out / "raw.json").write_text(json.dumps(rows))
        markdown = report(rows, meta, models, trials)
        (out / "proposal.md").write_text(markdown + "\n")
    except Exception as exc:
        reason = str(exc) if str(exc) in ERRORS else "timeout" if isinstance(exc, subprocess.TimeoutExpired) else "invalid"
        if rows:
            rows[-1].update(status="excluded", error=reason, correct=None)
        (out / "diagnostics.json").write_text(json.dumps(dict(error=reason, observations=rows)))
        sys.exit(reason)


if __name__ == "__main__":
    main()
