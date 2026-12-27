# Getting Started

[Follow two independent repositories](#independent-repositories) or [try the disposable demo](../../examples/quickstart/README.md).

## Installation

```bash
brew install T-Fizz/tap/takumi
```

The default is the latest published release from `main`. Run `brew upgrade takumi` to update it.

To try the latest commit on `dev`, use `brew install --HEAD T-Fizz/tap/takumi` on a fresh install. Homebrew builds it with Go.

You can use `brew upgrade --fetch-HEAD takumi` on either channel. It checks for dev commits only if you installed with `--HEAD`.

Both channels use `takumi`. To switch, run `brew uninstall takumi` and then the install command for the channel you want. Check `takumi --version` for a release number or `HEAD` and a commit ID.

If Homebrew reports an untrusted tap after an upgrade, review the [formula](https://github.com/T-Fizz/homebrew-tap/blob/main/Formula/takumi.rb). Run `brew trust --formula t-fizz/tap/takumi` if you trust it.

### Build from source

```bash
git clone https://github.com/T-Fizz/takumi.git
cd takumi
make build        # → ./build/takumi
make install      # → $GOPATH/bin/takumi
```

Source builds require Go 1.26.2 or newer. Prebuilt binaries run without Go.

### Shell Alias

Add a short alias to your shell profile (`~/.bashrc`, `~/.zshrc`, etc.):

```bash
alias t='takumi'
```

Then use `t` anywhere you'd use `takumi`:

```bash
t init my-project
t build
t status
```

## Independent repositories

One executable on PATH serves all your projects. For example, from the directory containing two sibling repos, initialize each once.

```sh
(cd service && takumi init --agent codex)
(cd client && takumi init --agent none)
```

Each repo gets its own takumi.yaml, takumi-pkg.yaml and .takumi directory. Edit the scaffolded commands and review them with `takumi build --dry-run`. Existing initialized projects can use `takumi agent setup codex`. To coordinate cross-repo builds, use one workspace rooted above the checkouts instead.

## Create a New Project

```bash
takumi init --root my-project
cd my-project
```

This creates:

```
my-project/
├── .takumi/              # Workspace marker
│   └── TAKUMI.md         # AI workspace instructions
├── takumi.yaml           # Workspace config
└── takumi-pkg.yaml       # Root package config
```

During init, Takumi asks which AI agent you use (Claude, Cursor, Copilot, Windsurf, Cline, Kiro, Codex) and creates the appropriate config file. Pass `--agent claude` to skip the prompt.

## Edit Your Package Config

Open `takumi-pkg.yaml` and replace the placeholder commands:

```yaml
package:
  name: my-project
  version: 0.1.0
phases:
  build:
    commands:
      - go build ./...           # your real build command
  test:
    commands:
      - go test ./...            # your real test command
```

Phases can be anything — `build`, `test`, `lint`, `deploy`, `bundle`, whatever your project needs. Each phase supports `pre`, `commands`, and `post` steps.

## Build and Test

```bash
takumi build                     # Build in dependency order
takumi test                      # Run tests
takumi status                    # See workspace dashboard
```

For Codex, see [agent setup](ai-skills.md).

## MCP Setup (Claude Code)

If you use Claude Code, Takumi can be operated directly by the AI agent via the MCP server. Add a `.mcp.json` file to your project root:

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

Once configured, Claude Code can call `takumi_build`, `takumi_test`, `takumi_affected`, and other tools directly. See [Commands Reference](commands.md) for the full tool list.

## Next Steps

- [Onboarding an Existing Project](onboarding-existing-project.md) — add Takumi to code you already have
- [Commands Reference](commands.md) — every command and flag
- [Configuration Reference](configuration.md) — all three config file formats
- [AI Agent Setup](ai-skills.md) — supported agents and MCP integration
