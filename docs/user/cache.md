# Why did a package rebuild?

Run the [three-package walkthrough](../../examples/quickstart/README.md). The first build executes all three packages. A second build with the same inputs reuses the saved results. Editing a file in `shared` rebuilds both `shared` and its dependent `app`.

Run `takumi build --dry-run` to see which packages would run. Even when you select one package, Takumi checks its dependencies without running them.

- Source edits, file moves, permission changes and lockfile updates inside a package invalidate that package and its dependents.
- Runtime setup and cleanup clear cached results for the selected package and its dependents. Even a failed setup can leave dependencies changed.
- Package versions, commands, declared environment values, dependencies and command arguments also affect the key.
- Changes to `takumi.yaml`, the workspace version set, Takumi’s release version or the platform invalidate all packages in the workspace.

Takumi skips ignored directories, `.git/` and `.takumi/`. Missing dependencies or unreadable inputs prevent a cache hit. A hit skips execution and does not restore missing artifacts or replay output.

## Run once without the cache

Run `takumi build --no-cache` to force a fresh build, even with `cache: true`. The flag also works with `test`, `run` and custom commands. It skips hashing, lookup and storage for this run. Existing entries stay on disk. The next normal run checks the inputs again.

## Always run a phase

Use `cache: false` for commands that print fresh output or rely on services, inherited environment variables or files outside the package and its declared dependencies.

Add this example to `takumi-pkg.yaml` to create a custom command named `takumi roadmap`.

```yaml
phases:
  roadmap:
    cache: false
    commands:
      - echo "docs/ROADMAP.md"
```

Run `takumi roadmap` twice. Both runs print `docs/ROADMAP.md`. The longer form, `takumi run roadmap`, runs the same phase.

Caching defaults to enabled. A phase or pipeline stage with `cache: false` disables caching even when the other sets `cache: true`. Packages that depend on the uncached phase also run again. Independent packages keep their own settings.
