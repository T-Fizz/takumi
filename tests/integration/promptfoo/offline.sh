#!/bin/sh
set -eu
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export TAKUMI_BIN="$(cd ../../.. && pwd)/build/takumi"
export FIXTURE_DIR="$tmp/sample-platform" HOME="$tmp" PROMPTFOO_DISABLE_TELEMETRY=1 PROMPTFOO_DISABLE_UPDATE=1
unset ANTHROPIC_API_KEY OPENAI_API_KEY
(cd "$tmp" && "$TAKUMI_BIN" init --root sample-platform --agent claude)
cd "$FIXTURE_DIR"
mv takumi-pkg.yaml "$tmp/scaffold"
mkdir shared-lib api
for name in shared-lib api; do
    {
        echo "package:"
        echo "  name: $name"
        echo "  version: 1.0.0"
        if [ "$name" = api ]; then
            echo "dependencies:"
            echo "  - shared-lib"
        fi
        echo "phases:"
        echo "  build:"
        echo "    commands:"
        echo "      - echo $name"
    } > "$name/takumi-pkg.yaml"
done
"$TAKUMI_BIN" build
cd - >/dev/null
node_modules/.bin/promptfoo eval --no-cache --no-table -c promptfooconfig.yaml
