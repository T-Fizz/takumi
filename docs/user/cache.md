# Why did a package rebuild?

Run the [three-package walkthrough](../../examples/quickstart/README.md). The first build executes all three packages. A second build with the same inputs reuses the saved results. Editing a source in shared invalidates shared and changes the dependency key for app.

Use `takumi build --dry-run` to inspect commands. Run `takumi affected --since HEAD~1` after a commit to inspect the change set. The build flag --affected compares against HEAD, so use it while your change is in the working tree. Use --no-cache to execute the selected commands again. A cache hit skips execution. Keep generated outputs outside hashed source inputs and check for missing artifacts when restoring a checkout.

Each independently initialized repo has its own .takumi state. See [configuration](configuration.md) for package manifests.
