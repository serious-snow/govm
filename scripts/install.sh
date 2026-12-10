#!/bin/sh
set -eu

case $(uname -s) in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) echo 'govm: this installer supports macOS and Linux' >&2; exit 1 ;;
esac
case $(uname -m) in
    x86_64 | amd64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    i?86) arch=386 ;;
    *) echo 'govm: unsupported CPU architecture' >&2; exit 1 ;;
esac
if [ "$os/$arch" = darwin/386 ]; then
    echo 'govm: unsupported CPU architecture on macOS' >&2
    exit 1
fi

bin_dir="${GOVM_HOME:-$HOME/.govm}"/bin
case $bin_dir in
    /*) ;;
    *) bin_dir="$PWD/$bin_dir" ;;
esac
mkdir -p "$bin_dir"
work_dir=$(mktemp -d "$bin_dir/.govm-install.XXXXXXXX")
trap 'rm -rf "$work_dir"' EXIT
trap 'exit 1' HUP INT TERM

release_url=https://github.com/serious-snow/govm/releases/latest/download
asset="govm_${os}_${arch}.tar.gz"
curl --proto '=https' --proto-redir '=https' -fsSL -o "$work_dir/$asset" "$release_url/$asset"
curl --proto '=https' --proto-redir '=https' -fsSL -o "$work_dir/checksums.txt" "$release_url/checksums.txt"

expected=$(awk -v asset="$asset" '$2 == asset { print tolower($1); exit }' "$work_dir/checksums.txt")
if command -v sha256sum >/dev/null 2>&1; then
    actual=$(sha256sum < "$work_dir/$asset")
else
    actual=$(shasum -a 256 < "$work_dir/$asset")
fi
actual=${actual%% *}
if [ "$expected" != "$actual" ]; then
    echo "govm: SHA-256 verification failed for $asset" >&2
    exit 1
fi

tar -xzf "$work_dir/$asset" -C "$work_dir" govm
chmod 755 "$work_dir/govm"
if [ -d "$bin_dir/govm" ]; then
    echo "govm: $bin_dir/govm is a directory" >&2
    exit 1
fi
mv -f "$work_dir/govm" "$bin_dir/govm"
printf 'Installed govm at %s\n' "$bin_dir/govm"
if [ "$(command -v go || :)" != "$bin_dir/go" ]; then
    quoted_path=$(printf '%s' "$bin_dir/govm" | sed "s/'/'\\\\''/g")
    printf "Run this command to configure PATH.\n  '%s' setup\n" "$quoted_path"
    printf 'Then open a new terminal and run govm --version.\n'
fi
