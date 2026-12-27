# AI Agent Setup

Takumi generates an operator prompt (`.takumi/TAKUMI.md`) that teaches AI agents how to operate your workspace — which commands to use, the recommended workflow, when raw tools are appropriate, and how to handle failures.

## Separate repos, separate instructions

Install the executable once. In each checkout, keep the agent pointer next to your repo's instructions. A global MCP registration makes the tool available in every session. Open the agent in the appropriate checkout and check takumi_status before running commands. Compare two different roots with [the sibling-repo test](../../tests/sibling-repos.sh).

## Agent Configuration

During `takumi init`, Takumi asks which AI agent you use and creates the appropriate config file:

| Agent | Config File | Flag |
|-------|-------------|------|
| Claude Code | `CLAUDE.md` | `--agent claude` |
| Cursor | `.cursor/rules` | `--agent cursor` |
| GitHub Copilot | `.github/copilot-instructions.md` | `--agent copilot` |
| Windsurf | `.windsurfrules` | `--agent windsurf` |
| Cline | `.clinerules` | `--agent cline` |
| Codex | `AGENTS.md` | `--agent codex` |
| Kiro | `AGENTS.md` | `--agent kiro` |

Pass `--agent <name>` to skip the interactive prompt. Use `--agent none` to skip agent setup entirely (`.takumi/TAKUMI.md` is still created).

All agent config files contain the same include line:

```
Read .takumi/TAKUMI.md for Takumi build tool instructions.
```

If a config file already exists (e.g., you have custom rules in `CLAUDE.md`), Takumi appends the include line without overwriting your content.

## The Operator Prompt

`.takumi/TAKUMI.md` is a static markdown file generated during `takumi init`. It contains:

- **Command reference** — every Takumi command with a one-line description
- **Workflow** — numbered steps: status → affected → build → test → fix, with declared pipelines for gated release workflows
- **When NOT to use raw commands** — guides agents to use `takumi build` instead of `go build`, `takumi lint` instead of `eslint`, etc.
- **When raw tools ARE appropriate** — REPLs, git operations, user-explicit requests, pre-init state
- **Config locations** — where to find `takumi.yaml`, `takumi-pkg.yaml`, etc.
- **Rules** — never build with raw commands, use `takumi checkout` not `git clone`, check `takumi affected` before building

The prompt is workspace-specific (includes the workspace name) but otherwise identical across all agent types.

## MCP Server Integration

For AI agents that support the Model Context Protocol (MCP), Takumi provides a built-in server that exposes workspace operations as tools — the most direct integration.

```bash
takumi mcp serve    # Start over stdio
```

The built-in tools are `takumi_status`, `takumi_build`, `takumi_test`, `takumi_affected`, `takumi_validate` and `takumi_graph`. Build and test return summaries and paths to logs under `.takumi/logs/`. Status lists pipelines. Run summaries live in `.takumi/runs/`.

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

`tools/list` now includes `takumi_roadmap` and `takumi_test_subscriptions`. Each tool runs only the declaring package's phase. It returns up to 64 KiB of combined command output. A cache hit skips execution. Pass `{"no_cache": true}` to run again. This is the only supported argument.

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

### Per-Project Setup

Add `.mcp.json` to your project root:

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

### Global Setup

For a fresh project use `takumi init --agent codex`. For an initialized workspace run these commands from its root.

```sh
takumi agent setup codex --dry-run
takumi agent setup codex
takumi mcp install --agent codex --dry-run
takumi mcp install --agent codex
codex mcp get takumi --json
```

Setup preserves Kiro and other instructions. The managed block asks Codex to read .takumi/TAKUMI.md. Review [Codex instruction discovery](https://developers.openai.com/codex/guides/agents-md/) for override and size rules. Start a fresh session in the workspace and request takumi_status. Verify the workspace name. The server uses the client's working directory. [Codex MCP registration](https://developers.openai.com/codex/mcp/) uses the running executable's absolute path and user-level configuration across projects. Remove it with `codex mcp remove takumi` before changing paths. Review existing registrations before resolving a conflict. No model call is needed for setup.

For Claude Code, `takumi mcp install --agent claude-code` uses user scope. Remove via `claude mcp remove --scope user takumi`. Claude Desktop uses `--agent claude-desktop` on macOS or Windows. The default keeps the historical ~/.claude/claude_desktop_config.json target. Remove only its mcpServers.takumi entry to undo a JSON install. Preview with --dry-run. Review manifests before granting build or test access because commands run with your account permissions.

## LLM Code Review

`takumi review` runs a thorough code review of uncommitted changes using an LLM (Anthropic or OpenAI). Output is structured markdown saved to `.takumi/reviews/`.

```bash
takumi review                            # Uses default provider
takumi review --provider openai          # Use OpenAI
takumi review --model claude-sonnet-4-6  # Override model
```

Set `ANTHROPIC_API_KEY` or `OPENAI_API_KEY` in your environment.
