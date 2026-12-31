# Testing

Start with the package you changed. For example, run the cache tests from the repository root.

```sh
go test -count=1 ./src/cache ./src/executor
```

Use `make test` for the Go suite and `make cover` for a coverage report. See [test cases](test-improvements.md) for specific regressions.

## Local CI checks

Use the versions in the [contributor guide](contributing.md) and a shell without provider credentials. Install the pinned Promptfoo dependencies once.

```sh
npm ci --prefix tests/integration/promptfoo --ignore-scripts --no-audit --no-fund
```

Run the checks from a clean checkout. The documentation check regenerates reference pages and reports unstaged differences.

```sh
go vet ./...
make test-all
go test -race -count=1 ./...
sh scripts/ci-docs.sh
python3 -B -m unittest discover -s scripts
python3 scripts/site.py --check
go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.9
goreleaser release --snapshot --clean --skip=publish
python3 scripts/archives.py dist
```

`make test-all` builds a temporary workspace, runs the CLI, checks its output with Promptfoo and exercises the [benchmark harness](benchmarks.md) offline. The MCP scenarios use temporary projects and JSON-RPC requests. These checks require no model credentials.

CI runs the race detector on Linux and tests the installer on macOS. The macOS and Windows jobs exercise initialization, validation, the graph and dry runs. They also start the MCP server, compare its version with the CLI, check tool discovery and test that invalid requests cannot run commands. The shell workflows and Unix permission tests need a Unix host.

## Add a Promptfoo assertion

Edit [the offline configuration](../../tests/integration/promptfoo/promptfooconfig.yaml). Use an existing provider for the command, or register a new one in `providers`. Match a specific result or error. Use `regex` for values that vary between runs.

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
