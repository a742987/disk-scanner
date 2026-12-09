#!/usr/bin/env bash
# FR-20③ dependency gate: the module closure stays at golang.org/x/sys and
# the four forbidden packages never enter the binary.
set -euo pipefail
cd "$(dirname "$0")/.."

mods="$(go list -m all | awk 'NR > 1 {print $1}')"
if [ "$mods" != "golang.org/x/sys" ]; then
    echo "check-deps: unexpected module(s):" >&2
    printf '%s\n' "$mods" >&2
    exit 1
fi

deps="$(go list -deps ./...)"
bad=0
while IFS= read -r pkg; do
    case "$pkg" in
        net/http | crypto/tls | archive/zip | compress/*)
            echo "check-deps: forbidden package on the link closure: $pkg" >&2
            bad=1
            ;;
    esac
done <<< "$deps"
[ "$bad" = 0 ] || exit 1

echo "check-deps: OK (only golang.org/x/sys; forbidden four absent)"