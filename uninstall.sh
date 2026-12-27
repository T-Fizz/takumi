#!/bin/sh
set -eu
dir=${TAKUMI_INSTALL_DIR:-"$HOME/.local/bin"}
case "$dir" in /*) ;; *) exit 1 ;; esac
cd "$dir"
if [ ! -e takumi ] && [ ! -L takumi ]; then exit 0; fi
if [ -L takumi ] || [ -L .takumi.sha256 ] || [ ! -f takumi ] || [ ! -f .takumi.sha256 ]; then
    echo 'Refusing to remove unmanaged files' >&2
    exit 1
fi
if command -v sha256sum >/dev/null; then
    hash=$(sha256sum < takumi)
else
    hash=$(shasum -a 256 < takumi)
fi
test "${hash%% *}" = "$(cat .takumi.sha256)" || exit 1
rm takumi .takumi.sha256
