# Contributing

Thanks for taking the time! This project is deliberately small — one
dependency (`golang.org/x/sys`), one binary, stdlib everything else.
Please keep it that way.

## Development setup

You need Go ≥ 1.27.4. Windows is the primary target; Linux/macOS builds are
kept green by CI (the scan core is portable, `internal/win` has stubs).

```
go build ./...
go test -race ./...
gofmt -l . && go vet ./... && staticcheck ./...
```

All three gates are enforced in CI; please run them locally before opening a PR.

## Layout

```
cmd/disk-scanner     thin entry point (exit code from cli.Run)
internal/cli         parsing, orchestration, elevation gate, completion,
                     `setup`, `disks`, `schema --json`
internal/scanner     the concurrent folder scanner (the heart)
internal/pathx       normalize/display/reparse classification invariants
internal/catalog     embedded known-folder rules + suffix glob matcher
internal/skillfmt    one embedded skill -> claude/codex/cursor/agents-md/plain
internal/sizex       human size parsing/formatting
internal/report      console table, CSV/JSON/access-log/summary writers,
                     v2 envelope + tag-driven schema tables
internal/win         UAC, token elevation, drives, volume/disk-space,
                     long-path policy (+ stubs)
compat/              v1.1/v1.2 reference parsers + goldens (FR-19)
docs/scenarios/      Q0..Q12 golden question set (FR-09)
scripts/             manifest/checksum single source and governance gates
```

## Invariants you must not break

These are covered by tests; treat a failing one as a bug report:

1. **Bottom-up completion chain** (`internal/scanner`): a folder emits only
   when `scanned && pending == 0`; totals propagate once. The traversal
   queue must stay UNBOUNDED (a bounded channel deadlocked on real fan-out —
   see commit history for `feat(scanner)`).
2. **Reparse points are never followed** (`internal/pathx.Kind`). Junctions
   and symlinks must be skipped at classification time, not at open time.
3. **The `\\?\` prefix stays internal.** Every emitted path (table, CSV,
   JSON, access log, error text) goes through `pathx.Display`.
4. **Output schemas are frozen** (PRD §4 FR-6..8, FR-14): CSV column set and
   UTF-8-BOM, JSON key order, summary columns. A schema change needs a
   major-version argument in the PR description.
5. **The tool is read-only** with respect to scanned trees. The only writes
   are user-specified report files and the skill install under a user
   directory.
6. **Envelope/row evolution is append-only** (PRD §6.1 order); legacy
   CSV/JSON files stay five-field frozen. `schema --json` must register any
   new field, and docs tests must stay green.
7. **Catalog rules are data, not code**: bounded suffix globs, no regular
   expressions, `hint_key` never renamed/deleted, advice stays conservative.
8. **Installers consume `agent-manifest.json`** (never hard-code asset
   names), verify before moving, and fail closed with a `reason=` line.

## Testing notes

- Windows junction tests shell out to `cmd /c mklink /J` (no admin needed)
  and skip when unavailable.
- `internal/cli` overrides package-level seams (`isAdminFunc`,
  `elevateFunc`, `fixedDrivesFunc`) instead of requiring a non-elevated CI.
- Never commit literal U+FEFF into Go source (the compiler rejects it) —
  build it from bytes; `files_test.go` shows the pattern.

## Adding a flag

Update all of: the parser (`cli.go` `flagDefs` + `setValue`), help text, the
completion protocol, every README table (×10, option names untranslated),
INSTALL.md, SKILL.md, and the schema tests — `TestDocsContract` fails if any
README misses the flag. Subcommand-local flags go in their own table (see
`setupFlagDefs`), never into `flagDefs`.

## Governance gates

```
bash scripts/check-deps.sh
bash scripts/check-size.sh
bash scripts/test-dist-tools.sh
bash scripts/test-installers.sh
bash compat/run.sh
bash scripts/check-docs.sh
```

CI runs all of them; release runs the compatibility and installer gates
immediately before publishing.

## Pull requests

- Conventional Commits (`feat(scope): …`, `fix: …`, `docs: …`).
- One behavior change per PR where feasible; link the issue.
- If you touch `internal/scanner`, include `-race` test output in the PR.

## Releases

Tag `vX.Y.Z` on `main` → `release.yml` pins the Go patch version, builds six
platforms, generates `agent-manifest.json` + `checksums_sha256.txt` from the
single-source script, verifies bidirectional integrity, runs the FR-19
compatibility gate and installer fixture, and publishes a GitHub Release.
Only the repo owner cuts releases.
