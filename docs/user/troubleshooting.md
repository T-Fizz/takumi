# Troubleshooting

## Command missing

In a POSIX shell run `command -v takumi`, check that your chosen bin directory is on PATH, then run `takumi --version`. Check for an older binary after upgrades. See [installation](getting-started.md).

## Wrong workspace

Run `pwd` and `takumi status`. Takumi searches upward for .takumi. Check whether a parent directory already owns the workspace. For separate projects initialize sibling roots, then compare their status.

## Unexpected packages

Use `takumi graph` and check the ignore list in takumi.yaml. If the graph is invalid, run `takumi validate` and inspect dependencies in takumi-pkg.yaml. Missing or cyclic edges can block the entire workspace.

## Build failed

Read the command and its log path. Run `takumi build --dry-run`, review the phase command, and try the failing package with --no-cache. Check [cache behavior](cache.md) and [agent registration](ai-skills.md) if results differ between the terminal and a client.
