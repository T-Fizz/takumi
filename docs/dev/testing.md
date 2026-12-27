# Testing Guide

## Unit Tests

Each package in `src/` has `_test.go` files alongside the source. Run all unit tests:

```bash
make test
```

Or run tests for a specific package:

```bash
go test ./src/config/...
go test ./src/graph/...
go test ./src/cache/...
```

Generate a coverage report:

```bash
make cover
```

## Integration Tests

Integration tests live in `tests/integration/` and use [promptfoo](https://www.promptfoo.dev/) to evaluate Takumi's CLI output against assertions.

### Fixture workspace

Install Git, Go as declared in go.mod, Node 24.15.0, Python 3.12 and a POSIX shell. Run from repository root.

```sh
npm ci --prefix tests/integration/promptfoo --ignore-scripts --no-audit --no-fund
make test-all
go test -race -count=1 ./...
sh scripts/ci-docs.sh
python3 -B -m unittest discover -s scripts
python3 scripts/site.py --check
go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.9
goreleaser release --snapshot --clean --skip=publish
python3 scripts/archives.py dist
```

The offline target builds a fresh sample-platform workspace, renders instructions using the compiled binary and builds two local packages before Promptfoo starts. The nested go.mod keeps npm's Go adapter templates outside the root module. Tests use local commands. No provider accounts are required. Use a clean environment. Paid targets require explicit credentials. Make no longer loads .env.

Linux runs the race detector. macOS exercises the installer. Windows checks native init, validation, graph and dry run. POSIX workflows, Unix permissions and symlink tests require a Unix host.

### Test Structure

The pinned executable uses exec providers for status, graph, validation and the build plan. A fifth provider reads the generated guide. The wrapper receives the fixture and absolute CLI path via FIXTURE_DIR and TAKUMI_BIN. All checks are deterministic. See [pilot status and offline tests](benchmarks.md).

### Adding a Test

1. Add a provider in the `providers` section if the command isn't already covered
2. Add a test under `tests` with `vars.provider_id` matching your provider
3. Use `contains` for exact substring matching, `regex` for patterns
4. For LLM-graded tests, write a rubric that describes what a useful prompt looks like — don't test exact wording

Example:

```yaml
providers:
  - id: exec:bash run-skill.sh status
    label: status

tests:
  - description: "status: shows workspace name"
    vars:
      test_name: status-name
    providers: [status]
    assert:
      - type: contains
        value: "sample-platform"
```

## E2E Simulation Tests

End-to-end tests in `src/mcp/e2e_test.go` simulate full agent workflows by calling MCP tool handlers in sequence against real (temporary) workspaces. These test the complete cycle from workspace setup through build/test/fix iterations.

### Scenarios

**TestE2E_LocalProject** (18 steps) — A developer with an existing local project: init → status → validate → graph → build → test → cache verification → feature change → affected analysis → targeted build → test failure → fix → green build → metrics check → final status.

**TestE2E_GitHubClone** (13 steps) — A developer cloning a multi-package project from GitHub: 3-package workspace with sources → onboard → graph → validate → full build → full test → modify lib → blast radius analysis → affected build → targeted test → full test → cache → final status.

**TestE2E_VibeCoder** (20 steps) — A first-time user with no coding experience: empty dir → error handling → scaffold workspace + 3 packages with dependencies → full workflow through build/test/failure/fix cycle → ship build → build history verification.

### Running

E2E tests run as part of the standard test suite:

```bash
go test ./src/mcp/ -run TestE2E -v
```

Each scenario creates a temporary directory, builds a real workspace with config files, and calls tool handlers directly (no network). Tests verify tool output text, error conditions, and state changes across the full workflow.

### Troubleshooting

**"npx not found"** — Install Node.js 18+. Promptfoo runs via `npx --yes promptfoo@latest`.

**Extra arguments in output** — The exec provider appends 3 args. If `run-skill.sh` isn't stripping them, check the `TAKUMI_ARGC` environment variable.

**Template interpolation** — Promptfoo uses Nunjucks templates. If your assertion contains `{{...}}`, use a `regex` assertion with escaped braces (`\\{\\{...\\}\\}`) instead of `contains`.
