# Agent setup and MCP

Takumi can add instructions to a repository and serve tools over the Model Context Protocol (MCP). You can use either feature on its own.

## Repository instructions

Run `takumi init --agent <name>` in a new workspace. Takumi writes the command guide to `.takumi/TAKUMI.md` and adds a reference to the selected client’s instructions. Existing instructions are preserved.

| Agent | Config File | Flag |
|-------|-------------|------|
| Claude Code | `CLAUDE.md` | `--agent claude` |
| Cursor | `.cursor/rules` | `--agent cursor` |
| GitHub Copilot | `.github/copilot-instructions.md` | `--agent copilot` |
| Windsurf | `.windsurfrules` | `--agent windsurf` |
| Cline | `.clinerules` | `--agent cline` |
| Codex | `AGENTS.md` | `--agent codex` |
| Kiro | `AGENTS.md` | `--agent kiro` |

Use `--agent none` to create the guide without editing client files. In an existing workspace, preview changes with `takumi agent setup codex --dry-run`, then run `takumi agent setup codex`.

## MCP server

Start `takumi mcp serve` in the workspace root. It communicates over standard input and output. For clients that read `.mcp.json`, put this file in the project root.

```json
{
  "mcpServers": {
    "takumi": {
      "command": "takumi",
      "args": ["mcp", "serve"]
    }
  }
}
```

Use `takumi_status` for a workspace overview, `takumi_graph` for build order, `takumi_affected` for the impact of local changes and `takumi_validate` for configuration errors. These four tools are read-only.

`takumi_build` and `takumi_test` run commands from the repository with your permissions. They can change files. Check failed package logs under `.takumi/logs/` and run summaries under `.takumi/runs/`.

### Install dependencies and clean up

Find a package in `takumi_status`. For a package named `api`, call `takumi_env_setup` with `{"package":"api"}` to preview its [runtime setup commands](configuration.md). Review the commands before sending `{"package":"api","confirm":true}`. They run through `sh` with your permissions and can download dependencies or change files. Takumi stops at the first failure. Run `takumi env setup api` locally to see installer output.

Call `takumi_env_clean` with `{"package":"api"}` to preview the directory. Add `"confirm":true` to remove `.takumi/envs/api/` and everything in it. Both tools take one package per call. Use an [agent profile](#agent-profiles) to restrict access.

### Read results from scripts

`takumi_graph` and `takumi_affected` return text and MCP `structuredContent`. The same data is available from the CLI.

- `takumi graph --json` lists parallel build groups in `levels` and each package’s declared `dependencies`. A cycle stops the command.
- `takumi affected --since HEAD~1 --json` reports the Git ref, number of changed files and two sorted package lists. A package appears only once. Git includes staged edits and excludes untracked files.

For example, changing one file in `shared` in the [quickstart](../../examples/quickstart/README.md) produces this report.

```json
{"since":"HEAD~1","changed_files":1,"direct":["shared"],"downstream":["app"]}
```

### Custom tools and resources

This example defines two custom phases in `takumi-pkg.yaml`. Only phases with an `mcp` block get their own tool.

```yaml
phases:
  roadmap:
    cache: false
    commands:
      - echo "docs/ROADMAP.md"
    mcp:
      name: roadmap
      description: Print the roadmap path
      read_only: true
  test:subscriptions:
    cache: false
    commands:
      - npm run test:subscriptions
    mcp:
      name: test_subscriptions
      description: Run subscription regression tests
```

`tools/list` now includes `takumi_roadmap` and `takumi_test_subscriptions`. Each tool runs only the declaring package's phase. It returns up to 64 KiB of combined command output. Both examples run every time because they set `cache: false`. For a cacheable phase, pass `{"no_cache": true}` to force a fresh run. This is the only supported argument.

Review the commands before using them. They run with your account permissions, including the phase's pre and post steps. Clients can use `read_only` as a hint. Takumi does not enforce it.

To read a document without executing a command, add a resource under `workspace` in `takumi.yaml`. Create the file first.

```yaml
workspace:
  name: app
  mcp:
    resources:
      roadmap:
        path: docs/ROADMAP.md
        description: Current priorities and blockers
```

Clients can list resources and read `takumi://workspace/roadmap`. Each read gets the current file. Use workspace-relative paths to regular UTF-8 text files up to 1 MiB. Keep secrets out of exposed files. For clients without resource support, run `takumi mcp resources` to list names and `takumi mcp resources roadmap` to print the document.

Use 1 to 57 ASCII letters, digits, underscores or hyphens for tool suffixes, resource names and profile names. Tool names must be unique across the workspace, including built-ins. Run `takumi validate` after editing manifests and restart the server to reload declarations. If a package configuration changes, the server rejects calls to its custom tools until you restart it. Edits to a resource file are visible immediately.

### Agent profiles

By default the server exposes the built-ins and all declared tools and resources. To narrow access, add `agents` alongside `resources` under `workspace.mcp` in the example above.

```yaml
agents:
  reader:
    tools: [takumi_status, takumi_roadmap]
    resources: [roadmap]
  tester:
    tools: [takumi_test_subscriptions]
```

With profiles configured, each server needs an explicit profile. Start it with `takumi mcp serve --agent reader` or use `["mcp", "serve", "--agent", "reader"]` in the client configuration. Unknown profiles fail at startup. Only listed capabilities are registered. Granting `takumi_build` or `takumi_test` allows those built-in phases across packages.

The profile limits this server process. It does not authenticate a client or restrict direct shell and file access. Use separate processes for different roles and control their launch arguments. The `--agent` flag on `mcp install` selects a client for global registration and does not select a profile.

### Global registration

For Codex, preview the registration, install it and check the saved command.

```sh
takumi mcp install --agent codex --dry-run
takumi mcp install --agent codex
codex mcp get takumi --json
```

[Codex](https://developers.openai.com/codex/mcp/) uses the absolute path to the running Takumi executable. If you move it, remove the registration with `codex mcp remove takumi` and install it again. Start a new session in each repository and call `takumi_status` to check the workspace.

For Claude Code, use `takumi mcp install --agent claude-code`. Undo it with `claude mcp remove --scope user takumi`. For Claude Desktop on macOS or Windows, preview the file path with `takumi mcp install --agent claude-desktop --dry-run`. Remove the `mcpServers.takumi` entry to undo a file-based registration.

## Optional code review

[`takumi review`](commands/takumi_review.md) sends changes to Anthropic or OpenAI. The reviewer can read files and run commands. Set `ANTHROPIC_API_KEY` or `OPENAI_API_KEY` only if you intend to use the service. Provider charges may apply. MCP setup works without either key.
