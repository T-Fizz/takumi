# Takumi

Use the installed Takumi CLI to inspect dependencies and run builds and tests in the current workspace. The plugin includes one skill and a local MCP server for Codex, Claude Code and Cursor.

[Installation and removal](../../docs/user/ai-skills.md#install-the-plugin) · [CLI releases](https://github.com/T-Fizz/takumi/releases/latest)

Start in a trusted Takumi workspace. Try asking “Which packages depend on this library?” or “What would rebuild if I ran a build now?”

The client must be able to find `takumi` on its PATH. The server inherits your permissions. Review the commands and hooks before running them. If the workspace requires a named access profile, configure the server directly with `takumi mcp serve --agent <profile>`.
