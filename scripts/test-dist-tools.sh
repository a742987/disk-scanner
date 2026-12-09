#!/usr/bin/env bash
# Fixture test for the manifest/checksum single source (FR-14). Runs in CI.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
PYTHON="${PYTHON:-python3}"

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
for f in SKILL.md install.sh install.ps1 scan-as-admin.bat install-offline.sh install-offline.ps1; do mk "$f"; done

# Pass 1: BASE manifest (inside the offline ZIPs).
INCLUDE_OFFLINE=0 sh "$ROOT/scripts/gen-manifest.sh" "$DIST" "$VERSION" "$BASE"
bash "$ROOT/scripts/check-dist.sh" "$DIST"
if grep -q '^  "offline":' "$DIST/agent-manifest.json"; then
    echo "base manifest must not contain the offline section" >&2; exit 1
fi

# Build the real offline/corpus ZIPs, then the FINAL manifest covering them.
"$PYTHON" "$ROOT/scripts/make-zips.py" "$DIST" "$VERSION"
INCLUDE_OFFLINE=1 sh "$ROOT/scripts/gen-manifest.sh" "$DIST" "$VERSION" "$BASE"
bash "$ROOT/scripts/check-dist.sh" "$DIST"

# Final key order: v1.3 fields stay put; v1.4 sections append after build.
[ "$(sed -n '1p' "$DIST/agent-manifest.json")" = "{" ]
[ "$(sed -n '2p' "$DIST/agent-manifest.json")" = '  "schema_version": 1,' ]
[ "$(sed -n '3p' "$DIST/agent-manifest.json")" = '  "tool": "disk-scanner",' ]
grep -q '^  "version": "v9.9.9",$' "$DIST/agent-manifest.json"
grep -q '^  "assets": {$' "$DIST/agent-manifest.json"
grep -q '"size_bytes": ' "$DIST/agent-manifest.json"
grep -q '^  "files": {$' "$DIST/agent-manifest.json"
grep -q '^  "offline": {$' "$DIST/agent-manifest.json"
grep -q '^  "corpus": {' "$DIST/agent-manifest.json"

# size_bytes must equal the file size (the volume-curve data source).
line="$(grep '"windows_amd64"' "$DIST/agent-manifest.json" | head -n1)"
want="$(printf '%s' "$line" | sed -n 's/.*"size_bytes": \([0-9]*\).*/\1/p')"
got="$(wc -c < "$DIST/disk-scanner-latest_windows_amd64.exe" | tr -d ' ')"
[ "$want" = "$got" ] || { echo "size_bytes drift: $want != $got" >&2; exit 1; }

# Offline ZIP contents and corpus contents (FR-15/19).
"$PYTHON" - "$DIST" <<'PY'
import sys, zipfile, os
dist = sys.argv[1]
offline = set(zipfile.ZipFile(os.path.join(dist, "disk-scanner-latest_offline_linux.zip")).namelist())
need = {
    "disk-scanner-latest_linux_amd64", "disk-scanner-latest_linux_arm64",
    "install.sh", "install-offline.sh", "SKILL.md",
    "agent-manifest.json", "checksums_sha256.txt", "OFFLINE-README.txt",
}
missing = need - offline
if missing:
    print("offline zip missing: " + ", ".join(sorted(missing)), file=sys.stderr)
    sys.exit(1)
corpus = set(zipfile.ZipFile(os.path.join(dist, "disk-scanner-latest_compat_corpus.zip")).namelist())
need = {"compat/parse.py", "compat/parse.js", "compat/run.sh", "compat/README.md",
        "compat/CORPUS-MANIFEST.json", "compat/golden/v1.1.0_envelope.json"}
missing = need - corpus
if missing:
    print("corpus zip missing: " + ", ".join(sorted(missing)), file=sys.stderr)
    sys.exit(1)
PY

# An unknown extra file must be rejected by the generator.
printf 'rogue\n' > "$DIST/rogue.bin"
if INCLUDE_OFFLINE=1 sh "$ROOT/scripts/gen-manifest.sh" "$DIST" "$VERSION" "$BASE" >/dev/null 2>&1; then
    echo "gen-manifest accepted an unexpected dist file" >&2
    exit 1
fi
rm "$DIST/rogue.bin"

# A missing offline ZIP must be rejected in final mode.
mv "$DIST/disk-scanner-latest_offline_darwin.zip" "$DIST/hidden.zip"
if INCLUDE_OFFLINE=1 sh "$ROOT/scripts/gen-manifest.sh" "$DIST" "$VERSION" "$BASE" >/dev/null 2>&1; then
    echo "gen-manifest accepted a missing offline ZIP" >&2
    exit 1
fi
mv "$DIST/hidden.zip" "$DIST/disk-scanner-latest_offline_darwin.zip"

# A deleted file must be caught by the bidirectional assertion.
rm "$DIST/SKILL.md"
if bash "$ROOT/scripts/check-dist.sh" "$DIST" >/dev/null 2>&1; then
    echo "check-dist accepted a missing file" >&2
    exit 1
fi
mk SKILL.md
INCLUDE_OFFLINE=1 sh "$ROOT/scripts/gen-manifest.sh" "$DIST" "$VERSION" "$BASE" >/dev/null

# A hidden manifest entry (file present in checksums only) must be caught.
sed -i '/^    "SKILL.md":/d' "$DIST/agent-manifest.json"
if bash "$ROOT/scripts/check-dist.sh" "$DIST" >/dev/null 2>&1; then
    echo "check-dist accepted a manifest entry gap" >&2
    exit 1
fi
INCLUDE_OFFLINE=1 sh "$ROOT/scripts/gen-manifest.sh" "$DIST" "$VERSION" "$BASE" >/dev/null

# A corrupted hash must be caught.
sed -i '0,/^[0-9a-f]/s/^[0-9a-f]/f/' "$DIST/checksums_sha256.txt"
if bash "$ROOT/scripts/check-dist.sh" "$DIST" >/dev/null 2>&1; then
    echo "check-dist accepted a corrupted checksum" >&2
    exit 1
fi

echo "test-dist-tools: OK"
