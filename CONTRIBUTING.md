# Your first change

Pick a small problem you can reproduce. Check [existing issues](https://github.com/T-Fizz/takumi/issues) and [open PRs](https://github.com/T-Fizz/takumi/pulls), then describe your approach on the issue before a substantial change.

For a local CLI change, use Git and Go 1.26.2 or newer. From the repository root run the following.

```sh
go test -count=1 ./src/cli -run TestAgentByName
go build -o ./build/takumi ./cmd/takumi
./build/takumi init --help
```

Try a small example such as improving an agent flag's help text. Change the Cobra definition, check the output and regenerate the command pages. Run `./build/takumi docs generate` twice and review `git diff -- docs`.

Open your PR against `dev`. Maintainers group changes into one release commit on `main`. Use a title like `docs(init): explain the agent prompt`. Include your before and after output, tests and platform in the PR. A maintainer will review the change and ask for adjustments before squash merge.

See [coding conventions](docs/dev/contributing.md), [all local checks](docs/dev/testing.md), [release titles](docs/dev/releasing.md) and [private reporting](SECURITY.md). Contributions use the existing [AGPL-3.0 license](LICENSE).
