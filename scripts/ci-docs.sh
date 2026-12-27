#!/bin/sh
set -eu
export LC_ALL=C TZ=UTC
export COLUMNS=120 NO_COLOR=1
bin=./build/takumi
"$bin" docs check
for pass in 1 2; do
    "$bin" docs generate
    changes=$(git diff --name-only -- docs)
    extras=$(git ls-files --others --exclude-standard -- docs)
    if [ -n "$changes$extras" ]; then
        echo "$changes$extras"
        exit 1
    fi
done
"$bin" docs check
