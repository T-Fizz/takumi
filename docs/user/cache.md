# Why did a package rebuild?

Run the [three-package walkthrough](../../examples/quickstart/README.md). The first build executes all three packages. A second build with the same inputs reuses the saved results. Editing a source in shared invalidates shared and changes the dependency key for app.

Use `takumi build --dry-run` to inspect commands. Run `takumi affected --since HEAD~1` after a commit to inspect the change set. The build flag --affected compares against HEAD, so use it while your change is in the working tree. Use --no-cache to execute the selected commands again. A cache hit skips execution. Keep generated outputs outside hashed source inputs and check for missing artifacts when restoring a checkout.

Each independently initialized repo has its own .takumi state. See [configuration](configuration.md) for package manifests.

## Always run a phase

A cache hit skips the commands and does not replay their output. For a command that prints a path or performs a side effect, set `cache: false` in `takumi-pkg.yaml`.

```yaml
phases:
  roadmap:
    cache: false
    commands:
      - echo "docs/ROADMAP.md"
```

Both `takumi roadmap` and `takumi run roadmap` now print the path on every invocation. The phase skips hashing, cache lookup and storage. Its dependents in the same run also execute because their input has no cache key. Independent packages keep their own settings.

Caching defaults to enabled. A phase or pipeline stage with `cache: false` disables it even when the other sets `cache: true`. Use `--no-cache` to bypass caching once for all selected packages. Existing entries stay on disk.
