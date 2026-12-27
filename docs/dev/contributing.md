# Contributing

## Requirements

- Go 1.26.2 or newer
- Git 2.28+, Node 24.15.0 for integration checks and Python 3.12 for offline fixtures
- A POSIX shell on macOS or Linux for the demo. See [native test coverage](testing.md).

## Build

```bash
make build          # → ./build/takumi
make install        # → $GOPATH/bin/takumi
```

## Test

Use a checkout without provider credentials. Start with the package you changed.

```sh
go test -count=1 ./src/cli -run TestAgentByName
make build
sh tests/sibling-repos.sh
```

For example, when adding an agent, update the registry in src/cli/agent.go and configuration validation. Add a passing init test and a malformed-file test. Run `gofmt -w` on changed Go files. Run `./build/takumi docs generate` from the repository root when CLI help, configuration or package APIs change. Review generated changes and rerun `./build/takumi docs check`. Edit the generator for reference pages and Markdown for guides. Follow the [full local CI loop](testing.md) before requesting review. Include a failing example and the passing result.

Use a squash-ready title like `fix(init): preserve workspace instructions` or `docs: explain cache keys`. Describe breaking changes in a BREAKING CHANGE: footer. See [release policy](releasing.md). Maintainers reproduce the change, review compatibility and test results, and request revisions in the PR. Resolve review threads and rerun checks after changes. Preserve contributor credit when squashing.

## Project Layout

```
cmd/takumi/main.go           Entry point
src/cli/                     Cobra commands (one file per command group)
src/config/                  YAML config parsing + validation
src/workspace/               Workspace detection + package discovery
src/graph/                   Dependency DAG + topological sort
src/cache/                   Content-addressed build cache
src/executor/                Phase execution + parallelism
src/agent/                   Multi-provider LLM runner (Anthropic, OpenAI)
src/mcp/                     MCP server (Model Context Protocol)
src/ui/                      Terminal styling
tests/integration/           Promptfoo integration tests
docs/user/                   User-facing documentation
docs/dev/                    Developer documentation
```

## Adding a CLI Command

For a project-specific command such as `takumi roadmap`, [define a phase in `takumi-pkg.yaml`](../user/cache.md#always-run-a-phase). Takumi discovers phase names at startup.

For a built-in command, follow the pattern in `src/cli/mcp.go`.

```go
var mcpResourcesCmd = &cobra.Command{
    Use:   "resources [name]",
    Short: "List declared workspace resources or print one text file",
    Args:  cobra.MaximumNArgs(1),
    RunE:  runMCPResources,
}
```

Cobra is Takumi's CLI library. In Go, `cobra.Command{...}` creates a command and `&` returns a pointer to it. The parent command and the code that sets flags use the same object.

1. Register the command in `init()` with `mcpCmd.AddCommand(mcpResourcesCmd)` or the appropriate parent.
2. Put the work in the function named by `RunE`. Call `requireWorkspace()` if the command needs a workspace.
3. Add tests alongside the command and regenerate the [command docs](documentation.md).

## Adding an MCP Tool

For a project-specific tool, [add an `mcp` block to its phase](../user/ai-skills.md#custom-tools-and-resources).

For a built-in tool, define it with `gomcp.NewTool` in `src/mcp/tools.go`. Add the tool and its handler to the slice returned by `builtinTools()`. For example, the status tool uses this entry.

```go
{Tool: statusTool, Handler: handleStatus},
```

The server checks for naming conflicts and applies the selected agent profile before registration. Keep stdout free for JSON-RPC. Use `executor.RunOptions.Quiet` for summaries or `CaptureOutput` for bounded command output. Report command failures with `gomcp.NewToolResultError`.

Test discovery, successful calls, failures and denied access in `src/mcp/`. Update `CODEBASE.md` and the [MCP guide](../user/ai-skills.md).

## Code Style

- Follow standard Go conventions (`go fmt`, `go vet`)
- Use standard testing and follow existing testify patterns where appropriate
- Keep commands thin — business logic belongs in `src/` packages, not `src/cli/`
- Check returned errors. Use `_` only for values you do not need, such as byte counts.
- Wrap errors with the operation and `%w` so callers can inspect the cause. If a command succeeds but a cache or metrics write fails, warn on stderr and preserve the command result.
- Prefer returning errors over `log.Fatal` in library code

## License

[GNU Affero General Public License v3.0 (AGPLv3)](../../LICENSE) — contributions are accepted under the same license.
