# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); the project uses
[semantic versioning](https://semver.org/spec/v2.0.0.html).

## [1.3.0] - 2026-12-09

v1.3.0 — interpretation and self-description. Every legacy schema stays
byte-frozen; all additions are appended per PRD §6.1.

### Added

- Envelope `disk_free_bytes` / `disk_total_bytes` (available-to-caller and
  total volume size; GetDiskFreeSpaceExW / statvfs twins), omitted when the
  query fails. `threshold_above_free_space` uses the same field.
- Known-folder catalog (`internal/catalog`, 134 embedded rules, versioned):
  envelope rows gain `hint_key` / `category` / `advice` (envelope only; CSV
  and legacy JSON rows stay frozen), plus `stats.hinted_bytes` (outermost
  hit wins, nested hits deduplicated). Includes Chinese-user paths
  (WeChat/Tencent/QQ), OneDrive/Nutstore/Baidu cloud roots, WinSxS and the
  first-batch package/browser/build caches. Advice is a closed conservative
  enum; every rule has a witness test.
- `agent_notes` closed enum: `results_empty`, `coverage_gap_elevation`,
  `threshold_above_free_space`, `cloud_root_present`. Cloud placeholders
  are detected via reparse tags (never followed) and counted, so skipped
  cloud stubs are no longer silent.
- `--max-rows N` (default 0 = unlimited) + envelope `results_truncated`:
  truncates the sorted tail in the machine envelope only; `complete` keeps
  its meaning. Canonical SKILL value is 800 (≈229 KB worst case with hints,
  under the 256 KiB context budget).
- `disk-scanner disks [--json]`: scan-free volume inventory with fixed
  key order, per-volume 250 ms timeout, inline errors, network-safe.
- `disk-scanner schema --json`: runtime self-description generated from
  struct tags and code tables — envelope fields/types/order/conditions,
  legacy-vs-envelope row diff, stats, disks/setup-check/schema skeletons,
  all flags, subcommands, exit codes, agent_notes and the full catalog.
- `setup --check --json` now appends an `environment` object: admin,
  console, headless (binary predicate, env values 1|true|yes|on),
  long-path policy, detected harness/skills root, bin-dir writability and
  PATH, plus a relayable admin remedy. It never changes `all_ok`.
- Manifest-driven installers: `install.sh` / `install.ps1` read asset
  name/URL/sha256/version from `agent-manifest.json`, verify the manifest
  against `checksums_sha256.txt`, enforce the owner/repo URL prefix, verify
  the asset before moving it, and emit `reason=<code>` fail-closed lines.
  One-line bootstrap commands in README×10 and INSTALL §2. No more
  hard-coded asset names.
- `scripts/gen-manifest.sh` is the single source for the manifest +
  checksums (with per-asset `size_bytes`, build Go version and runner
  image); `scripts/check-dist.sh` enforces bidirectional file-set/hash
  integrity. Fixture tests cover an extra file, a missing file, a hidden
  manifest entry, a corrupted hash and a renamed asset.
- `docs/scenarios/` Q0..Q12 golden question set + five no-answer classes;
  CI asserts command parsing and field registration (no LLM).
- `compat/` v1.1/v1.2 reference parsers (Python + Node) and goldens; the
  blocking FR-19 gate runs against fresh single and batch envelopes.
- CI/release governance: dependency gate (only x/sys; net/http, crypto/tls,
  archive/zip, compress/* forbidden), six-platform size gate (4 MiB cap,
  3.70 MiB v1.3 windows budget), docs-contract gate (every flag in every
  README, every envelope field in INSTALL), environment-matrix anchors,
  installer behavior fixtures. Go is pinned to 1.27.4 everywhere.
- SKILL.md upgrade: `--max-rows 800` canonical command, `disks`/`schema`
  usage, hint/consent boundary, “net change” before/after playbook,
  opposite-direction empty-vs-truncated rules, inaccessible/cloud guidance,
  five-factor reconciliation and the five no-answer classes.

### Changed

- `go.mod` now requires the patch toolchain `go 1.27.4`; README/INSTALL/
  CONTRIBUTING build instructions follow.
- README×10 option tables gain `--max-rows`; all lead with the one-line
  bootstrap and a trusted-source declaration (releases + raw.githubusercontent
  only; sha256 ≠ anti-tamper).
- Batch/envelope construction samples volume space per root; a failed query
  omits the keys instead of fabricating zeros.

### Fixed

- Long-path policy reporting used the wrong RegGetValueW argument order and
  always returned `unknown`; it now reports enabled/disabled correctly.
- `sha256sum` output in binary-mode shells (`*filename`) is normalized in the
  release tooling and installers so fixtures and Windows dev shells agree.

### Not included (tracked for v1.4/v2.x per PRD)

- `reclaimable` aggregation, offline ZIP bundles, largest-files Top-N,
  quarterly AV/WSL drills, corpus release assets, `skills emit` and POSIX
  full parity.

## [1.2.0] - 2026-12-06

Agent-facing layer added (machine contract + one-shot self-install); every
legacy schema stays byte-frozen.

### Added

- `--report PATH|-`: v2 machine-readable JSON envelope (invocation
  metadata, `complete`/`status`, stats, legacy-schema rows, capped access
  errors). Batch mode writes the same envelopes as `scan_report.json`.
- `-` (stdout) support for `--csv/--json/--access-log`; a streaming sink
  suppresses the console table so pipes receive payload only, and at most
  one sink may be `-`.
- `--timeout 90s|10m` plus SIGINT/SIGTERM handling: a cancelled scan still
  emits finalized partial results marked `complete: false` (exit 1).
- Headless elevation guard: `--elevate` fails fast with guidance (exit 3)
  when no UAC prompt can reach a human — no console session, or
  `DISK_SCANNER_NONINTERACTIVE=1` — instead of stranding an invisible
  elevated child.
- `INSTALL.md` (machine contract for AI agents) and
  `skills/disk-scanner/SKILL.md` (Claude Code skill); all ten READMEs now
  lead with an "AI agents: read INSTALL.md" callout.
- `disk-scanner setup`: installs the binary-embedded SKILL.md
  (`//go:embed`, root package `diskscanner`) into a detected
  Claude-Code-style harness (`CLAUDE_CONFIG_DIR`, else `~/.claude`) or an
  explicit `--skill-dir DIR`; `--agent none` skips. Idempotent,
  non-interactive, writes only user directories, never elevates.
  `setup --check --json` is the whole INSTALL.md completion checklist as
  one machine-verifiable self-test (binary / v2-envelope micro-scan
  round-trip / skill byte-match; exit 0 ⇔ `all_ok: true`);
  `setup --print-bin-dir` prints the conventional user bin directory.
- Agent-addressable release assets: version-free `disk-scanner-latest_<os>_<arch>`
  aliases, `agent-manifest.json` (version, asset URLs and sha256s, skill
  digest), `SKILL.md`, and the checksum-verifying one-shot installers
  `install.sh` / `install.ps1`; `checksums_sha256.txt` now covers them all.
- CI parses the installer scripts alongside the completion scripts
  (`bash -n` on ubuntu; pwsh `ScriptBlock::Create` on windows).

### Removed

- `AGENTS.md` and `docs/PRD.md` are untracked (and `CLAUDE.md` never was):
  working notes and the approved design doc stay private to the dev
  machine. The frozen output schemas they documented remain pinned by
  source comments and byte-level tests; README pointers to the PRD were
  dropped accordingly.

### Fixed

- Fatal root-stat errors leaked the internal `\\?\` prefix into stderr;
  invariant #1 now covers error text and is pinned by a CLI test.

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
