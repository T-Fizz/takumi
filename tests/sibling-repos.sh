#!/bin/sh
set -eu
export PATH="$PWD/build:$PATH"
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
export HOME="$dir"
cd "$dir"
for repo in service client; do
    git init -q "$repo"
    (cd "$repo" && takumi init --agent none)
    # Use a real test phase and record executions outside the cache inputs.
    printf '%s\n' 'package:' "  name: $repo" '  version: 0.1.0' 'phases:' '  test:' '    commands:' "      - echo $repo >> ../$repo.log" > "$repo/takumi-pkg.yaml"
    (cd "$repo" && takumi validate && takumi test)
    test "$(cat "$repo.log")" = "$repo"
    git -C "$repo" add takumi.yaml takumi-pkg.yaml .takumi/TAKUMI.md
    git -C "$repo" -c user.name=Demo -c user.email=demo@example.invalid -c commit.gpgsign=false commit -qm init
    mkdir -p checkouts
    git clone -q --no-local "$repo" "checkouts/$repo"
    (cd "checkouts/$repo" && takumi validate && takumi test)
    test "$(cat "checkouts/$repo.log")" = "$repo"
done
test ! -e .takumi
cp -R client/.takumi snapshot
cp client/takumi-pkg.yaml client-copy
cp client/takumi.yaml client-workspace
(cd service && takumi test)
echo 'changed' > service/input
(cd service && takumi test)
test "$(wc -l < service.log)" -eq 2
test "$(wc -l < client.log)" -eq 1
diff -r snapshot client/.takumi
cmp client-copy client/takumi-pkg.yaml
cmp client-workspace client/takumi.yaml
echo "Two independent repos passed with one executable"
