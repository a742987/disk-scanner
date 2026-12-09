#!/bin/sh
# Generate agent-manifest.json and checksums_sha256.txt from a release dist/
# directory. Single source for release.yml (FR-14): asset names, URLs, hashes
# and per-platform size_bytes all come from here. Every file in dist/ must be
# an expected release artifact; an unknown extra file is a hard error, which
# is the bidirectional integrity guard that commit 6682402 needed.
#
# Usage: gen-manifest.sh DIST VERSION BASE
#   VERSION  release tag, e.g. v1.3.0 (the versioned asset names embed it)
#   BASE     download base URL, e.g. https://github.com/OWNER/REPO/releases/latest/download
set -eu

DIST="${1:?usage: gen-manifest.sh DIST VERSION BASE}"
VERSION="${2:?usage: gen-manifest.sh DIST VERSION BASE}"
BASE="${3:?usage: gen-manifest.sh DIST VERSION BASE}"
cd "$DIST"

TARGETS="windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64"
FIXED="SKILL.md install.sh install.ps1 scan-as-admin.bat install-offline.sh install-offline.ps1"
INCLUDE_OFFLINE="${INCLUDE_OFFLINE:-0}"
OFFLINE_ZIPS="disk-scanner-latest_offline_windows.zip disk-scanner-latest_offline_linux.zip disk-scanner-latest_offline_darwin.zip"
CORPUS_ZIP="disk-scanner-latest_compat_corpus.zip"

expected=""
for target in $TARGETS; do
    os="${target%/*}"; arch="${target#*/}"
    ext=""; [ "$os" = windows ] && ext=".exe"
    expected="$expected disk-scanner_${VERSION}_${os}_${arch}${ext}"
    expected="$expected disk-scanner-latest_${os}_${arch}${ext}"
done
for f in $FIXED; do expected="$expected $f"; done
if [ "$INCLUDE_OFFLINE" = 1 ]; then
    for f in $OFFLINE_ZIPS $CORPUS_ZIP; do expected="$expected $f"; done
fi
expected="$(printf '%s\n' $expected | LC_ALL=C sort)"

actual="$(find . -maxdepth 1 -type f ! -name agent-manifest.json ! -name checksums_sha256.txt |
    sed 's|^\./||' | LC_ALL=C sort)"
if [ "$actual" != "$expected" ]; then
    echo "gen-manifest: dist/ file set differs from the expected release artifact set" >&2
    echo "--- expected ---" >&2; printf '%s\n' "$expected" >&2
    echo "--- actual ---" >&2; printf '%s\n' "$actual" >&2
    exit 1
fi

sha() { sha256sum --text "$1" | cut -d' ' -f1; }
size() { wc -c < "$1" | tr -d ' '; }

GO_VERSION="${GO_VERSION:-$(go env GOVERSION 2>/dev/null || echo unknown)}"
RUNNER_IMAGE="${RUNNER_IMAGE:-local}"

{
    printf '{\n'
    printf '  "schema_version": 1,\n'
    printf '  "tool": "disk-scanner",\n'
    printf '  "version": "%s",\n' "$VERSION"
    printf '  "assets": {\n'
    first=1
    for target in $TARGETS; do
        os="${target%/*}"; arch="${target#*/}"
        ext=""; [ "$os" = windows ] && ext=".exe"
        name="disk-scanner-latest_${os}_${arch}${ext}"
        [ "$first" = 1 ] && first=0 || printf ',\n'
        printf '    "%s_%s": {"file": "%s", "url": "%s/%s", "sha256": "%s", "size_bytes": %s}' \
            "$os" "$arch" "$name" "$BASE" "$name" "$(sha "$name")" "$(size "$name")"
    done
    printf '\n  },\n'
    printf '  "skill": {"file": "SKILL.md", "url": "%s/SKILL.md", "sha256": "%s", "size_bytes": %s},\n' \
        "$BASE" "$(sha SKILL.md)" "$(size SKILL.md)"
    printf '  "installers": {"ps1": "%s/install.ps1", "sh": "%s/install.sh"},\n' "$BASE" "$BASE"
    printf '  "files": {\n'
    first=1
    for f in $expected; do
        [ "$first" = 1 ] && first=0 || printf ',\n'
        printf '    "%s": {"sha256": "%s", "size_bytes": %s}' "$f" "$(sha "$f")" "$(size "$f")"
    done
    printf '\n  },\n'
    printf '  "build": {"go_version": "%s", "runner": "%s"}' "$GO_VERSION" "$RUNNER_IMAGE"
    if [ "$INCLUDE_OFFLINE" = 1 ]; then
        printf ',\n  "offline": {\n'
        first=1
        for fam in windows linux darwin; do
            name="disk-scanner-latest_offline_${fam}.zip"
            [ "$first" = 1 ] && first=0 || printf ',\n'
            printf '    "%s": {"file": "%s", "url": "%s/%s", "sha256": "%s", "size_bytes": %s}' \
                "$fam" "$name" "$BASE" "$name" "$(sha "$name")" "$(size "$name")"
        done
        printf '\n  },\n'
        printf '  "corpus": {"file": "%s", "url": "%s/%s", "sha256": "%s", "size_bytes": %s}\n' \
            "$CORPUS_ZIP" "$BASE" "$CORPUS_ZIP" "$(sha "$CORPUS_ZIP")" "$(size "$CORPUS_ZIP")"
    else
        printf '\n'
    fi
    printf '}\n'
} > agent-manifest.json

# Everything except the checksum file itself, deterministically ordered.
find . -maxdepth 1 -type f ! -name checksums_sha256.txt | sed 's|^\./||' |
    LC_ALL=C sort | xargs sha256sum --text > checksums_sha256.txt

echo "gen-manifest: wrote agent-manifest.json and checksums_sha256.txt for $VERSION"
echo "gen-manifest: asset set ($(printf '%s\n' "$expected" | wc -l | tr -d ' ')) verified"