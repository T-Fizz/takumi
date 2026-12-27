# Configuration Reference

Keep `takumi.yaml` at the workspace root and a `takumi-pkg.yaml` in each package directory. Add a version set if you need a shared list of versions.

## Workspace settings in `takumi.yaml`

`takumi init` creates this file with parallel execution enabled. If you write it by hand, set `settings.parallel` explicitly.

```yaml
workspace:
  name: my-project              # Required. Workspace display name.

  ignore:                       # Directories to skip during package scan and cache hashing.
    - vendor/
    - node_modules/
    - .git/
    - build/

  sources:                      # Tracked git repositories (managed by checkout/sync).
    shared-lib:
      url: git@github.com:org/shared-lib.git
      branch: main
      path: ./shared-lib        # Local clone path relative to workspace root.

  version-set:
    file: takumi-versions.yaml  # Path to version pinning file.

  settings:
    parallel: true              # Run independent packages concurrently.

  ai:
    agent: claude               # See the agent setup guide for supported names.
    instructions: takumi-ai.yaml  # Optional custom AI instructions file.
```

### Ignore Patterns

Entries in `ignore` match directory names at any depth. Trailing `/` is stripped for matching. Takumi always skips `.takumi/` and `.git/`.

## Package settings in `takumi-pkg.yaml`

Takumi scans the workspace for package manifests. Commands run from the directory that contains the manifest.

```yaml
package:
  name: api                     # Required. Package name (used in deps, logs, cache).
  version: 1.2.0                # Semver recommended (validated by `takumi validate`).

dependencies:                   # Other Takumi packages this depends on.
  - shared-lib                  # Must match the `name` field of another package.
  - utils

runtime:                        # Optional. Isolated environment per package.
  setup:                        # Commands to create the environment.
    - python -m venv "{{env_dir}}"
    - '"{{env_dir}}/bin/pip" install -r requirements.txt'
  env:                          # Env vars injected into all phase commands.
    VIRTUAL_ENV: "{{env_dir}}"
    PYTHONPATH: ./src

phases:                         # Named phases.
  build:
    pre:                        # Run before main commands.
      - echo "generating types"
    commands:                   # Main phase commands. Required if phase is defined.
      - go build -o ../../build/api .
    post:                       # Run after main commands.
      - echo "copying assets"
  test:
    commands:
      - go test ./...
  lint:
    commands:
      - golangci-lint run
  deploy:
    cache: false
    pre:
      - docker build -t api .
    commands:
      - kubectl apply -f k8s/

ai:                             # Optional. AI context for this package.
  description: "REST API service"
  notes:
    - "Uses OpenAPI codegen in build pre-step"
    - "Integration tests need DATABASE_URL"
  tasks:
    add-endpoint:
      description: "Add a new API endpoint"
      steps:
        - "Add route in routes.go"
        - "Add handler in handlers/"
        - "Run takumi build api && takumi test api"
```

### Variable Substitution

Takumi replaces `{{env_dir}}` with the absolute path to `.takumi/envs/<package-name>/` in `runtime.setup` commands and `runtime.env` values. Run `takumi env setup` to create the environment. Use `"$VIRTUAL_ENV/bin/python"` in a phase command to run the interpreter from this example.

### Phase Execution Order

Phases cache successful runs by default. Set `cache: false` for commands that need to print fresh output or run every time, including deployment and live E2E checks. See [phase caching](cache.md) and [MCP tools and resources](ai-skills.md#custom-tools-and-resources).

For each phase, commands run in order: `pre` → `commands` → `post`. If any command exits non-zero, execution stops immediately.

### Dependencies

Use the package names declared in other `takumi-pkg.yaml` files. Dependencies determine execution order and affect cache keys. A missing package prevents a cache hit. Use your language’s package manager for external libraries.

## Version pins in `takumi-versions.yaml`

Optional centralized version pinning. Referenced from `takumi.yaml` via `version-set.file`.

```yaml
version-set:
  name: release-2026Q2          # Display name for this version set.

  strategy: strict              # Valid: strict, prefer-latest, prefer-pinned.

  packages:                     # Dependency name → pinned version.
    react: "18.3.0"
    typescript: "5.4.0"
    node: "22.0.0"
    python: "3.12.0"
```

Use `takumi version-set check` to list the declared pins. Takumi checks the strategy name and includes the version file in cache keys. Your package manager still installs dependencies.

## Validation

Run `takumi validate` after editing a manifest. It checks package dependencies, pipelines and [MCP declarations](ai-skills.md#custom-tools-and-resources).

| Check | Severity |
|-------|----------|
| Empty workspace name | Error |
| Invalid AI agent | Error |
| Source missing URL | Error |
| Source missing path | Warning |
| Empty package name | Error |
| Invalid semver version | Warning |
| Null phase definition | Error |
| Phase with no commands | Warning |
| Runtime with no setup commands | Warning |
| Invalid version-set strategy | Error |
| Unresolved dependency references | Warning |
| Dependency cycles | Error |
