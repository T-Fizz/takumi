# Release operations

Keep one commit per release on `main`. Collect work on `dev`, including docs, CI changes and fixes. Open a release PR only when the batch is ready to ship.

1. Start a fresh release branch from the latest `origin/main`. Squash the reviewed changes from `dev` into one commit. Include the PR links, contributor credits and any breaking change footer.
2. Choose a title for the largest version bump in the batch. For example, use `feat: add workspace pipelines` for a feature bundled with bug fixes. Hold maintenance-only batches on `dev` for the next release.
3. Run `sh scripts/release.sh` with full history and tags. Check that the JSON plan proposes exactly one new version for the release commit. Stop if it proposes a backfill or skips the batch.
4. Review the release PR against `main`, run the checks and squash once. Preserve the title and contributor trailers. Confirm the final SHA and version before publication. Retry a failed publication on the same SHA.
5. Start the next batch from the released commit. Carry over any pending changes separately.

| Squash title | Effect |
|---|---|
| feat!: remove flag or any valid type with BREAKING CHANGE: description in the body | Major |
| feat(ui): add status | Minor |
| fix: preserve spaces, perf, refactor, revert | Patch |
| docs, test, ci, chore, style, build, benchmark | Keep on dev until the next release |
| Other title or merge commit | Stop for review |

The planner selects a baseline from the first-parent history. On the original branch it uses the last stable tag through `2cca91b`. On the rewritten branch it recognizes the exact `v1.0.3` snapshot at `ea7b7215cc282104754fffcb99a5ac12782a04c3`. That commit has the same tree as the published release. The historical tags keep their original targets.

Run `sh scripts/release.sh` from a full checkout. The first plan after the rewrite should contain a single minor bump from `v1.0.3` to `v1.1.0`. The planner works with an empty tag list at that boundary. Fetch all tags for subsequent runs so retries can verify existing releases and detect conflicts. To review a specific checkpoint, set `CUTOVER` to its full first-parent SHA.

The module linker embeds the tag without its v. takumi-pkg.yaml carries the workspace package version used in local package discovery. Publishing never increments that field.

## Preview the release history

Run `python3 -B scripts/history.py private-preview/release-tree` from a full checkout with a current `origin/main`. Choose a fresh output directory each time. The preview uses committed files only.

```sh
git -C private-preview/release-tree/releases.git log --oneline main
git -C private-preview/release-tree/releases.git diff --stat main staging
```

The isolated `main` has one commit per stable release. The `staging` branch also includes any work since the last release. Check `mapping.csv` for the original and preview commit IDs and their shared tree IDs. Keep the bundle and contributor inventory private.

The preview gives each commit a new ID. Original signatures apply only to the original commits. The old tags would still point into the original history. If you regenerate the preview, compare the new baseline SHA and tree with the pinned commit before using it.

## Rehearse before activation

Use full history and fetch tags. Review the cutover and plan with the maintainer. Protect main and tags, require the aggregate check, restrict the production-release environment to main with required reviewers, verify the tap credential and explicitly enable RELEASES_ENABLED only after review. The gated workflow calls checks on the candidate SHA, then verifies each older release candidate's checks under a single publisher lock. Tag creation and GoReleaser run in that workflow because [token-created tags may suppress follow-up runs](https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/trigger-a-workflow).

For a retry, dispatch Reconcile releases on main with the full first-parent SHA. A failure halts at the first unresolved version. The job checks tag ownership, binary version, archive checksums, provider digests and the tap before advancing. Missing files resume individually. Keep runners, build tools and GoReleaser pinned. If any digest differs, halt and inspect the original build and provenance. Repair permissions or restore the exact build environment. Fix released code through a new fix: PR. Keep historical tags immutable. A tap-only failure can be retried on the original SHA. For a stale client, pin the last known good version from releases while the fix is reviewed.

The publisher renders `Formula/takumi.rb` in `T-Fizz/homebrew-tap` from `scripts/takumi.rb.in` and the verified release checksums. The same template applies when retrying an older release. Check all four stable download URLs and digests against `checksums.txt`.

The formula's `head` block tracks the protected `dev` branch. Merging a PR there makes its commit available to `--HEAD` users without creating a tag or changing the stable downloads. Test stable and HEAD in separate clean environments with `brew test T-Fizz/tap/takumi`. Verify each reports the expected version and installs only `takumi`.

Review the gated scripts as a separate change before granting any write permissions. A draft can share a historical release name with a published release. The publisher stops on a duplicate for the proposed version. Verify partial drafts by numeric release ID. Test the activation workflow in a separate approved rehearsal before enabling production.
