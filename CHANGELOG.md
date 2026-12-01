# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); the project uses
[semantic versioning](https://semver.org/spec/v2.0.0.html).

## [1.0.0] - 2026-12-02

Full rewrite of the legacy toolchain (Python scanner + PowerShell orchestrator,
preserved under the `legacy-2026-08` tag) into a single static Go binary.
Functionality is field-compatible with the legacy outputs; the differences
that remain are deliberate and listed under *Changed*.

### Added

- Single binary `disk-scanner` with concurrent multi-root scans; no runtime
  dependencies. Releases for windows/linux/darwin × amd64/arm64.
- `--all-drives` discovers fixed drives at runtime
  (`GetLogicalDrives` + `GetDriveTypeW`) instead of the old hard-coded C/D/H
  list.
- `--elevate` relaunches through UAC with the full original argv
  (`ShellExecuteW "runas"`), replacing the PowerShell `-EncodedCommand`
  parameter dance.
- Exit-code taxonomy: `0` ok / `1` batch partial failure / `2` usage /
  `3` elevation required / `4` no valid root.
- Shell completion for PowerShell, bash, zsh and fish with idempotent
  `--auto-install` and a hidden `__complete` protocol (PRD FR-17).
- `--version` build stamping via ldflags; sectioned `--help` with examples
  and the exit-code table.
- Test suite: aggregation invariants, reparse/junction skipping, `>MAX_PATH`
  scanning, access-error accounting, report schemas byte-for-byte, CLI
  behavior, completion protocol — all under `-race` on windows and ubuntu CI.

### Changed

- Batch layout: per-root `*_exitcode.txt` removed (it only existed for the
  old PS job handoff; `ExitCode` remains in `scan_summary.csv`), and
  `*_run.log` is now plain UTF-8 instead of PowerShell Tee-Object UTF-16LE.
- Rows with equal total bytes are ordered by path (the legacy order depended
  on thread completion timing and was not reproducible across worker counts).
- OS error texts in access logs render from the Go runtime message table
  (English) rather than the localized WinError strings of the Python tool.
- Legacy `--root` flag replaced by positional `ROOT...` arguments;
  `python find_large_folders.py --root C:\` becomes `disk-scanner C:\`.

### Fixed (inherited bugs the rewrite closes)

- Directory-removal-mid-scan no longer loses already-counted entries
  (partial `ReadDir` results are merged, like the legacy intent).
- A bounded-queue deadlock under real directory fan-out was found and
  eliminated by the unbounded stack design during 1.0.0 development.

## [legacy] - pre-2026-12

See tag `legacy-2026-08`: `find_large_folders.py` (multithreaded Python
scanner), `scan_all_drives.ps1` (elevating multi-drive launcher) and the
double-click `.bat` wrappers.
