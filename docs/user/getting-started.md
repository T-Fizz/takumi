# Getting Started

Install Takumi once. Each repository keeps its own commands, cache and logs.
Try the [three-package demo](../../examples/quickstart/README.md) to see which packages rebuild after a change.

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

## Independent repositories

From the directory containing `service` and `client`, initialize each repository. This example adds Codex instructions only to `service`.

```sh
(cd service && takumi init --agent codex)
(cd client && takumi init --agent none)
```

Edit `takumi-pkg.yaml` in each repository to set its commands. Keep `takumi.yaml` and `.takumi/` at each root. Run `takumi status` inside each checkout to confirm the workspace name.

See [existing repositories](onboarding-existing-project.md) for a project with several packages.

## Create a New Project

```bash
takumi init --root my-project --agent none
cd my-project
```

The new directory contains three files.

```
my-project/
├── .takumi/              # Workspace marker
│   └── TAKUMI.md         # Workspace instructions
├── takumi.yaml           # Workspace config
└── takumi-pkg.yaml       # Root package config
```

Omit `--agent none` to choose an agent during setup. See [agent setup and MCP](ai-skills.md) for supported clients.

## Set the build and test commands

For a Go module, replace the sample phases in `takumi-pkg.yaml` with the following. Use your own package name and version.

```yaml
package:
  name: my-project
  version: 0.1.0
phases:
  build:
    commands:
      - go build ./...
  test:
    commands:
      - go test ./...
```

## Build and test

Run these commands in the repository after adding your source files.

```sh
takumi validate
takumi build --dry-run
takumi build
takumi test
```

A second run with the same inputs can reuse a [cached result](cache.md). Use `takumi test --no-cache` for a fresh run.

To add a command such as `takumi lint`, define a `lint` phase alongside `build` and `test`. See [configuration](configuration.md) for examples and the [command reference](commands.md) for flags.
