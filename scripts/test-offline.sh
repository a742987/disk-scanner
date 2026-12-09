#!/usr/bin/env bash
# FR-15 acceptance fixture: build the offline ZIP families, extract the Linux
# one, and run the offline installer with a stub binary. No network is used.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
PYTHON="${PYTHON:-python3}"

VERSION="v9.9.9"
BASE="https://github.com/a742987/disk-scanner/releases/download/test"
DIST="$TMP/dist"
STUB_BIN="$TMP/stub-bin"
HOME_TMP="$TMP/home"
EXTRACT="$TMP/extract"
mkdir -p "$DIST" "$STUB_BIN" "$HOME_TMP" "$EXTRACT"

cat > "$DIST/disk-scanner-latest_linux_amd64" <<'STUB'
#!/bin/sh
case "${1:-}" in
    setup)
        case "${2:-}" in
            --print-bin-dir) echo "$STUB_BIN_DIR" ;;
            --check) echo '{"all_ok": true}' ;;
        esac
        exit 0
        ;;
    *) exit 0 ;;
esac
STUB
chmod +x "$DIST/disk-scanner-latest_linux_amd64"

# Every family/arch must exist for the manifest; only linux/amd64 is runnable.
for target in windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
    os="${target%/*}"; arch="${target#*/}"
    ext=""; [ "$os" = windows ] && ext=".exe"
    printf 'fixture %s/%s\n' "$os" "$arch" > "$DIST/disk-scanner_${VERSION}_${os}_${arch}${ext}"
    [ -f "$DIST/disk-scanner-latest_${os}_${arch}${ext}" ] ||
        printf 'fixture %s/%s\n' "$os" "$arch" > "$DIST/disk-scanner-latest_${os}_${arch}${ext}"
done
for f in SKILL.md install.sh install.ps1 scan-as-admin.bat install-offline.ps1; do
    printf 'fixture %s\n' "$f" > "$DIST/$f"
done
cp "$ROOT/scripts/install-offline.sh" "$DIST/install-offline.sh"
chmod +x "$DIST/install-offline.sh"

INCLUDE_OFFLINE=0 sh "$ROOT/scripts/gen-manifest.sh" "$DIST" "$VERSION" "$BASE" >/dev/null
"$PYTHON" "$ROOT/scripts/make-zips.py" "$DIST" "$VERSION" >/dev/null
INCLUDE_OFFLINE=1 sh "$ROOT/scripts/gen-manifest.sh" "$DIST" "$VERSION" "$BASE" >/dev/null
bash "$ROOT/scripts/check-dist.sh" "$DIST" >/dev/null

"$PYTHON" - "$DIST/disk-scanner-latest_offline_linux.zip" "$EXTRACT" <<'PY'
import sys, zipfile
zipfile.ZipFile(sys.argv[1]).extractall(sys.argv[2])
PY

cat > "$STUB_BIN/uname" <<'UNAME'
#!/bin/sh
case "${1:-}" in
    -s) echo Linux ;;
    -m) echo x86_64 ;;
    *) echo Linux ;;
esac
UNAME
chmod +x "$STUB_BIN/uname"

out="$(env -i HOME="$HOME_TMP" PATH="$STUB_BIN:$PATH" STUB_BIN_DIR="$HOME_TMP/bin" \
    sh "$EXTRACT/install-offline.sh" 2>&1)"
printf '%s\n' "$out" | grep -q 'offline bootstrap complete.'
[ -x "$HOME_TMP/bin/disk-scanner" ] || { echo "offline install did not land a binary" >&2; exit 1; }
printf '%s\n' "$out" | grep -q 'installed:'

# Offline ZIP must be self-verifying: its inner checksums cover the binary.
"$PYTHON" - "$DIST/disk-scanner-latest_offline_linux.zip" <<'PY'
import hashlib, sys, zipfile
z = zipfile.ZipFile(sys.argv[1])
checks = z.read("checksums_sha256.txt").decode()
lines = {ln.split()[-1].lstrip("*"): ln.split()[0] for ln in checks.splitlines() if ln.strip()}
for name in ("disk-scanner-latest_linux_amd64", "SKILL.md", "install-offline.sh"):
    data = z.read(name)
    if lines.get(name) != hashlib.sha256(data).hexdigest():
        print(f"inner checksum mismatch for {name}", file=sys.stderr)
        sys.exit(1)
PY

echo "test-offline: OK (offline ZIP extracted, verified, installed)"