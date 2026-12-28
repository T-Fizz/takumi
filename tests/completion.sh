#!/bin/sh
set -eu

takumi="$PWD/build/takumi"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export HOME="$work"
cd "$work"

"$takumi" completion bash > takumi.bash
bash -n takumi.bash
BASH_ENV=/dev/null bash --noprofile --norc -c 'source "$1" && complete -p takumi' _ "$work/takumi.bash"

"$takumi" __complete init --ag > suggestions
if ! awk '$1 == "--agent" { found = 1 } END { exit !found }' suggestions; then
    echo "Expected --agent in Takumi completions for init --ag" >&2
    cat suggestions >&2
    exit 1
fi

echo "Takumi Bash completion checks passed"
