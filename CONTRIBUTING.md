# Contributing

Thanks for taking the time! This project is deliberately small — one
dependency (`golang.org/x/sys`), one binary, stdlib everything else.
Please keep it that way.

## Development setup

You need Go ≥ 1.24. Windows is the primary target; Linux/macOS builds are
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
internal/cli         parsing, orchestration, elevation gate, completion
internal/scanner     the concurrent folder scanner (the heart)
internal/pathx       normalize/display/reparse classification invariants
internal/sizex       human size parsing/formatting
internal/report      console table, CSV/JSON/access-log/summary writers
internal/win         UAC, token elevation, fixed-drive enumeration (+ stubs)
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
   are user-specified report files.

## Testing notes

- Windows junction tests shell out to `cmd /c mklink /J` (no admin needed)
  and skip when unavailable.
- `internal/cli` overrides package-level seams (`isAdminFunc`,
  `elevateFunc`, `fixedDrivesFunc`) instead of requiring a non-elevated CI.
- Never commit literal U+FEFF into Go source (the compiler rejects it) —
  build it from bytes; `files_test.go` shows the pattern.

## Adding a flag

Update all four: the parser (`cli.go` `flagDefs` + `setValue`), help text,
the completion protocol, and the README table (all 10 language files if
wording changes; keep option names untranslated).

## Pull requests

- Conventional Commits (`feat(scope): …`, `fix: …`, `docs: …`).
- One behavior change per PR where feasible; link the issue.
- If you touch `internal/scanner`, include `-race` test output in the PR.

## Releases

Tag `vX.Y.Z` on `main` → `release.yml` builds six platforms, injects
version/commit/date via `-ldflags`, and publishes a GitHub Release with
checksums. Only the repo owner cuts releases.
