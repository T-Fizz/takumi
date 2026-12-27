# Edit and preview the documentation

Edit guides in `docs/user/` or `docs/dev/`. The wiki also includes the README and the [three-package demo](../../examples/quickstart/README.md). Add new guides to `GUIDES` in [scripts/site.py](../../scripts/site.py).

## Generated references

Change command help in `src/cli/`. Edit the configuration examples in [docs.go](../../src/cli/docs.go) and package comments in the corresponding Go package. Rebuild before generating the reference pages.

```sh
make build
./build/takumi docs generate
./build/takumi docs check
git diff -- docs
```

## Local preview

Run from the repository root with Python 3.12.

```sh
python3 -B scripts/site.py --check --wiki private-preview/wiki --pages private-preview/site
python3 -B -m unittest discover -s scripts -p test_site.py
```

Open `private-preview/wiki/Home.md` to review navigation and `private-preview/site/index.html` to inspect the landing page. Repository links point to `main`.

For a layout check with Chrome installed, run `npm install --prefix build/layout-test playwright-core@1.57.0 --ignore-scripts` and `node scripts/layout.cjs`.

## Review a wiki update

To compare with a local mirror of the GitHub wiki, run `python3 -B scripts/wiki_diff.py private-preview/wiki-backup.git private-preview/wiki`. Review `private-preview/wiki.diff` and check for pages maintained by hand.

The generator uses source paths to distinguish pages such as `Docs-User-Packages` and `Docs-Dev-Packages`. Older links such as `Packages` and `AI-Agent-Setup` still resolve.

The [wiki workflow](../../.github/workflows/wiki.yml) checks `.takumi-wiki.json` before updating managed pages. It stops if a page was edited by hand or a new title conflicts with an existing page. Review the original pages and manifest together before enabling sync in the `reviewed-wiki` environment. To undo an update, revert the wiki commit and the source change.
