# Which packages rebuild?

With Takumi and Git 2.28+ installed, run `sh examples/quickstart/demo.sh` in a POSIX shell from the repo root. The [script](demo.sh) copies the example into a temporary Git repo and removes it on exit.

The `shared` package copies a message. The `app` package adds a suffix to make a greeting. The `other` package copies an unrelated note.

| Step | Result |
| --- | --- |
| Run `takumi build` | All three packages run. `shared` runs before `app`. |
| Run it again | All three results come from the cache. |
| Edit `shared/message` and run `takumi build` | `shared` and `app` run again. `other` stays cached. |
| Commit the edit and run `takumi affected --since HEAD~1` | Takumi lists `shared` as changed and `app` as a dependent. |
| Edit the message again and run `takumi build --affected --no-cache` | Only `shared` and `app` run, even with caching disabled. |

Each package appends its name to `.takumi/executed` when it runs. The script checks that log and the contents of the greeting. The last step uses a new edit because `--affected` compares the working tree with `HEAD`.
