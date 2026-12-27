# Architecture

Takumi runs shell commands from YAML manifests. The CLI and the [MCP server](../user/ai-skills.md) use the same workspace loader, dependency graph and executor.

See the [diagrams](architecture-diagram.md) for the execution flow and the [Go package reference](packages.md) for exported types and functions.

## Directory Layout

```
cmd/
  takumi/
    main.go                    # Calls cli.Execute()

src/
  agent/                      # Multi-turn LLM agent loop (Anthropic, OpenAI)
  cache/                      # Content-addressed build cache
  cli/                        # Cobra commands (one per command group)
  config/                     # YAML config parsing and validation
  executor/                   # Phase execution, parallelism, logging
  graph/                      # Dependency DAG, topological sort
  mcp/                        # MCP server (Model Context Protocol)
  ui/                         # Terminal styling (lipgloss)
  workspace/                  # Workspace detection, package discovery, git utilities
```

## From a command to a build

1. `cli.Execute` registers workspace phases before Cobra parses the arguments. Built-in commands and aliases keep their names. Use `takumi run <phase>` if a name conflicts.
2. `workspace.Load` finds the nearest `.takumi/` directory, reads `takumi.yaml` and discovers package manifests. The `config` package parses and validates YAML.
3. `takumi build --affected` compares tracked files with `HEAD` and selects changed packages and their dependents. An explicit package list limits execution to the selected packages.
4. `executor.PlanPhase` sorts the dependency graph into levels and rejects cycles. A dry run uses this same plan to show cache decisions and commands.
5. `executor.Run` works through one level at a time. When `settings.parallel` is enabled, independent packages in a level run concurrently. A failure stops later levels. Other work in the current level can still finish.

## Cache decisions

The executor computes a package key only when needed. Each dependency contributes its own key, even if it was left out of the package selection or has no command for this phase. Parallel callers share one computation per package for the run.

The workspace key covers Takumi’s version, operating system, architecture, `takumi.yaml` and the version set. The package key covers the phase, arguments, manifest, source files and dependency keys. A matching entry in `.takumi/cache/` skips execution. Only successful commands can write a new entry.

Missing inputs and uncached dependencies prevent reuse. See [cache behavior](../user/cache.md) for `cache: false` and `--no-cache`.

## Commands and logs

Each package runs `pre`, `commands` and `post` in order. Each command starts a separate `sh -c` process in the package directory. A failed command skips the remaining steps for that package. Arguments after `--` go to the main commands only.

Full logs live under `.takumi/logs/<run-id>/`. The executor also updates the latest log for each package and phase. Run summaries go to `.takumi/runs/<run-id>/summary.json`.

## Pipelines

A [pipeline](../user/commands/takumi_pipeline.md) orders stages with `needs`. Each stage runs a package phase. Stages share a run ID and keep separate log directories. A stage can require confirmation or disable caching.

## MCP requests

`takumi mcp serve` reads the workspace and registers built-in tools, explicitly exposed phases and declared resources. If the workspace defines profiles, `--agent` selects the allowed tools and resources at startup.

Standard output carries JSON-RPC messages. Build and test handlers run the executor quietly and return summaries with log paths. Custom tools capture up to 64 KiB of command output. Resource reads open the current file under the workspace root.
