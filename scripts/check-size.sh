#!/usr/bin/env bash
# FR-20② / FR-21 size gate: build every release target with release flags and
# enforce the hard cap, plus the v1.3 windows_amd64 landing budget.
set -euo pipefail
cd "$(dirname "$0")/.."

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
CAP=4194304       # 4.0 MiB hard cap, all platforms
V13_WINDOWS=3874304 # v1.3.0 planned landing budget (3.70 MiB)

LDFLAGS="-s -w \
  -X github.com/a742987/disk-scanner/internal/cli.version=v0.0.0-ci \
  -X github.com/a742987/disk-scanner/internal/cli.commit=ci \
  -X github.com/a742987/disk-scanner/internal/cli.date=ci"

printf '%-18s %12s %10s\n' target bytes MiB
for target in windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
    os="${target%/*}"; arch="${target#*/}"
    ext=""; [ "$os" = windows ] && ext=".exe"
    out="$TMP/disk-scanner_${os}_${arch}${ext}"
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "$LDFLAGS" -o "$out" ./cmd/disk-scanner
    size="$(wc -c < "$out" | tr -d ' ')"
    mib="$(awk -v b="$size" 'BEGIN {printf "%.2f", b/1048576}')"
    printf '%-18s %12s %10s\n' "$target" "$size" "$mib"
    if [ "$size" -gt "$CAP" ]; then
        echo "check-size: $target = $size B, over the $CAP B hard cap" >&2
        exit 1
    fi
    if [ "$target" = "windows/amd64" ] && [ "$size" -gt "$V13_WINDOWS" ]; then
        echo "check-size: windows/amd64 = $size B, over the v1.3.0 landing budget $V13_WINDOWS B" >&2
        exit 1
    fi
done
echo "check-size: OK (hard cap $CAP B, v1.3 windows budget $V13_WINDOWS B)"