# AGENTS.md — working notes for AI agents (and humans) in this repo

Go rewrite of a Windows disk-space analyzer; see README.md for user-facing
docs, docs/PRD.md for the approved design, CHANGELOG.md for deltas vs the
legacy scripts (tag `legacy-2026-08`).

## Commands

```
go build ./...                     # compile
go test -race ./...                # the required bar for scanner/cli changes
gofmt -l . && go vet ./... && staticcheck ./...   # all must print nothing
go build -o disk-scanner.exe ./cmd/disk-scanner  # binary for smoke tests
```

Windows dev notes: `GOPROXY=https://goproxy.cn,direct` is configured
globally on this machine; `-race` needs gcc on PATH (present here and on
GitHub windows runners).

## Architecture map

- `internal/scanner` — queue (`stack []job` + `sync.Cond`, single mutex) and
  the bottom-up completion chain (`completeChain`). Reads directories
  OUTSIDE the mutex, merges INSIDE. Never replace the unbounded stack with a
  bounded channel: real trees deadlock that way (documented in commit
  c-history of `feat(cli)`).
- `internal/pathx` — `Normalize` adds `\\?\` / `\\?\UNC\`; `Display` removes
  it; `Kind` classifies entries (never follow reparse points). Windows
  detection reads `FILE_ATTRIBUTE_REPARSE_POINT` via `fs.DirEntry.Info()`
  (cached, free) — do not "optimize" by switching to `Type()` alone.
- `internal/sizex` — 1024-based units; `Human` caps at TB with two decimals
  (legacy `human_size` byte-compat matters).
- `internal/report` — frozen schemas: CSV header
  `bytes,human_size,files,inaccessible_entries,path` (UTF-8 BOM, CRLF,
  sorted bytes desc, path asc tie-break); JSON array of objects with those
  keys, indent 2, no HTML escaping, no trailing newline; access log
  `path\terror`; summary
  `Drive,ExitCode,Seconds,Csv,AccessLog,RunLog` (BOM too).
- `internal/cli` — exit codes `0 1 2 3 4`; seams `isAdminFunc/elevateFunc/
  fixedDrivesFunc` exist so tests never trigger real UAC. Flag table lives
  in `flagDefs` — adding a flag means updating parser + help + completion
  + README (×10 languages) together.
- `internal/win` — Windows-only UAC/admin/drives with `!windows` stubs.
  `CommandLine` implements MSVCRT argv quoting (unit-tested; any change
  risks the elevation-passthrough invariant).
- Batch mode artifact naming: `large_folders_<label>[.csv|_access_errors.txt|_run.log]`,
  label = drive letter for drive roots, sanitized slug otherwise, unique.

## Invariants (failures here are regressions, not test bugs)

1. Emitted paths never contain `\\?\`.
2. Junctions/symlinks skipped → no loops, no double counting
   (`mklink /J` end-to-end tests on windows).
3. A folder emits exactly once, when scanned && pending==0.
4. Hard links counted per entry (legacy parity; documented limitation).
5. Tool is read-only w.r.t. scanned trees.

## Source gotchas that bit once

- Never inline a literal U+FEFF in .go source (compiler: "illegal byte order
  mark"); use `string([]byte{0xEF,0xBB,0xBF})`. Shell sed on Windows mangles
  such patterns — use the file-edit tools.
- `n := &s.nodes[i]` is dangling after any `append` to `s.nodes`: register
  new nodes first, then take the pointer (see comment in `process`).
- `os.ReadDir` vs `f.ReadDir(-1)`: the file form keeps partial results on
  mid-iteration errors — required for the denied-accounting parity.
- Windows `t.TempDir()` returns 8.3 short paths; tests compare via
  `pathx.Display(pathx.Normalize(...))`, never raw string concat.
- Git Bash: `python x.py` needs `cygpath -w` paths for tool args that Go/Win
  also see; bash `$(...)` temp dirs live under `%LOCALAPPDATA%\Temp`.

## Release flow

Owner merges to `main` → CI green → `git tag vX.Y.Z && git push --tags` →
`release.yml` publishes six platforms + checksums + the .bat launcher.
The public remote is `github.com/a742987/disk-scanner`; commits are authored
with the GitHub noreply email to keep personal addresses out of the public
history.
