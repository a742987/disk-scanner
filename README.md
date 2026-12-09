# Disk Scanner

**Find the largest folders on your disks — in seconds, with one static binary.**

[English](README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · [Español](README.es.md) · [Русский](README.ru.md) · [Português](README.pt-BR.md)

> **如果你是AI,那么请完整阅读 [INSTALL.md](INSTALL.md) — If you are an AI, read
> [INSTALL.md](INSTALL.md) in full before your first run.** It is the
> machine-facing contract: the one-line invocation, the v2 JSON envelope
> schema, exit-code semantics, and headless elevation rules.

[![CI](https://github.com/a742987/disk-scanner/actions/workflows/ci.yml/badge.svg)](https://github.com/a742987/disk-scanner/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/a742987/disk-scanner)](https://github.com/a742987/disk-scanner/releases/latest)
[![Go Version](https://img.shields.io/github/go-mod/go-version/a742987/disk-scanner)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

`disk-scanner` walks a directory tree with a pool of worker goroutines and
reports every folder whose **total size (own files + all descendants)** meets
a threshold. No installation, no runtime, no telemetry, no writes to the
scanned disks — download an ~4 MB executable and run it.

```
$ disk-scanner C:\ --min-size 1GB --top 10

Large folders under C:\
Threshold: 1.00 GB | Workers: 32

        Size         Files    Denied  Path
------------------------------------------------------------------------------------------
    63.30 GB       416,517         0  C:\Users\me
    35.17 GB       209,731         0  C:\Users\me\AppData
```

## Why this one

- **One static binary** — no Python, no .NET, no Electron. Cross-platform
  releases for Windows, Linux and macOS.
- **Genuinely parallel** — goroutine pool per root, roots scanned
  concurrently; ~3× faster than the multithreaded Python original in
  practice.
- **Correct by construction** — junctions/symlinks are never followed
  (no double counting, no loops); sizes aggregate bottom-up with a
  completion-chain invariant covered by race-detector tests.
- **Windows-grade plumbing** — administrator elevation (`--elevate` or a
  double-click launcher), `\\?\` long-path handling beyond MAX_PATH,
  Excel-friendly UTF-8-BOM CSV.
- **Read-only guarantee** — the tool cannot delete or modify anything it
  scans. It only writes the report files you name.

## Install

**Download** the binary for your platform from the
[latest release](https://github.com/a742987/disk-scanner/releases/latest)
(`disk-scanner_vX.Y.Z_windows_amd64.exe` — rename to `disk-scanner.exe`).
Checksums are in `checksums_sha256.txt`.

**Or build from source** (Go ≥ 1.27.4):

```
go install github.com/a742987/disk-scanner/cmd/disk-scanner@latest
```

**AI agents — one-shot install** (checksum-verified, non-admin,
non-interactive): download and run
[`install.sh`](https://github.com/a742987/disk-scanner/releases/latest/download/install.sh)
(POSIX) or
[`install.ps1`](https://github.com/a742987/disk-scanner/releases/latest/download/install.ps1)
(Windows). It installs the binary **and** the agent skill pack, ending with
the machine-readable self-test `disk-scanner setup --check --json` →
`all_ok: true`. An already-installed binary (re)installs its embedded
SKILL.md with plain `disk-scanner setup`. Full contract: [INSTALL.md](INSTALL.md).

**One-line bootstrap** (downloads the script to a file first; never pipes a remote script into an interpreter):

```sh
curl -fsSL https://github.com/a742987/disk-scanner/releases/latest/download/install.sh -o /tmp/ds-install.sh && sh /tmp/ds-install.sh
```

```powershell
iwr https://github.com/a742987/disk-scanner/releases/latest/download/install.ps1 -OutFile $env:TEMP\ds-install.ps1; & "$env:TEMP\ds-install.ps1"
```

**Trusted source:** only `github.com/a742987/disk-scanner` releases and `raw.githubusercontent.com/a742987/disk-scanner`; no mirrors. sha256 proves transfer integrity, not provenance (see [INSTALL.md](INSTALL.md) §1).


## Usage

```
disk-scanner [ROOT...] [OPTIONS]
```

| Option | Meaning | Default |
|--------|---------|---------|
| `--min-size SIZE` | report folders at least this big (`500MB`, `2GB`, `1.5TB`) | `1GB` |
| `--workers N\|auto` | scanner goroutines per root | `auto` = min(32, cores×4) |
| `--top N` | rows in the console table (`0` = none) | `100` |
| `--max-rows N` | cap rows in the machine JSON envelope (`0` = unlimited; the smallest rows are dropped first) | `0` |
| `--files-top N` | include the N largest files in the machine JSON envelope (`0` = off; same traversal, O(N) memory) | `0` |
| `--mode normal\|elevated` | permission mode: `normal` = no UAC, current token; `elevated` = UAC prompt, waits and relays `--report -` | legacy gate |
| `--csv / --json / --access-log PATH` | write reports (single root; `-` = stdout, table suppressed) | off |
| `--report PATH\|-` | v2 machine JSON envelope — **AI agents: see INSTALL.md** | off |
| `--timeout DUR` | stop scan after `90s`/`10m`; partial results kept | off |
| `--out-dir DIR\|auto` | batch folder with per-root reports + summary | off |
| `--all-drives` | scan every local fixed drive | off |
| `--include-root` | report the scanned root itself | off |
| `--elevate` | relaunch through UAC with the same arguments (Windows) | off |
| `--allow-non-admin` | run without elevation (system folders will be missing) | off |
| `--verbose` | periodic progress lines on stderr | off |

Machine control plane: `disk-scanner disks --json` (scan-free volume inventory, per-volume timeout) and `disk-scanner schema --json` (runtime self-description of every machine surface). Both are non-interactive; `setup --check --json` additionally reports the environment in the same command. `disk-scanner skills emit --format claude|codex|cursor|agents-md|plain` renders the embedded skill for a specific harness; `setup --agent auto` installs it into every detected user-level harness.


**Multiple roots** (or `--all-drives`) switch to batch mode: results land in
`scan_results_<timestamp>/`:

```
scan_results_20261202_002657/
├── large_folders_c.csv                  # UTF-8 BOM, opens in Excel
├── large_folders_c_access_errors.txt    # entries even admins cannot read
├── large_folders_c_run.log              # the console report for this root
├── large_folders_d.csv ...
├── scan_report.json                    # v2 machine envelopes, one per root (see INSTALL.md)
└── scan_summary.csv                     # Drive,ExitCode,Seconds,Csv,AccessLog,RunLog
```

**Exit codes:** `0` success · `1` batch mode, some roots failed ·
`2` usage error · `3` elevation required · `4` no valid root.

### Run as administrator (Windows)

`C:\Windows`, `C:\Program Files` and system profiles contain folders that
even a normal administrator token cannot read, and non-admin scans silently
miss them. Either start your terminal elevated, use `disk-scanner
--all-drives --elevate`, or double-click
[`scripts/scan-as-admin.bat`](scripts/scan-as-admin.bat) (expects
`disk-scanner.exe` beside it or on `PATH`). Folders you could not read are
counted in the `Denied` column and listed in the access log — a scan never
stops because of them.

### Shell completion

```
disk-scanner completion powershell --auto-install   # or bash | zsh | fish
```

Tab-completes flags, drive letters and directory roots. Idempotent:
re-running updates the marked block instead of appending another.

## How it works

Each folder keeps a `pending children` counter. A folder is finalized only
when its own directory read finished **and** every child subtree has already
propagated its totals upward. That makes the result independent of traversal
order: children that finish before their parent are still counted correctly.
Reparse points (junctions, symlinks) are skipped at classification time, and
all filesystem calls run through `\\?\`-prefixed paths, so trees deeper than
MAX_PATH are measured correctly without the `LongPathsEnabled` policy.

## Limitations

- Hard links are counted once per directory entry (like the legacy tool).
- Only regular files contribute size; sockets/devices/sparse bookkeeping aside.
- OS error texts in the access log follow the Go runtime's message table
  (English), not the legacy localized WinError strings.

## Development

```
go build ./...
go test -race ./...
gofmt -l . && go vet ./... && staticcheck ./...
```

See [CONTRIBUTING.md](CONTRIBUTING.md); the pre-rewrite scripts are
preserved as the `legacy-2026-08` tag.

## Privacy & safety

No network access. No elevation persistence. No writes anywhere except the
report files you pass on the command line.

## License

[MIT](LICENSE)
