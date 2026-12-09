#!/bin/sh
# disk-scanner one-shot agent bootstrap for Linux/macOS (INSTALL.md §2).
# Manifest-driven (FR-11): asset name, URL, sha256 and version all come from
# agent-manifest.json; the manifest itself is verified against
# checksums_sha256.txt. Fail-closed with a stable machine-readable reason
# line. Red lines: no sudo, writes only under $HOME, no system PATH edits,
# never interactive — safe to run from a headless agent session.
set -eu

OWNER_REPO="a742987/disk-scanner"
BASE="${DISK_SCANNER_BASE:-https://github.com/${OWNER_REPO}/releases/latest/download}"
case "$BASE" in
    https://github.com/"$OWNER_REPO"/*) ;;
    *)
        echo "install.sh: DISK_SCANNER_BASE must stay under https://github.com/$OWNER_REPO/" >&2
        echo "install.sh: reason=base-url-not-allowed" >&2
        exit 1
        ;;
esac

fail() {
    echo "install.sh: $1" >&2
    echo "install.sh: reason=$2" >&2
    exit 1
}

# Fail closed BEFORE downloading when no hashing tool exists (FR-12).
if command -v sha256sum >/dev/null 2>&1; then
    hash_file() { sha256sum "$1" | cut -d' ' -f1; }
elif command -v shasum >/dev/null 2>&1; then
    hash_file() { shasum -a 256 "$1" | cut -d' ' -f1; }
else
    fail "no SHA-256 tool found (need sha256sum or shasum); install one and rerun" checksum-tool-missing
fi
command -v curl >/dev/null 2>&1 || fail "curl is required to download release assets" download-tool-missing

os="$(uname -s | tr '[:upper:]' '[:lower:]')"
arch="$(uname -m)"
case "$arch" in
    x86_64 | amd64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    *) fail "unsupported arch: $arch" unsupported-platform ;;
esac
case "$os" in
    linux | darwin) ;;
    *) fail "unsupported OS: $os (use install.ps1 on Windows)" unsupported-platform ;;
esac
key="${os}_${arch}"

tmp="$(mktemp -d)" || fail "cannot create a temporary directory" temp-dir-failed
trap 'rm -rf "$tmp"' EXIT

echo "downloading agent-manifest.json ..."
curl -fsSL "$BASE/agent-manifest.json" -o "$tmp/agent-manifest.json" ||
    fail "cannot download agent-manifest.json" manifest-download-failed
curl -fsSL "$BASE/checksums_sha256.txt" -o "$tmp/checksums_sha256.txt" ||
    fail "cannot download checksums_sha256.txt" manifest-download-failed

line="$(awk '{name=$2; sub(/^\*/,"",name); if (name == "agent-manifest.json") {print; exit}}' "$tmp/checksums_sha256.txt")"
[ -n "$line" ] || fail "checksums_sha256.txt has no agent-manifest.json entry" manifest-not-in-checksums
want="$(printf '%s\n' "$line" | awk '{print $1}')"
got="$(hash_file "$tmp/agent-manifest.json")" || fail "cannot hash agent-manifest.json" checksum-tool-failed
[ "$want" = "$got" ] || fail "agent-manifest.json sha256 mismatch" manifest-hash-mismatch

# The generator writes one asset object per line; this extracts ours and
# tolerates unknown fields everywhere else (forward compatibility).
entry="$(tr -d '\n' < "$tmp/agent-manifest.json" |
    grep -o "\"${key}\"[[:space:]]*:[[:space:]]*{[^}]*}" | head -n1 || true)"
[ -n "$entry" ] || fail "manifest has no asset for $key" manifest-asset-missing
json_str() { printf '%s' "$1" | sed -n "s/.*\"$2\"[[:space:]]*:[[:space:]]*\"\([^\"]*\)\".*/\1/p"; }
asset="$(json_str "$entry" file)"
url="$(json_str "$entry" url)"
sha="$(json_str "$entry" sha256)"
version="$(sed -n 's/.*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$tmp/agent-manifest.json" | head -n1)"
[ -n "$asset" ] && [ -n "$url" ] && [ -n "$sha" ] || fail "manifest asset entry is incomplete" manifest-invalid
case "$url" in
    https://github.com/"$OWNER_REPO"/*) ;;
    *) fail "manifest URL is outside $OWNER_REPO" manifest-url-not-allowed ;;
esac

echo "downloading $asset (disk-scanner ${version:-unknown}) ..."
curl -fsSL "$url" -o "$tmp/disk-scanner.new" || fail "cannot download $asset" asset-download-failed
got="$(hash_file "$tmp/disk-scanner.new")" || fail "cannot hash $asset" checksum-tool-failed
[ "$got" = "$sha" ] || fail "sha256 mismatch for $asset" asset-hash-mismatch
chmod +x "$tmp/disk-scanner.new" || fail "cannot mark the downloaded binary executable" install-failed

bin_dir="$("$tmp/disk-scanner.new" setup --print-bin-dir)" || fail "setup --print-bin-dir failed" print-bin-dir-failed
[ -n "$bin_dir" ] || fail "setup --print-bin-dir returned nothing" print-bin-dir-failed
mkdir -p "$bin_dir" || fail "cannot create $bin_dir" install-dir-failed
mv "$tmp/disk-scanner.new" "$bin_dir/disk-scanner" || fail "cannot move the binary into place" install-failed
chmod +x "$bin_dir/disk-scanner" || fail "cannot mark the installed binary executable" install-failed
echo "installed: $bin_dir/disk-scanner"
if [ "$(command -v disk-scanner 2>/dev/null || true)" != "$bin_dir/disk-scanner" ]; then
    echo "note: make sure $bin_dir is on PATH for future shells"
fi

check_args=""
if ! "$bin_dir/disk-scanner" setup; then
    echo "note: no agent harness detected; installing the binary only (later: disk-scanner setup --skill-dir DIR)"
    "$bin_dir/disk-scanner" setup --agent none || fail "disk-scanner setup --agent none failed" setup-failed
    check_args="--agent none"
fi
"$bin_dir/disk-scanner" setup --check --json $check_args || fail "setup --check reported failures" check-failed
echo "disk-scanner bootstrap complete."