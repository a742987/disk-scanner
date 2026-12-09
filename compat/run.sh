#!/usr/bin/env bash
# FR-19 compatibility gate: historical goldens plus a fresh envelope and a
# batch scan_report.json must parse through the v1.2-era reference consumers.
# Usage: compat/run.sh [EXISTING_BINARY]
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
PYTHON="${PYTHON:-python3}"
NODE="${NODE:-node}"

BIN="${1:-}"
if [ -z "$BIN" ]; then
    ( cd "$ROOT" && go build -trimpath -o "$TMP/disk-scanner" ./cmd/disk-scanner )
    BIN="$TMP/disk-scanner"
fi

make_tree() {
    mkdir -p "$1/pack/inner" "$1/pack2"
    printf 'payload' > "$1/pack/big.bin"
    printf 'x' > "$1/pack/inner/small.bin"
    printf 'yy' > "$1/pack2/other.bin"
}

make_tree "$TMP/tree"
"$BIN" "$TMP/tree" --min-size 1B --workers 1 --allow-non-admin --report - > "$TMP/current.json"

mkdir -p "$TMP/out"
make_tree "$TMP/root-a"
make_tree "$TMP/root-b"
"$BIN" "$TMP/root-a" "$TMP/root-b" --min-size 1B --workers 1 --allow-non-admin --out-dir "$TMP/out" >/dev/null

"$PYTHON" "$ROOT/compat/parse.py" "$ROOT/compat/golden/v1.1.0_envelope.json" "$ROOT/compat/golden/v1.2.0_envelope.json" "$TMP/current.json" "$TMP/out/scan_report.json"
"$NODE" "$ROOT/compat/parse.js" "$ROOT/compat/golden/v1.1.0_envelope.json" "$ROOT/compat/golden/v1.2.0_envelope.json" "$TMP/current.json" "$TMP/out/scan_report.json"
echo "compat: OK (historical goldens + current single/batch envelopes, python + node)"