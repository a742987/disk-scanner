#!/bin/bash
# Bidirectional integrity assertion for a release dist/ directory (FR-14).
# Every distributable file (everything except the two generated roots) must
# appear in BOTH checksums_sha256.txt and agent-manifest.json's files map,
# with matching hashes and sizes; and every listed name must exist.
set -euo pipefail

DIST="${1:?usage: check-dist.sh DIST}"
cd "$DIST"

[ -f agent-manifest.json ] || { echo "check-dist: missing agent-manifest.json" >&2; exit 1; }
[ -f checksums_sha256.txt ] || { echo "check-dist: missing checksums_sha256.txt" >&2; exit 1; }

actual="$(find . -maxdepth 1 -type f ! -name agent-manifest.json ! -name checksums_sha256.txt |
    sed 's|^\./||' | LC_ALL=C sort)"
# The two generated roots are exempt from the bidirectional rule (the
# manifest cannot contain its own hash); everything else must be in both.
checksums="$(awk '{name=$2; sub(/^\*/,"",name); if (name != "agent-manifest.json" && name != "checksums_sha256.txt") print name}' checksums_sha256.txt | LC_ALL=C sort)"
manifest_files="$(sed -n '/^  "files": {$/,/^  },$/p' agent-manifest.json |
    sed -n 's/^    "\([^"]*\)".*/\1/p' | LC_ALL=C sort)"

fail() { echo "check-dist: $*" >&2; exit 1; }

[ "$actual" = "$checksums" ] || {
    echo "--- files on disk ---" >&2; printf '%s\n' "$actual" >&2
    echo "--- checksums_sha256.txt ---" >&2; printf '%s\n' "$checksums" >&2
    fail "dist file set and checksums disagree"
}
[ "$actual" = "$manifest_files" ] || {
    echo "--- files on disk ---" >&2; printf '%s\n' "$actual" >&2
    echo "--- manifest files ---" >&2; printf '%s\n' "$manifest_files" >&2
    fail "dist file set and manifest files disagree"
}

while IFS= read -r f; do
    [ -n "$f" ] || continue
    [ -f "$f" ] || fail "listed but missing on disk: $f"
    want_sum="$(awk -v f="$f" '{name=$2; sub(/^\*/,"",name); if (name == f) {print $1; exit}}' checksums_sha256.txt)"
    got_sum="$(sha256sum "$f" | cut -d' ' -f1)"
    [ "$want_sum" = "$got_sum" ] || fail "checksum mismatch for $f"

    mline="$(grep -F "\"$f\": {" agent-manifest.json | head -n1)"
    [ -n "$mline" ] || fail "missing from manifest files: $f"
    msum="$(printf '%s' "$mline" | sed -n 's/.*"sha256": "\([^"]*\)".*/\1/p')"
    msize="$(printf '%s' "$mline" | sed -n 's/.*"size_bytes": \([0-9]*\).*/\1/p')"
    size="$(wc -c < "$f" | tr -d ' ')"
    [ "$msum" = "$got_sum" ] || fail "manifest checksum mismatch for $f"
    [ "$msize" = "$size" ] || fail "manifest size mismatch for $f (want $size got $msize)"
done <<< "$actual"

echo "check-dist: OK ($(printf '%s\n' "$actual" | wc -l | tr -d ' ') files, checksums and manifest agree)"