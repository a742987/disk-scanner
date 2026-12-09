#!/bin/sh
# Offline bootstrap for the disk-scanner offline ZIP (FR-15). Uses ONLY files
# in this directory: verifies the local binary against the bundled
# checksums_sha256.txt, installs it under the user bin dir, runs setup, and
# ends with the machine-readable check. No network, no admin, no prompts.
set -eu

DIR="$(cd "$(dirname "$0")" && pwd)"
fail() {
    echo "install-offline.sh: $1" >&2
    echo "install-offline.sh: reason=$2" >&2
    exit 1
}

os="$(uname -s | tr '[:upper:]' '[:lower:]')"
arch="$(uname -m)"
case "$arch" in
    x86_64 | amd64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    *) fail "unsupported arch: $arch" unsupported-platform ;;
esac
case "$os" in
    linux | darwin) ;;
    *) fail "unsupported OS: $os (use install-offline.ps1 on Windows)" unsupported-platform ;;
esac
asset="disk-scanner-latest_${os}_${arch}"
src="$DIR/$asset"
[ -f "$src" ] || fail "missing $asset in this offline package" asset-missing

if command -v sha256sum >/dev/null 2>&1; then
    hash_file() { sha256sum "$1" | cut -d' ' -f1; }
elif command -v shasum >/dev/null 2>&1; then
    hash_file() { shasum -a 256 "$1" | cut -d' ' -f1; }
else
    fail "no SHA-256 tool found (need sha256sum or shasum)" checksum-tool-missing
fi
line="$(awk -v n="$asset" '{name=$2; sub(/^\*/,"",name); if (name == n) {print; exit}}' "$DIR/checksums_sha256.txt")"
[ -n "$line" ] || fail "checksums_sha256.txt has no entry for $asset" checksum-entry-missing
want="$(printf '%s\n' "$line" | awk '{print $1}')"
got="$(hash_file "$src")" || fail "cannot hash $asset" checksum-tool-failed
[ "$got" = "$want" ] || fail "sha256 mismatch for $asset" asset-hash-mismatch

chmod +x "$src" || fail "cannot mark $asset executable" install-failed
bin_dir="$("$src" setup --print-bin-dir)" || fail "setup --print-bin-dir failed" print-bin-dir-failed
[ -n "$bin_dir" ] || fail "setup --print-bin-dir returned nothing" print-bin-dir-failed
mkdir -p "$bin_dir" || fail "cannot create $bin_dir" install-dir-failed
cp "$src" "$bin_dir/disk-scanner" || fail "cannot copy the binary into place" install-failed
chmod +x "$bin_dir/disk-scanner" || fail "cannot mark the installed binary executable" install-failed
echo "installed: $bin_dir/disk-scanner"

check_args=""
if ! "$bin_dir/disk-scanner" setup; then
    echo "note: no agent harness detected; installing the binary only (later: disk-scanner setup --skill-dir DIR)"
    "$bin_dir/disk-scanner" setup --agent none || fail "setup --agent none failed" setup-failed
    check_args="--agent none"
fi
"$bin_dir/disk-scanner" setup --check --json $check_args || fail "setup --check reported failures" check-failed
echo "disk-scanner offline bootstrap complete."