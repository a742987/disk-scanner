#!/usr/bin/env bash
# Documentation-contract anchors required by FR-11/13. Content-level checks
# (every flag in every README, every envelope field in INSTALL) live in
# internal/cli/docs_test.go and run under go test.
set -euo pipefail
cd "$(dirname "$0")/.."

fail() { echo "check-docs: $*" >&2; exit 1; }

for anchor in no-net weak-net av-smartscreen wsl container no-curl-or-ps; do
    grep -Eq "^#{3,4} ${anchor}\r?$" INSTALL.md || fail "INSTALL.md missing environment matrix anchor: $anchor"
done

grep -q 'ds-install.sh' INSTALL.md || fail "INSTALL.md missing the POSIX one-line bootstrap"
grep -q 'ds-install.ps1' INSTALL.md || fail "INSTALL.md missing the Windows one-line bootstrap"
grep -q 'Trusted source' INSTALL.md || fail "INSTALL.md missing the trusted-source declaration"
grep -q 'schema --json' INSTALL.md || fail "INSTALL.md missing schema --json"
grep -q 'disks --json' INSTALL.md || fail "INSTALL.md missing disks --json"

for readme in README.md README.zh-CN.md README.zh-TW.md README.ja.md README.ko.md \
    README.de.md README.fr.md README.es.md README.ru.md README.pt-BR.md; do
    [ -f "$readme" ] || fail "missing $readme"
    grep -q 'Trusted source' "$readme" || fail "$readme missing trusted-source line"
    grep -q 'schema --json' "$readme" || fail "$readme missing schema --json"
done

[ -f docs/scenarios/scenarios.json ] || fail "missing docs/scenarios/scenarios.json"
[ -f skills/disk-scanner/SKILL.md ] || fail "missing SKILL.md"

PYTHON="${PYTHON:-python3}"
"$PYTHON" scripts/gen-docs.py --check || fail "INSTALL.md generated contract is stale"

echo "check-docs: OK (matrix anchors, bootstrap, trusted source, machine surface)"