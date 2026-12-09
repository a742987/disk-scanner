#!/usr/bin/env bash
# Installer behavior fixture (FR-11/12/13): manifest-driven happy path,
# fail-closed reasons, weak-network rerun idempotency, and the missing-hash-
# tool sandbox. Runs on Linux CI; Windows uses the PowerShell syntax gate.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

VERSION="v9.9.9"
BASE="https://github.com/a742987/disk-scanner/releases/download/test"
DIST="$TMP/dist"
STUB_BIN="$TMP/stub-bin"
HOME_TMP="$TMP/home"
mkdir -p "$DIST" "$STUB_BIN" "$HOME_TMP"

make_stub_binary() {
    local path="$1"
    cat > "$path" <<'STUB'
#!/bin/sh
case "${1:-}" in
    setup)
        if [ "${2:-}" = "--print-bin-dir" ]; then
            echo "$STUB_BIN_DIR"
            exit 0
        fi
        if [ "${STUB_NO_HARNESS:-0}" = "1" ]; then
            case "${2:-}" in
                --agent)
                    [ "${3:-}" = "none" ] && exit 0
                    exit 1
                    ;;
                --check)
                    case " $* " in
                        *" --agent none "*) echo '{"all_ok": true}'; exit 0 ;;
                        *) exit 1 ;;
                    esac
                    ;;
                *) exit 1 ;;
            esac
        fi
        case "${2:-}" in
            --check) echo '{"all_ok": true}' ;;
        esac
        exit 0
        ;;
    *) exit 0 ;;
esac
STUB
    chmod +x "$path"
}

# Fixture dist: all six platforms (the generator is strict), but only the
# linux_amd64 alias is a runnable stub.
for target in windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
    os="${target%/*}"; arch="${target#*/}"
    ext=""; [ "$os" = windows ] && ext=".exe"
    printf 'fixture %s/%s\n' "$os" "$arch" > "$DIST/disk-scanner_${VERSION}_${os}_${arch}${ext}"
    printf 'fixture %s/%s\n' "$os" "$arch" > "$DIST/disk-scanner-latest_${os}_${arch}${ext}"
done
make_stub_binary "$DIST/disk-scanner-latest_linux_amd64"
for f in SKILL.md install.sh install.ps1 scan-as-admin.bat install-offline.sh install-offline.ps1; do printf 'fixture %s\n' "$f" > "$DIST/$f"; done
sh "$ROOT/scripts/gen-manifest.sh" "$DIST" "$VERSION" "$BASE" >/dev/null

# curl stub: ignore the URL host (the base whitelist is tested separately)
# and serve the matching basename from the fixture dist.
cat > "$STUB_BIN/curl" <<'CURL'
#!/bin/sh
out=""; url=""
while [ $# -gt 0 ]; do
    case "$1" in
        -o) shift; out="$1" ;;
        -*) ;;
        *) url="$1" ;;
    esac
    shift
done
name="${url##*/}"
if [ -n "${CURL_FAIL_NAME:-}" ] && [ "$name" = "$CURL_FAIL_NAME" ]; then
    echo "curl: simulated network failure for $name" >&2
    exit 22
fi
[ -f "$FIXTURE_DIST/$name" ] || { echo "curl: 404 $name" >&2; exit 22; }
cp "$FIXTURE_DIST/$name" "$out"
CURL
chmod +x "$STUB_BIN/curl"

# The fixture pretends to be Linux even when the suite runs on a Windows
# dev box (Git Bash); CI runs it on ubuntu.
cat > "$STUB_BIN/uname" <<'UNAME'
#!/bin/sh
case "${1:-}" in
    -s) echo Linux ;;
    -m) echo x86_64 ;;
    *) echo Linux ;;
esac
UNAME
chmod +x "$STUB_BIN/uname"

run_install() {
    env -i \
        HOME="$HOME_TMP" \
        PATH="$STUB_BIN:$PATH" \
        DISK_SCANNER_BASE="$BASE" \
        FIXTURE_DIST="$DIST" \
        STUB_BIN_DIR="$HOME_TMP/bin" \
        $EXTRA_ENV \
        sh "$ROOT/scripts/install.sh"
}
EXTRA_ENV=""

# 1. Happy path.
out="$(run_install 2>&1)"
printf '%s\n' "$out" | grep -q 'bootstrap complete.'
[ -x "$HOME_TMP/bin/disk-scanner" ] || { echo "binary not installed" >&2; exit 1; }

# 2. Base URL outside the owner/repo prefix is rejected before any network.
if env -i HOME="$HOME_TMP" PATH="$STUB_BIN:$PATH" DISK_SCANNER_BASE="https://evil.example/x" \
    sh "$ROOT/scripts/install.sh" >"$TMP/out" 2>&1; then
    echo "evil base URL accepted" >&2; exit 1
fi
grep -q 'reason=base-url-not-allowed' "$TMP/out"

# 3. Weak network: first manifest download fails; no half-install; rerun works.
rm -rf "$HOME_TMP/bin"
EXTRA_ENV="CURL_FAIL_NAME=agent-manifest.json"
if run_install >"$TMP/out" 2>&1; then
    echo "installer survived a failed manifest download" >&2; exit 1
