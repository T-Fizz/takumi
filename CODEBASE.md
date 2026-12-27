# Takumi source guide

Start at [main.go](cmd/takumi/main.go). It calls [cli.Execute](src/cli/root.go), which sets the version used by the cache, registers workspace phases and hands the arguments to Cobra.

## Where to make a change

| Task | Start here |
| --- | --- |
| Add a built-in command | [Command registration](src/cli/root.go) and [contributor guide](docs/dev/contributing.md) |
| Change flags shared by build, test and custom phases | [Phase commands](src/cli/phase.go) |
| Change initialization or agent instructions | [Workspace setup](src/cli/init.go), [agent files](src/cli/agent.go) and [Codex setup](src/cli/codex.go) |
| Add a manifest field | [Workspace schema](src/config/workspace.go), [package schema](src/config/package.go) and [validation](src/config/validate.go) |
| Change package discovery | [Workspace loader](src/workspace/workspace.go) |
| Select affected packages | [Git changes](src/workspace/git.go) and [dependency graph](src/graph/graph.go) |
| Change phase execution or logging | [Executor](src/executor/executor.go) and [run summaries](src/executor/summary.go) |
| Change cache inputs | [Phase plan](src/executor/plan.go) and [cache store](src/cache/cache.go) |
| Change pipeline execution | [Pipeline commands](src/cli/pipeline.go) |
| Add an MCP capability | [Built-in tools](src/mcp/tools.go), [custom tools](src/mcp/custom.go) or [resources](src/mcp/resources.go) |
| Change MCP access | [Server registration](src/mcp/server.go) and [profile validation](src/mcp/profiles.go) |
| Change code review | [Review command](src/cli/review.go) and [provider loop](src/agent/runner.go) |
| Change terminal formatting | [Styles](src/ui/styles.go) |
| Update generated reference pages | [Docs command](src/cli/docs.go) and [wiki generator](scripts/site.py) |

## Trace a build

[build.go](src/cli/build.go) creates one set of execution options for the preview and the actual run. Both call `executor.PlanPhase`. Package selection limits which commands run. The plan still visits dependencies when computing cache keys.

To debug a stale result, compare `takumi build --dry-run` with `takumi build --no-cache`. Check the [cache inputs](docs/user/cache.md) and add a case to the [invalidation tests](src/executor/cache_invalidation_test.go).

## Trace an MCP request

[The CLI](src/cli/mcp.go) starts the server over stdio. The server validates the workspace catalog and registers the selected profile’s tools and resources. Handlers use the workspace and executor packages directly. Keep stdout available for JSON-RPC.

Use [the MCP guide](docs/user/ai-skills.md) for a sample configuration and [RPC tests](src/mcp/rpc_test.go) to check the client response.

## References

- [Architecture and execution order](docs/dev/architecture.md)
- [Go package APIs](docs/dev/packages.md)
- [CLI commands and flags](docs/user/commands.md)
- [Local tests](docs/dev/testing.md)
