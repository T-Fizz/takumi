# Release operations

Keep one commit per release on `main`. Collect work on `dev`, including docs, CI changes and fixes. Open a release PR only when the batch is ready to ship.

1. Start a fresh release branch from the latest `origin/main`. Squash the reviewed changes from `dev` into one commit. Include the PR links, contributor credits and any breaking change footer.
2. Choose a title for the largest version bump in the batch. End the commit subject with the planned version, for example `feat: add workspace pipelines (v1.1.0)`. Hold maintenance-only batches on `dev` for the next release.
3. Run `sh scripts/release.sh` with full history and tags. Check that the JSON plan proposes exactly one new version for the release commit. Stop if it proposes a backfill or skips the batch.
4. Use the commit subject as the PR title. The `release-version` check requires one commit based on the latest `main` and compares the version with the release plan. A breaking change must appear in both the PR and the commit. Review the PR and squash once. Preserve the title and contributor trailers. Confirm the final SHA and version before publication. Retry a failed publication on the same SHA.
5. Start the next batch from the released commit. Carry over any pending changes separately.

| Squash title | Effect |
|---|---|
| feat!: remove flag or any valid type with BREAKING CHANGE: description in the body | Major |
| feat(ui): add status | Minor |
| fix: preserve spaces, perf, refactor, revert | Patch |
| docs, test, ci, chore, style, build, benchmark | Keep on dev until the next release |
| Other title or merge commit | Stop for review |

Keep the version in parentheses when editing the squash message. GitHub may append a PR number. The planner checks the final subject again before publication. Each release tag points to the merged SHA after CI and approval.

## Version history

The planner follows first-parent history. The `v1.0.3` snapshot at `ea7b7215cc282104754fffcb99a5ac12782a04c3` has the same tree as the original release. Earlier tags still point to the original commits. Fetch all tags before planning so the script can detect conflicts and verify retries. To inspect a checkpoint, set `CUTOVER` to its full first-parent SHA.

The linker embeds the release tag without its leading `v`. The version in `takumi-pkg.yaml` belongs to the local package and stays unchanged during publication.

## Preview the release history

Run `python3 -B scripts/history.py private-preview/release-tree` from a full checkout with a current `origin/main`. Choose a fresh output directory each time. The preview uses committed files only.

```sh
git -C private-preview/release-tree/releases.git log --oneline main
git -C private-preview/release-tree/releases.git diff --stat main staging
```

The isolated `main` has one commit per stable release. The `staging` branch also includes any work since the last release. Check `mapping.csv` for the original and preview commit IDs and their shared tree IDs. Keep the bundle and contributor inventory private.

The preview gives each commit a new ID. Original signatures apply only to the original commits. The old tags would still point into the original history. If you regenerate the preview, compare the new baseline SHA and tree with the pinned commit before using it.

## Publication checks

Verify branch and tag protections, required checks, the `production-release` environment and the tap credential before enabling `RELEASES_ENABLED`. Limit publication to reviewed commits on `main`. The workflow checks each candidate under a single publisher lock. It creates the tag and runs GoReleaser in the same workflow because [token-created tags may suppress follow-up runs](https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/trigger-a-workflow).

## Retry a failed release

Dispatch **Reconcile releases** on `main` with the same full first-parent SHA. The workflow checks tag ownership, binary versions, checksums, provider digests and the tap. It resumes missing uploads and stops on conflicting versions or digests.

For duplicate release names, check the numeric release ID before retrying a draft. For a checksum mismatch, inspect the original build environment and provenance. Never move a published tag. Submit code fixes in a new PR.

## Homebrew

The publisher renders `Formula/takumi.rb` in `T-Fizz/homebrew-tap` from `scripts/takumi.rb.in` and the verified release checksums. The same template applies when retrying an older release. Check all four stable download URLs and digests against `checksums.txt`.

The formula's `head` block tracks the protected `dev` branch. Merging a PR there makes its commit available to `--HEAD` users without creating a tag or changing the stable downloads. Test stable and HEAD in separate clean environments with `brew test T-Fizz/tap/takumi`. Verify each reports the expected version and installs only `takumi`.

## Glama

CI runs the packaged Linux executable in an empty directory and checks that MCP lists all six built-in tools. This check runs before publication and needs no credentials.

In [Glama’s Dockerfile settings](https://glama.ai/mcp/servers/T-Fizz/takumi/admin/dockerfile), select Python 3.12 and replace the pinned download command with one build step.

```sh
python scripts/glama.py --install
```

Enter `./takumi`, `mcp` and `serve` as separate CMD arguments. Glama adds the proxy. No environment variables are required.

The installer checks that the latest stable GitHub release points to the tip of `main`. It verifies the Linux archive checksum, CLI version and tool definitions. If a newer commit has landed on `main`, wait for its stable release before retrying.

Test the build on Glama before enabling automatic publication from GitHub releases under [Releases](https://glama.ai/mcp/servers/T-Fizz/takumi/admin/releases). A push to `dev` does not publish a release. For a failed or missed build, follow [Glama’s manual release process](https://glama.ai/blog/2026-03-15-how-to-make-a-release). Check the published version, [tool list](https://glama.ai/mcp/servers/T-Fizz/takumi/schema) and [quality ratings](https://glama.ai/mcp/servers/T-Fizz/takumi/admin/tdqs).
