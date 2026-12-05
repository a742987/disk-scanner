#!/bin/sh
# disk-scanner one-shot agent bootstrap for Linux/macOS (INSTALL.md §2).
# Downloads the checksum-verified release binary into a user bin directory,
# installs the embedded agent skill pack, and verifies the whole chain.
# Red lines: no sudo, writes only under $HOME, no system PATH edits,
# never interactive — safe to run from a headless agent session.
set -eu

BASE="https://github.com/a742987/disk-scanner/releases/latest/download"

os="$(uname -s | tr '[:upper:]' '[:lower:]')"
arch="$(uname -m)"
case "$arch" in
    x86_64 | amd64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    *) echo "install.sh: unsupported arch: $arch" >&2; exit 1 ;;
esac
case "$os" in
    linux | darwin) ;;
    *) echo "install.sh: unsupported OS: $os (use install.ps1 on Windows)" >&2; exit 1 ;;
esac

asset="disk-scanner-latest_${os}_${arch}"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

echo "downloading ${asset} ..."
curl -fsSL "$BASE/$asset" -o "$tmp/disk-scanner"
curl -fsSL "$BASE/checksums_sha256.txt" -o "$tmp/checksums.txt"
chmod +x "$tmp/disk-scanner"

grep " ${asset}\$" "$tmp/checksums.txt" > "$tmp/one.txt"
if command -v sha256sum >/dev/null 2>&1; then
    ( cd "$tmp" && sha256sum -c one.txt )
else
    ( cd "$tmp" && shasum -a 256 -c one.txt ) # macOS
fi

bin_dir="$("$tmp/disk-scanner" setup --print-bin-dir)"
mkdir -p "$bin_dir"
mv "$tmp/disk-scanner" "$bin_dir/disk-scanner"
chmod +x "$bin_dir/disk-scanner"
echo "installed: $bin_dir/disk-scanner"
if [ "$(command -v disk-scanner 2>/dev/null || true)" != "$bin_dir/disk-scanner" ]; then
    echo "note: make sure $bin_dir is on PATH for future shells"
fi

"$bin_dir/disk-scanner" setup
"$bin_dir/disk-scanner" setup --check --json
echo "disk-scanner bootstrap complete."
