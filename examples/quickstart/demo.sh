#!/bin/sh
set -eu
cd "$(dirname "$0")"
demo=$(mktemp -d)
trap 'rm -rf "$demo"' EXIT
export HOME="$demo" GIT_CONFIG_NOSYSTEM=1
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE
mkdir "$demo/demo"
cp -R app shared other takumi.yaml "$demo/demo/"
cd "$demo/demo"
git init -q
git config user.name Demo
git config user.email demo@example.invalid
git add app shared other takumi.yaml
git commit -qm baseline
(cd "$demo" && takumi init --root quickstart --agent none)
mv "$demo/quickstart/.takumi" .takumi
takumi validate
takumi graph
takumi build --dry-run
takumi build --no-cache
test "$(cat .takumi/greeting)" = "$(cat shared/message app/suffix)"
test "$(sort .takumi/executed)" = "$(printf 'app\nother\nshared')"
test "$(grep -v '^other$' .takumi/executed)" = "$(printf 'shared\napp')"
echo 'Cold build: shared before app, other independent'
takumi build
test "$(wc -l < .takumi/executed)" -eq 3
echo 'Second build: 0 commands rerun'
echo welcome > shared/message
git commit -qm change -- shared/message
changed=$(takumi affected --since HEAD~1)
echo "$changed"
echo "$changed" | grep -w shared
echo "$changed" | grep -w app
if echo "$changed" | grep -w other; then exit 1; fi
# --affected compares against HEAD. Recreate the same delta in the working tree.
echo hi > shared/message
takumi build --affected --no-cache
test "$(tail -2 .takumi/executed)" = "$(printf 'shared\napp')"
test "$(wc -l < .takumi/executed)" -eq 5
echo 'Changed build: shared and app only'
grep -m1 'takumi build' .takumi/TAKUMI.md
