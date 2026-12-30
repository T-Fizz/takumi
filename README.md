# 匠 Takumi

**Switch projects without switching workflows.**

Every repository has its own build commands, dependencies and conventions. Takumi lets you define them once so your team and coding agents can get to work immediately.

Keep your existing tools. Build only what's affected. Stop explaining your project to every new agent session.

[Try the demo](#try-the-demo) · [Configure a repo](#set-up-a-repo) · [MCP tools and resources](docs/user/ai-skills.md#custom-tools-and-resources) · [Good first issues](https://github.com/T-Fizz/takumi/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22)

## Install

Install once with Homebrew on macOS or Linux.

```sh
brew install T-Fizz/tap/takumi
```

[Download a binary](https://github.com/T-Fizz/takumi/releases/latest) for macOS, Linux or Windows, or [build from source](docs/user/getting-started.md#build-from-source).

## Try the demo

The [example](examples/quickstart/README.md) builds three packages in a temporary Git repo. The app depends on `shared`. The third package, `other`, is independent.

With Takumi installed, run these commands in a POSIX shell with Git 2.28+.

```sh
git clone --depth 1 https://github.com/T-Fizz/takumi.git
cd takumi
sh examples/quickstart/demo.sh
```

The script checks which commands actually ran on each build.

```text
Cold build: shared before app, other independent
Second build: 0 commands rerun
Changed shared/message: shared and app rebuilt, other stayed cached
```

## Set up a repo

`takumi test` can run `go test ./...` in a Go service and `npm test` in a web client. Each repo keeps its own config and cache.

Run `takumi init --agent none` in the repo root. To set up a coding agent too, [choose your client](docs/user/ai-skills.md) in place of `none`.

Keep the generated `package` section in `takumi-pkg.yaml` and replace `phases` with your commands. Here’s an example for a Go module.

```yaml
phases:
  build:
    commands:
      - go build ./...
  test:
    commands:
      - go test ./...
```

Check the config and run the tests.

```sh
takumi validate
takumi test
```

Commit `takumi.yaml`, `takumi-pkg.yaml` and `.takumi/TAKUMI.md` so teammates can run `takumi test` after cloning.

Use `takumi test --no-cache` for a fresh run. For a command that should always run, set [`cache: false`](docs/user/cache.md#always-run-a-phase) on its phase.

## Use a custom command from the terminal or an agent

Add this entry under `phases` to print the path to your roadmap with `takumi roadmap`.

```yaml
  roadmap:
    cache: false
    commands:
      - echo "docs/ROADMAP.md"
    mcp:
      name: roadmap
      description: Print the roadmap path
      read_only: true
```

Start [Takumi’s MCP server](docs/user/ai-skills.md#mcp-server) with `takumi mcp serve`. The `mcp` block exposes `takumi_roadmap` to connected clients. Commands run with your permissions. To share the file contents without running a command, use an [MCP resource](docs/user/ai-skills.md#custom-tools-and-resources).

[![Takumi MCP server on Glama](https://glama.ai/mcp/servers/T-Fizz/takumi/badges/score.svg)](https://glama.ai/mcp/servers/T-Fizz/takumi)

## Work with multiple packages

List dependencies in each package's `takumi-pkg.yaml`. Takumi builds dependencies first, can run independent packages in parallel, and reuses cached results when inputs match.

```sh
takumi graph
takumi build --dry-run
takumi build
```

Use `takumi affected --since main` to list packages that changed since `main` and their dependents. Run `takumi test --affected` to test packages affected by local changes since `HEAD`.

## Logs and CI

Use `takumi test --verbose` to stream the full output. Find logs in `.takumi/logs/`.

Find each run's JSON summary in `.takumi/runs/<run-id>/summary.json`.

Define [pipelines](docs/user/commands/takumi_pipeline.md) in `takumi.yaml` to run several phases in order. Preview a pipeline with `takumi pipeline <name> --dry-run`.

## Other installation options

On macOS or Linux, review the scripts in your local Takumi checkout before installing. You need curl, tar, and either sha256sum or shasum.

```sh
cat install.sh uninstall.sh
TAKUMI_INSTALL_DIR="$HOME/.local/bin" sh install.sh
export PATH="$HOME/.local/bin:$PATH"
takumi --version
```

Rerun the installer to upgrade. To pin a version, set `TAKUMI_VERSION=v1.2.0`. To uninstall, run `TAKUMI_INSTALL_DIR="$HOME/.local/bin" sh uninstall.sh` or `brew uninstall T-Fizz/tap/takumi`.

For a manual install, download the archive and `checksums.txt` from the same [release](https://github.com/T-Fizz/takumi/releases). Compare the hash with the entry for the exact filename before extracting the executable to a directory on your PATH.

```sh
# macOS
shasum -a 256 takumi_1.2.0_darwin_arm64.tar.gz
```

```powershell
# Windows
Get-FileHash .\takumi_1.2.0_windows_amd64.zip -Algorithm SHA256
```

The checksum verifies file integrity. The publisher supplies both files.

## Documentation

- [Getting started](docs/user/getting-started.md)
- [Existing projects](docs/user/onboarding-existing-project.md)
- [Commands](docs/user/commands.md)
- [Configuration](docs/user/configuration.md)
- [Build cache](docs/user/cache.md)
- [Troubleshooting](docs/user/troubleshooting.md)
- [Benchmarks](docs/dev/benchmarks.md)
- [Release process](docs/dev/releasing.md)

## Contribute

[Pick a good first issue](https://github.com/T-Fizz/takumi/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) or [report a problem](https://github.com/T-Fizz/takumi/issues/new/choose). Include the command, what you expected and what happened. See [Contributing](CONTRIBUTING.md) for local checks and how to open a PR against `dev`.

## License

[GNU Affero General Public License v3.0](LICENSE)
