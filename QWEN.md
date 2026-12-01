# QWEN.md — Project Context

## Project Overview

A Windows-only disk-space analysis utility that finds the largest folders on one or
more drives. It consists of a multi-threaded Python scanner plus PowerShell/Batch
launchers that orchestrate concurrent, elevated scans and write timestamped result
sets. There are no external dependencies (Python stdlib only), no tests, and no git
repository.

**Components:**

- `find_large_folders.py` — core scanner. Multi-threaded walk of a directory tree
  that computes each folder's *total* size (own files + all descendant folders) via
  a bottom-up aggregation pass. Skips reparse points / junctions / symlinks to avoid
  double counting and infinite recursion. Tracks per-folder inaccessible-entry counts
  and collects access errors. Standard library only (`argparse`, `ctypes`, `csv`,
  `json`, `queue`, `threading`, `os`).
- `scan_all_drives.ps1` — orchestrator. Self-elevates via `Start-Process -Verb RunAs`,
  creates a `scan_results_<yyyyMMdd_HHmmss>` directory, then launches one scanner job
  per drive concurrently (`Start-Job`), waits for each, and writes a `scan_summary.csv`.
- `scan_all_drives.bat` — double-click launcher that elevates and runs the `.ps1`.

**Environment:** Windows, Python 3.14 (see `__pycache__/find_large_folders.cpython-314.pyc`),
run as user `<user>`. System locale is Chinese — WinError messages in artifacts
appear as `拒绝访问` (access denied). Scripts were previously located at
`C:\Users\<user>\Desktop\temp\` and were moved to `<drive>:\Disk-Scanner`; stale
artifacts (pycache, error log) came along with the move.

## Key Files

| File | Purpose |
|---|---|
| `find_large_folders.py` | Multi-threaded scanner (CLI). Exits `2` for bad arguments / not-admin, `0` on success. |
| `scan_all_drives.ps1` | Concurrent multi-drive scan launcher. Params: `-Drives @("C:\","D:\","H:\")`, `-MinSize "1GB"`, `-Workers 32`, `-Top 100`, `-VerboseScan`. |
| `scan_all_drives.bat` | Elevates and launches `scan_all_drives.ps1` with `-NoExit`. |
| `scan_startup_error.log` | Launcher-level error log written by the `.ps1` catch block. Last entry is **stale** (2026-07-08, from the old Desktop\temp location) and misleadingly records a `--verbose` progress line (`scanned=5,000 dirs...`) as an "Error" — a PowerShell native-stderr + `$ErrorActionPreference` gotcha, not a real failure. Recent runs (2026-08-12, 2026-08-19) all completed with exit code 0. |
| `scan_results_<timestamp>/` | One result directory per full run (see layout below). |

**Result directory layout** (`scan_results_<timestamp>/`):
- `large_folders_<letter>.csv` — header `bytes,human_size,files,inaccessible_entries,path`; UTF-8 **with BOM** (Excel-friendly). Note: paths are absolute, root-preferred; the drive root itself is only included with `--include-root`.
- `large_folders_<letter>_access_errors.txt` — tab-separated `path\terror` lines for entries still unreadable as admin (e.g. `C:\System Volume Information`, Defender/WindowsApps internals).
- `large_folders_<letter>_run.log` — full console output (header, results table, summary).
- `large_folders_<letter>_exitcode.txt` — scalar exit code (`0` = success).
- `scan_summary.csv` — `Drive,ExitCode,Seconds,Csv,AccessLog,RunLog` per drive.

## Building and Running

No build/install step; no `requirements.txt`. The scanner is Python 3.10+ stdlib code that runs as-is.

```powershell
# Full multi-drive scan (recommended entry point; self-elevates)
.\scan_all_drives.ps1

# Custom drives / threshold
.\scan_all_drives.ps1 -Drives @("C:\","D:\") -MinSize "2GB" -Workers 32 -Top 50 -VerboseScan

# Double-click alternative
scan_all_drives.bat

# Scanner directly — must run from an elevated (Administrator) terminal
python find_large_folders.py --root C:\ --min-size 5GB --top 50
python find_large_folders.py --root C:\Users --workers 32 --json large_dirs.json
```

Scanner CLI options: `--root` (default `C:\`), `--min-size` (sizes like `500MB`, `2GB`, `1.5TB`; 1024-based; default `1GB`), `--workers` (default `min(32, cpu_count*4)`), `--top` (default `100`), `--csv`, `--json`, `--access-log`, `--allow-non-admin`, `--include-root`, `--verbose`.

Admin enforcement: running the scanner without elevation exits with code `2` unless
`--allow-non-admin` is passed. Non-admin scans still hit access errors on system dirs.

## Development Conventions

- **Style:** heavily type-annotated Python; `from __future__ import annotations`; frozen
  `@dataclass`es for results (`FolderResult`, `AccessError`); `argparse` for CLI; module
  docstring documents usage examples. PowerShell follows standard conventions,
  `$script:` scoping, `param()` block with defaults matching scanner defaults.
- **Concurrency model:** worker threads pull directories from a `queue.Queue`; directory
  sizes aggregate bottom-up through the `pending_children` counter chain in
  `_complete_locked` (already-completed children back-propagate totals to parents).
  Do not break this invariant when modifying — `pending_children` must reach 0 before a
  folder's totals are final.
- **Reparse points:** never followed (`is_reparse_point` checks `st_mode` symlink bits and
  `FILE_ATTRIBUTE_REPARSE_POINT`). Keep this; following junctions double-counts and can
  loop.
- **Output encodings:** CSV is UTF-8 with BOM; JSON/access log are UTF-8; run logs are
  **UTF-16LE** (PS 5.1 `Tee-Object` default, verified: BOM `ff fe`); the `.ps1` catch
  block appends UTF-8 via `Add-Content`.
  `[Console]::OutputEncoding = UTF8` is set in both the outer script and jobs, and each
  job also sets `PYTHONIOENCODING=utf-8`, so Python's piped stdout/stderr arrive as
  UTF-8 and Chinese WinError messages stay readable in run logs (the access log,
  written directly by Python as UTF-8, was always clean).
- **Long paths:** `normalize_path` applies the Win32 extended-length prefix
  (`\\?\` / `\\?\UNC\`) to all internal paths, so scanning works past MAX_PATH even
  when the system-wide LongPathsEnabled policy is off; user-facing output goes through
  `display_path` / `friendly_error`, which strip the prefix again.
- **Elevation parameter passthrough:** when `scan_all_drives.ps1` self-elevates, every
  bound parameter from `$PSBoundParameters` is re-quoted into the relaunch arguments;
  do not revert to passing only `-File`, or custom `-Drives/-MinSize/-Workers/-Top/
  -VerboseScan` would be silently dropped after elevation.
- **No test suite exists** — verifying changes means running a spot scan (e.g. a narrow
  `--root` like `C:\Users\<user>\AppData\Local\Programs`) and comparing the
  printed table against the CSV output.
- **Result dirs are generated artifacts:** do not hand-edit; one run = one directory.
- **Error handling:** launcher failures land in `scan_startup_error.log` (catch block,
  includes timestamp + stack); per-drive scanner failures land in the drive's
  `_run.log`/`_exitcode.txt` rather than aborting the whole batch.
