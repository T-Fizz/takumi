---
name: takumi
description: Inspect package dependencies, explain what will rebuild, and run requested builds or tests in a Takumi workspace.
---

Use the Takumi server for the current checkout. Check the workspace name with `takumi_status` before running commands. If it refers to another repo, stop and report the mismatch.

- For a change impact question, use `takumi_affected` and `takumi_graph`. Identify direct changes and downstream dependents separately.
- For a build preview, use `takumi build --dry-run` in the workspace root. A preview should leave build commands unexecuted.
- For a requested build or test, review the package commands and hooks first. Call `takumi_build` or `takumi_test` and report failures, cache hits and log paths. A cache hit skips execution.
- For project documents, prefer MCP resources when available. Read a custom tool's description and check its phase before calling it. A read-only hint does not restrict shell access.

Respect the workspace's access profile. If it omits a tool, explain what is unavailable and leave that action to the user.
