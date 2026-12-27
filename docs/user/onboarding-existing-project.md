# Add Takumi to an existing repository

Run `takumi status` from the repository root. If it already shows this workspace, skip initialization. If it shows a parent workspace, `takumi init` will add a package there. Keep [independent repositories](getting-started.md#independent-repositories) outside a shared workspace.

## 1. Initialize the workspace

```sh
takumi init --agent none
```

This creates `.takumi/`, `takumi.yaml` and a root `takumi-pkg.yaml`. Use `--agent codex` to add Codex instructions.

## 2. Set the package commands

For a single Go module, edit `takumi-pkg.yaml` in the repository root. Replace the commands with the ones you normally run.

```yaml
package:
  name: your-project
  version: 0.1.0
phases:
  build:
    commands:
      - go build ./...
  test:
    commands:
      - go test ./...
  lint:
    commands:
      - golangci-lint run
```

For a single package, continue with [validation](#4-validate-and-preview).

## 3. Split a project into packages

If each component has its own build, move the root package manifest into the first component and add one to each remaining component. Keep a root manifest only if the root also has commands of its own.

In this example, `services/api` uses the library in `internal`. Run each command from its package directory to check that it works.

```yaml
# internal/takumi-pkg.yaml
package:
  name: internal
  version: 0.1.0
phases:
  build:
    commands:
      - go build ./...
  test:
    commands:
      - go test ./...
```

```yaml
# services/api/takumi-pkg.yaml
package:
  name: api
  version: 1.0.0
dependencies:
  - internal
phases:
  build:
    commands:
      - go build -o ../../build/api .
  test:
    commands:
      - go test ./...
```

Takumi finds both manifests under the workspace root. The dependency on `internal` makes it build first. A change to `internal` also invalidates the cached build for `api`.

Add `build/` to `workspace.ignore` in `takumi.yaml` so binaries stay out of the cache key. Keep your existing ignore entries.

```yaml
# takumi.yaml
workspace:
  name: your-project
  ignore:
    - vendor/
    - node_modules/
    - .git/
    - build/                    # build outputs go here
```

## 4. Validate and preview

```bash
takumi validate                  # Check all configs for errors
takumi graph                     # See dependency order
takumi build --dry-run           # Preview what will run
```

In the two-package example, `takumi graph` should place `internal` in level 0 and `api` in level 1. Fix any missing dependencies before building.

## 5. Build and test

```sh
takumi build
takumi test
takumi build
takumi status
```

The second build should report cached packages if the inputs stayed the same. If a package runs again, check [what changed](cache.md).

## Optional setup

- [Runtime environments](configuration.md#variable-substitution) let you run setup commands for each package with `takumi env setup`.
- [Generate documentation](commands/takumi_docs_generate.md) to list the commands and packages in this workspace. Review generated files before committing them.
- [Track another repository](commands/takumi_checkout.md) with `takumi checkout <url>`. Use `takumi sync` to update tracked sources.
- [Connect an agent](ai-skills.md) and call `takumi_status` to verify its working directory.
