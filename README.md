# 匠 Takumi

Takumi runs the build and test commands you define in each repo. For example, `takumi test` can run `go test ./...` in a Go service and `npm test` in a web client.

## Install

Install once with Homebrew on macOS or Linux.

```sh
brew install T-Fizz/tap/takumi
```

## Set up a repo

At the root of an existing repo, run `takumi init` and choose **Skip** when prompted.

For a new project, run `takumi init --root my-project`, choose **Skip**, then `cd my-project`.

Replace the sample commands in `takumi-pkg.yaml`. A Go module can use these phases.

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

Repeat setup in each repo with its own commands. Each checkout keeps its own cache and logs.

Commit `takumi.yaml`, `takumi-pkg.yaml`, and `.takumi/TAKUMI.md` so teammates can run `takumi test` after cloning.

## Try the demo

The [demo](examples/quickstart/README.md) builds three packages in a temporary Git repo. The app depends on `shared`. The third package, `other`, builds independently.

Use a POSIX shell on macOS or Linux with Git 2.28+ and Go 1.26.2+. The first build may download Go modules. The demo itself runs offline.

```sh
git clone https://github.com/T-Fizz/takumi.git
cd takumi
go build -o ./build/takumi ./cmd/takumi
export PATH="$PWD/build:$PATH"
cat examples/quickstart/*/takumi-pkg.yaml
sh examples/quickstart/demo.sh
```

The demo prints these results as it runs.

```text
Cold build: shared before app, other independent
Second build: 0 commands rerun
Changed build: shared and app only
```

## Work with multiple packages

List dependencies in each package's `takumi-pkg.yaml`. Takumi builds dependencies first, runs independent packages in parallel, and reuses cached results when inputs match.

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

Rerun the installer to upgrade. To pin a version, set `TAKUMI_VERSION=v1.0.3`. To uninstall, run `TAKUMI_INSTALL_DIR="$HOME/.local/bin" sh uninstall.sh` or `brew uninstall T-Fizz/tap/takumi`.

For a manual install, download the archive and `checksums.txt` from the same [release](https://github.com/T-Fizz/takumi/releases). Compare the hash with the entry for the exact filename before extracting the executable to a directory on your PATH.

```sh
# macOS
shasum -a 256 takumi_1.0.3_darwin_arm64.tar.gz
```

```powershell
# Windows
Get-FileHash .\takumi_1.0.3_windows_amd64.zip -Algorithm SHA256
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
- [Contributing](CONTRIBUTING.md)

## License

[GNU Affero General Public License v3.0](LICENSE)
