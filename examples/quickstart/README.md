# What changed?

Run `sh examples/quickstart/demo.sh` from the checkout with takumi on PATH. It uses Git 2.28+, sh and standard Unix utilities. Read the three takumi-pkg.yaml files and the script first. The script stages the example in a disposable repo, generates .takumi from a sibling scaffold, and deletes the temporary directory on exit.

```text
takumi validate
✓ All configs valid
takumi graph
3 packages in 2 levels
takumi build --dry-run
takumi build --no-cache
Cold build: shared before app, other independent
takumi build
3 cached
Second build: 0 commands rerun
takumi affected --since HEAD~1
2 packages affected (1 package direct, 1 package downstream)
takumi build --affected --no-cache
Changed build: shared and app only
```

The script commits one change to shared/message, then edits the file again because build --affected uses the working tree against HEAD. The execution log lives under .takumi outside package inputs. Disabling cache on the final build makes any extra execution visible.

The generated .takumi/TAKUMI.md says “Build packages in dependency order”. Try asking your agent “Read .takumi/TAKUMI.md, inspect the manifests, and show me the dry run for a change in shared. Which package can I skip?”

Record the output locally with `asciinema rec -c 'sh examples/quickstart/demo.sh' demo.cast` using asciinema 2, or use the transcript above.
