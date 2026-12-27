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

1. Create a new file in `src/cli/` (e.g., `mycommand.go`)
2. Define the Cobra command and register it in an `init()` function
3. Call `requireWorkspace()` if the command needs workspace context
4. Add tests alongside (`mycommand_test.go`)

## Adding an MCP Tool

1. Define the tool in `src/mcp/tools.go` using the `gomcp.NewTool()` builder:

```go
var myTool = gomcp.NewTool("takumi_mytool",
    gomcp.WithDescription("What this tool does."),
    gomcp.WithString("param", gomcp.Required(), gomcp.Description("...")),
    gomcp.WithBoolean("flag", gomcp.Description("...")),
)
```

2. Write the handler function following the [handler pattern](architecture.md#cli):

```go
func handleMyTool(ctx context.Context, req gomcp.CallToolRequest) (*gomcp.CallToolResult, error) {
    // Load workspace, parse params, do work, return result
}
```

3. Register it in `registerTools()` at the top of `tools.go`:

```go
s.AddTool(myTool, handleMyTool)
```

4. Add tests in `src/mcp/tools_test.go` — cover success, error, and edge cases
5. Update `CODEBASE.md` and `docs/user/commands.md` with the new tool

Key rules:
- Use `gomcp.NewToolResultError()` for failures the agent should see, not Go `error`
- Set `executor.RunOptions.Quiet = true` on any executor calls
- Return file paths for large output, not inline content
- Use the `gomcp` alias for `github.com/mark3labs/mcp-go/mcp` (avoids collision with `package mcp`)

## Code Style

- Follow standard Go conventions (`go fmt`, `go vet`)
- Use standard testing and follow existing testify patterns where appropriate
- Keep commands thin — business logic belongs in `src/` packages, not `src/cli/`
- Prefer returning errors over `log.Fatal` in library code

## License

[GNU Affero General Public License v3.0 (AGPLv3)](../../LICENSE) — contributions are accepted under the same license.
