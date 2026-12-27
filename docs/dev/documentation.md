# Preview the guides locally

Run from repository root with Python 3.12.

```sh
python3 -B scripts/site.py --check --wiki private-preview/wiki --pages private-preview/site
python3 -B -m unittest discover -s scripts -p test_site.py
python3 -B scripts/wiki_diff.py private-preview/wiki-backup.git private-preview/wiki
```

Open private-preview/site/index.html. The static page uses the README and links to the repository for full guides. Links target main after merge. To check narrow viewports and focus order, install Chrome, run `npm install --prefix build/layout-test playwright-core@1.57.0 --ignore-scripts` and then `node scripts/layout.cjs`.

GitHub Pages is disabled. The output directory can be served from a repository subpath. Review social metadata and choose a canonical URL before activation.

Each Markdown source has a unique path-based Wiki title. For example, Docs-User-Packages is the workspace map and Docs-Dev-Packages describes Go packages. Older callers can use Packages, Ai-Skills or AI-Agent-Setup. Commands live under Docs-User-Commands-*.

For a first migration, review the diff against a fresh Wiki mirror and classify every old page. Unowned Home, sidebar and aliases block automatic sync. Preserve manual content and adopt the approved pages and their matching .takumi-wiki.json together in one reviewed Wiki change. Only then configure the reviewed-wiki environment, WIKI_ENABLED and main-only dispatch. Future sync checks prior file hashes, rejects collisions and removes only stale managed pages. Restore a single page by reverting the corresponding Wiki commit and reverting the source change. Run the preview again before any approved sync.
