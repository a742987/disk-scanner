#!/usr/bin/env bash
# Fixture test for the manifest/checksum single source (FR-14). Runs in CI.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

VERSION="v9.9.9"
BASE="https://github.com/a742987/disk-scanner/releases/download/test"
DIST="$TMP/dist"
mkdir -p "$DIST"
mk() { printf 'fixture content for %s\n' "$1" > "$DIST/$1"; }
for target in windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
    os="${target%/*}"; arch="${target#*/}"
    ext=""; [ "$os" = windows ] && ext=".exe"
    mk "disk-scanner_${VERSION}_${os}_${arch}${ext}"
    mk "disk-scanner-latest_${os}_${arch}${ext}"
done
for f in SKILL.md install.sh install.ps1 scan-as-admin.bat; do mk "$f"; done

sh "$ROOT/scripts/gen-manifest.sh" "$DIST" "$VERSION" "$BASE"
bash "$ROOT/scripts/check-dist.sh" "$DIST"

# Key order is the machine contract: generated fields never move.
[ "$(sed -n '1p' "$DIST/agent-manifest.json")" = "{" ]
[ "$(sed -n '2p' "$DIST/agent-manifest.json")" = '  "schema_version": 1,' ]
[ "$(sed -n '3p' "$DIST/agent-manifest.json")" = '  "tool": "disk-scanner",' ]
grep -q '^  "version": "v9.9.9",$' "$DIST/agent-manifest.json"
grep -q '^  "assets": {$' "$DIST/agent-manifest.json"
grep -q '"size_bytes": ' "$DIST/agent-manifest.json"
grep -q '^  "files": {$' "$DIST/agent-manifest.json"
grep -q '^  "build": {"go_version": ' "$DIST/agent-manifest.json"

# size_bytes must equal the file size (the volume-curve data source).
line="$(grep '"windows_amd64"' "$DIST/agent-manifest.json" | head -n1)"
want="$(printf '%s' "$line" | sed -n 's/.*"size_bytes": \([0-9]*\).*/\1/p')"
got="$(wc -c < "$DIST/disk-scanner-latest_windows_amd64.exe" | tr -d ' ')"
[ "$want" = "$got" ] || { echo "size_bytes drift: $want != $got" >&2; exit 1; }

# An unknown extra file must be rejected by the generator.
printf 'rogue\n' > "$DIST/rogue.bin"
if sh "$ROOT/scripts/gen-manifest.sh" "$DIST" "$VERSION" "$BASE" >/dev/null 2>&1; then
    echo "gen-manifest accepted an unexpected dist file" >&2
    exit 1
fi
rm "$DIST/rogue.bin"

# A deleted file must be caught by the bidirectional assertion.
rm "$DIST/SKILL.md"
if bash "$ROOT/scripts/check-dist.sh" "$DIST" >/dev/null 2>&1; then
    echo "check-dist accepted a missing file" >&2
    exit 1
fi
mk SKILL.md
sh "$ROOT/scripts/gen-manifest.sh" "$DIST" "$VERSION" "$BASE" >/dev/null

# A hidden manifest entry (file present in checksums only) must be caught.
sed -i '/^    "SKILL.md":/d' "$DIST/agent-manifest.json"
if bash "$ROOT/scripts/check-dist.sh" "$DIST" >/dev/null 2>&1; then
    echo "check-dist accepted a manifest entry gap" >&2
    exit 1
fi
sh "$ROOT/scripts/gen-manifest.sh" "$DIST" "$VERSION" "$BASE" >/dev/null

# A corrupted hash must be caught.
sed -i '0,/^[0-9a-f]/s/^[0-9a-f]/f/' "$DIST/checksums_sha256.txt"
if bash "$ROOT/scripts/check-dist.sh" "$DIST" >/dev/null 2>&1; then
    echo "check-dist accepted a corrupted checksum" >&2
    exit 1
fi

echo "test-dist-tools: OK"
