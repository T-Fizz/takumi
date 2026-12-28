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
takumi build
test "$(cat .takumi/greeting)" = "$(cat shared/message app/suffix)"
test "$(sort .takumi/executed)" = "$(printf 'app\nother\nshared')"
test "$(grep -v '^other$' .takumi/executed)" = "$(printf 'shared\napp')"
echo 'Cold build: shared before app, other independent'
takumi build
test "$(wc -l < .takumi/executed)" -eq 3
echo 'Second build: 0 commands rerun'

# The log is outside the package inputs. Check each build independently.
check_rebuild() {
    : > .takumi/executed
    takumi build "$@"
    test "$(cat .takumi/executed)" = "$(printf 'shared\napp')"
    test "$(cat .takumi/greeting)" = "$(cat shared/message app/suffix)"
}

echo welcome > shared/message
check_rebuild
echo 'Changed shared/message: shared and app rebuilt, other stayed cached'

git commit -qm change -- shared/message
changed=$(takumi affected --since HEAD~1)
echo "$changed"
echo "$changed" | grep -qw shared
echo "$changed" | grep -qw app
if echo "$changed" | grep -qw other; then exit 1; fi
# --affected compares against HEAD. Recreate the same delta in the working tree.
echo hi > shared/message
check_rebuild --affected --no-cache
echo 'Forced affected build: shared and app only'
grep -m1 'takumi build' .takumi/TAKUMI.md
