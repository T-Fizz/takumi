"""First-parent release reconciliation. Planning is read-only and offline."""
import json
import os
import re
import subprocess
import sys

ORIGINAL_CUTOVER = "2cca91b42fcef029393c3d4c1139a26e36e5617f"
# The published v1.0.3 tag stays on the original history. Only this exact
# first-parent commit represents its verified snapshot on the rewritten line.
REWRITTEN_CUTOVER = "ea7b7215cc282104754fffcb99a5ac12782a04c3"
ORIGINAL_V103 = "fa36f5da1dcdb34adf63a6471af3af82e1b751c7"
BASELINE_TAG = "v1.0.3"

TITLE = re.compile(r"(feat|fix|perf|refactor|revert|docs|test|ci|chore|style|build|benchmark)(?:\([\w./-]+\))?(!?): \S[^\n]*")
TAG = re.compile(r"v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)", re.ASCII)


def git(*args):
    return subprocess.check_output(["git", *args], text=True).strip()


def bump(title, body):
    match = TITLE.fullmatch(title)
    if not match:
        raise ValueError("Expected feat(cli): add graph, fix: handle spaces, or docs: update guide")
    kind, breaking = match.groups()
    if breaking or re.search(r"^BREAKING[ -]CHANGE: \S", body, re.M):
        return "major"
    if re.search(r"^BREAKING[ -]CHANGE\b", body, re.M):
        raise ValueError("Use BREAKING CHANGE: description")
    if kind == "feat":
        return "minor"
    if kind in ("fix", "perf", "refactor", "revert"):
        return "patch"
    return "skip"


def version(tag):
    match = TAG.fullmatch(tag)
    if not match:
        raise ValueError("Invalid stable version")
    return tuple(map(int, match.groups()))


def advance(tag, reason):
    parts = list(version(tag))
    i = ["major", "minor", "patch"].index(reason)
    parts[i] += 1
    return "v" + ".".join(map(str, parts[:i+1]+[0]*(2-i)))


def chain(ref):
    if git("rev-parse", "--is-shallow-repository") != "false":
        raise ValueError("fetch complete history and tags")
    return git("rev-list", "--first-parent", "--reverse", ref).splitlines()


def releases(commits, *, include_cutover=False):
    positions = {sha:i for i,sha in enumerate(commits)}
    rewritten = include_cutover and REWRITTEN_CUTOVER in positions
    found = {}
    for tag in git("tag","--list","v*").splitlines():
        if TAG.fullmatch(tag):
            sha = git("rev-parse","refs/tags/"+tag+"^{commit}")
            if rewritten and tag == BASELINE_TAG and sha not in (ORIGINAL_V103, REWRITTEN_CUTOVER):
                raise ValueError("conflicting historical tag " + tag)
            if sha in positions:
                if sha in found:
                    raise ValueError("multiple stable versions on "+sha)
                found[sha] = tag
    if rewritten:
        if found.get(REWRITTEN_CUTOVER, BASELINE_TAG) != BASELINE_TAG:
            raise ValueError("unexpected version on rewritten checkpoint")
        found[REWRITTEN_CUTOVER] = BASELINE_TAG
    ordered = sorted(found, key=positions.get)
    if not ordered or any(version(found[a]) >= version(found[b]) for a,b in zip(ordered,ordered[1:])):
        raise ValueError("missing or unordered stable release baseline")
    return {sha:found[sha] for sha in ordered}


def check_subject(title, tag):
    if not tag:
        raise ValueError("Keep maintenance changes on dev until a release is ready")
    # GitHub may append the PR number to the squash subject.
    subject = re.sub(r" \(#[0-9]+\)$", "", title)
    if not subject.endswith(f" ({tag})"):
        raise ValueError(f"End the release title with ({tag})")


def plan(base, tip):
    commits = chain(tip)
    rewritten = REWRITTEN_CUTOVER in commits
    if base is None:
        base = REWRITTEN_CUTOVER if rewritten else ORIGINAL_CUTOVER
    if base not in commits:
        raise ValueError("checkpoint outside first parent")
    history = releases(commits, include_cutover=True)
    baseline = [sha for sha in history if commits.index(sha)<=commits.index(base)]
    if not baseline:
        raise ValueError("missing checkpoint release")
    previous = history[baseline[-1]]
    tags = set(git("tag").splitlines())
    rows = []
    for sha in commits[commits.index(base)+1:]:
        if len(git("show","-s","--format=%P",sha).split())!=1:
            raise ValueError("squash required: "+sha)
        title = git("show","-s","--format=%s",sha)
        reason = bump(title,git("show","-s","--format=%b",sha))
        tag = None if reason=="skip" else advance(previous,reason)
        if rewritten:
            check_subject(title, tag)
        if history.get(sha) and history[sha]!=tag:
            raise ValueError("unexpected stable tag on "+sha)
        if tag in tags and history.get(sha)!=tag:
            raise ValueError("conflicting tag "+tag)
        state = "skip" if not tag else "verify-assets-and-tap" if tag in tags else "create-tag"
        rows.append(dict(previous=previous,target=sha,reason=reason,next=tag,pending=state))
        previous = tag or previous
    return rows


def check_release_pr(base, head, title, body):
    if git("show", "-s", "--format=%P", head) != base:
        raise ValueError("Squash the release branch into one commit on the latest main")
    if git("show", "-s", "--format=%s", head) != title:
        raise ValueError("Use the release commit subject as the PR title")
    row = plan(None, head)[-1]
    if bump(title, body) != row["reason"]:
        raise ValueError("PR and commit must agree on breaking changes")
    if row["pending"] != "create-tag":
        raise ValueError("Expected a new release version")
    return row["next"]


def reconcile(rows, remote):
    for item in rows:
        tag = item["next"]
        if not tag:
            continue
        sha = item["target"]
        current = remote.target(tag)
        if current and current!=sha:
            raise ValueError("tag conflict "+tag)
        if not current:
            remote.check(sha)
            remote.tag(tag,sha)
        if remote.target(tag)!=sha:
            raise ValueError("unverified tag")
        if not remote.complete(tag,sha):
            remote.check(sha)
            remote.resume(tag,sha)
        if not remote.complete(tag,sha):
            raise ValueError("partial release "+tag)
        remote.tap(tag)


if __name__=="__main__":
    if sys.argv[1:] == ["release-pr"]:
        print(check_release_pr(os.environ["PR_BASE"], os.environ["PR_HEAD"],
                               os.environ["PR_TITLE"], os.environ.get("PR_BODY", "")))
    elif sys.argv[1:]==["title"]:
        print(bump(os.environ["PR_TITLE"],os.environ.get("PR_BODY","")))
    else:
        base = os.environ.get("CUTOVER")
        tip = os.environ.get("TARGET") or git("rev-parse","HEAD")
        if any(sha is not None and not re.fullmatch("[0-9a-f]{40}", sha) for sha in (base, tip)):
            sys.exit("use full commit SHAs")
        if sys.argv[1:]==["publish"]:
            from publisher import GitHub
            publisher = GitHub()
            publisher.refresh()
            if tip not in chain("origin/main"):
                sys.exit("candidate outside main")
            reconcile(plan(base,tip),publisher)
        elif sys.argv[1:] in ([],["plan"]):
            print(json.dumps(plan(base,tip),indent=2))
        else:
            sys.exit("expected title, release-pr, plan or publish")
