#!/bin/sh
set -eu
umask 077
fail() { echo "$*" >&2; exit 1; }
for tool in uname curl tar awk mktemp chmod mv mkdir; do
    command -v "$tool" >/dev/null || fail "Missing $tool"
done
case "$(uname -s)" in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) fail "Use the release zip on Windows. POSIX installer supports Linux and macOS." ;;
esac
case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    *) fail "Unsupported architecture" ;;
esac
if command -v sha256sum >/dev/null; then
    digest() { sha256sum < "$1" | awk '{print $1}'; }
elif command -v shasum >/dev/null; then
    digest() { shasum -a 256 < "$1" | awk '{print $1}'; }
else
    fail "Install sha256sum or shasum"
fi
dir=${TAKUMI_INSTALL_DIR:-"$HOME/.local/bin"}
case "$dir" in /*) ;; *) fail "Use an absolute installation path" ;; esac
mkdir -p "$dir"
dest="$dir/takumi"
marker="$dir/.takumi.sha256"
for file in "$dest" "$marker"; do
    if [ -L "$file" ] || { [ -e "$file" ] && [ ! -f "$file" ]; }; then
        fail "Unexpected file type: $file"
    fi
done
if [ -f "$dest" ]; then
    [ -f "$marker" ] && [ "$(digest "$dest")" = "$(cat "$marker")" ] || fail "Unmanaged executable. Back it up first."
fi
tmp=$(mktemp -d "$dir/.takumi-install.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
repo=https://github.com/T-Fizz/takumi/releases
version=${TAKUMI_VERSION:-}
if [ -z "$version" ]; then
    url=$(curl -fsSL --proto '=https' -o /dev/null -w '%{url_effective}' "$repo/latest")
    version=${url##*/}
fi
echo "$version" | awk 'NR != 1 || !/^v?[0-9]+\.[0-9]+\.[0-9]+$/ {exit 1}' || fail 'Expected vX.Y.Z'
num=${version#v}
archive="takumi_${num}_${os}_${arch}.tar.gz"
base="$repo/download/v$num"
curl -fsSL --proto '=https' "$base/$archive" -o "$tmp/$archive"
curl -fsSL --proto '=https' "$base/checksums.txt" -o "$tmp/checksums.txt"
expected=$(awk -v file="$archive" '$2 == file {
    if (NF != 2 || length($1) != 64 || $1 ~ /[^0-9a-fA-F]/) bad=1
    count++; hash=tolower($1)
} END {if (bad || count != 1) exit 1; print hash}' "$tmp/checksums.txt") || fail "Invalid checksum entry"
[ "$(digest "$tmp/$archive")" = "$expected" ] || fail "Checksum mismatch"
tar -tvzf "$tmp/$archive" > "$tmp/list"
awk 'substr($1,1,1)!="-" || $NF !~ /^(takumi|LICENSE|README.md)$/ {bad=1}
     $NF=="takumi" {n++} END {exit (bad || n!=1)}' "$tmp/list" || fail "Unexpected archive members"
tar -xOzf "$tmp/$archive" takumi > "$tmp/takumi"
test -s "$tmp/takumi"
chmod 755 "$tmp/takumi"
digest "$tmp/takumi" > "$tmp/marker"
test -s "$tmp/marker"
if [ -f "$marker" ]; then cp "$marker" "$tmp/old"; fi
mv -f "$tmp/marker" "$marker"
if ! mv -f "$tmp/takumi" "$dest"; then
    if [ -f "$tmp/old" ]; then mv "$tmp/old" "$marker"; else rm -f "$marker"; fi
    fail "Could not install $dest"
fi
echo "Installed $dest (v$num)"