fi
grep -q 'reason=manifest-download-failed' "$TMP/out"
[ ! -e "$HOME_TMP/bin/disk-scanner" ] || { echo "half install left behind" >&2; exit 1; }
EXTRA_ENV=""
run_install >/dev/null

# 4. Corrupted manifest checksum is fail-closed.
BAD="$TMP/bad-dist"
cp -R "$DIST" "$BAD"
awk 'BEGIN{FS=OFS=" "} {name=$2; sub(/^\*/,"",name); if(name=="agent-manifest.json"){$1="0000000000000000000000000000000000000000000000000000000000000000"}} {print}' \
    "$BAD/checksums_sha256.txt" > "$BAD/c" && mv "$BAD/c" "$BAD/checksums_sha256.txt"
if env -i HOME="$HOME_TMP" PATH="$STUB_BIN:$PATH" DISK_SCANNER_BASE="$BASE" \
    FIXTURE_DIST="$BAD" STUB_BIN_DIR="$HOME_TMP/bin2" sh "$ROOT/scripts/install.sh" >"$TMP/out" 2>&1; then
    echo "corrupted manifest hash accepted" >&2; exit 1
fi
grep -q 'reason=manifest-hash-mismatch' "$TMP/out"
[ ! -e "$HOME_TMP/bin2/disk-scanner" ] || { echo "corrupt run installed a binary" >&2; exit 1; }

# 5. Asset renamed while the manifest stays unchanged: fail closed.
DRIFT="$TMP/drift-dist"
cp -R "$DIST" "$DRIFT"
mv "$DRIFT/disk-scanner-latest_linux_amd64" "$DRIFT/renamed-asset"
if env -i HOME="$HOME_TMP" PATH="$STUB_BIN:$PATH" DISK_SCANNER_BASE="$BASE" \
    FIXTURE_DIST="$DRIFT" STUB_BIN_DIR="$HOME_TMP/bin3" sh "$ROOT/scripts/install.sh" >"$TMP/out" 2>&1; then
    echo "renamed asset accepted" >&2; exit 1
fi
grep -q 'reason=asset-download-failed' "$TMP/out"

# 5b. Container/no-harness degradation: the installer falls back to
# --agent none and still ends with a green machine check.
EXTRA_ENV="STUB_NO_HARNESS=1"
out="$(run_install 2>&1)"
EXTRA_ENV=""
printf '%s\n' "$out" | grep -q 'no agent harness detected'
printf '%s\n' "$out" | grep -q 'bootstrap complete.'
[ -x "$HOME_TMP/bin/disk-scanner" ] || { echo "no-harness fallback did not install" >&2; exit 1; }

# Windows dev shells cannot run a PATH-stripped MSYS sh (DLL lookup uses
# PATH); CI runs the following two sandboxes on ubuntu where they matter.
case "$(uname -s)" in
    MINGW* | MSYS* | CYGWIN*)
        echo "test-installers: skipping PATH-stripped download/hash sandboxes on a Windows dev shell (ubuntu CI runs them)"
        ;;
    *)
        # 6. No download tool: fail closed before touching the network.
        NOCURL="$TMP/no-curl-bin"
        mkdir -p "$NOCURL"
        for tool in sh uname tr mktemp mkdir mv chmod rm grep sed cut awk head dirname basename cat sha256sum; do
            p="$(command -v "$tool")" && ln -s "$p" "$NOCURL/$tool"
        done
        if env -i HOME="$HOME_TMP" PATH="$NOCURL" DISK_SCANNER_BASE="$BASE" \
            STUB_BIN_DIR="$HOME_TMP/bin5" "$NOCURL/sh" "$ROOT/scripts/install.sh" >"$TMP/out" 2>&1; then
            echo "installer ran without curl" >&2; exit 1
        fi
        grep -q 'reason=download-tool-missing' "$TMP/out" || { cat "$TMP/out" >&2; exit 1; }
        [ ! -e "$HOME_TMP/bin5/disk-scanner" ] || { echo "curl-less run installed a binary" >&2; exit 1; }

        # 7. Both hash tools missing: fail closed before downloading anything.
        MINBIN="$TMP/min-bin"
        mkdir -p "$MINBIN"
        for tool in sh uname tr mktemp mkdir mv chmod rm grep sed cut awk head dirname basename cat; do
            p="$(command -v "$tool")" && ln -s "$p" "$MINBIN/$tool"
        done
        ln -s "$STUB_BIN/curl" "$MINBIN/curl"
        if env -i HOME="$HOME_TMP" PATH="$MINBIN" DISK_SCANNER_BASE="$BASE" \
            FIXTURE_DIST="$DIST" STUB_BIN_DIR="$HOME_TMP/bin4" "$MINBIN/sh" "$ROOT/scripts/install.sh" >"$TMP/out" 2>&1; then
            echo "installer ran without a checksum tool" >&2; exit 1
        fi
        grep -q 'reason=checksum-tool-missing' "$TMP/out" || { cat "$TMP/out" >&2; exit 1; }
        [ ! -e "$HOME_TMP/bin4/disk-scanner" ] || { echo "hashless run installed a binary" >&2; exit 1; }
        ;;
esac

echo "test-installers: OK"
