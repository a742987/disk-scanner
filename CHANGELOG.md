# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); the project uses
[semantic versioning](https://semver.org/spec/v2.0.0.html).

## [1.4.1] - 2026-12-09

Harness coverage and explicit permission modes (the FR-16 / v2.x track,
released as a patch at the owner's request). Additive; legacy
`--allow-non-admin`/`--elevate` and all frozen schemas remain.

### Added

- FR-16 `disk-scanner skills emit --format claude|codex|cursor|agents-md|plain`:
  all five formats render from the one embedded SKILL.md; per-format goldens
  and a source-change test make hand edits fail CI. The format/target/
  frontmatter mapping is exposed as `schema --json` → `skills_formats`.
- `setup --agent auto` now detects every user-level Claude/Codex/Cursor
  layout and installs the rendered format into all of them; explicit
  `--agent claude|codex|cursor` forces one, `--skill-dir DIR` remains the
  fallback. Project files (`./AGENTS.md`, `.cursor/rules`) are never
  auto-written. `setup --check` verifies every installed target.
- `--mode normal|elevated` permission profiles (also in `schema --json` →
  `permission_modes`). `normal` uses the current token with no UAC;
  `elevated` is agent-invokable, shows the UAC prompt, **waits** for the
  elevated child, and relays `--report -` back to the parent's stdout.
  Headless sessions or a declined prompt exit 3. Legacy `--elevate` and
  `--allow-non-admin` are retained but cannot be combined with `--mode`.
- Installers/docs/README×10/SKILL/scenarios updated for modes and
  `skills emit`; Q9 still exercises `--files-top`.

### Changed

- `setup --check --json`'s `skill` entry now aggregates every detected
  user-level harness; `environment.harness` lists their names and
  `environment.skills_root` their roots. Exit semantics are unchanged.
- Visible subcommands reach 6 (scan/completion/setup/disks/schema/skills)
  under the v2.x grammar budget; scan `flagDefs` is 19.

### Not included

- `skills emit --install-into` (write-surface amendment R-22), final R-18
  signing decision (v2.0.0), FR-17 Q9 LLM drill (feature remains opt-in).

## [1.4.0] - 2026-12-09

v1.4.0 — journey closure and delivery hardening. Additive; all v1.3/v1.2
envelope readers must keep working (FR-19 gate).

### Added

- Envelope `reclaimable`: `{category: bytes}` for `advice=commonly-removed`
  rows, outermost hit wins (nested caches are not double-counted). It is an
  estimate, never a deletion promise; `leave-alone` items stay untouched.
  Omitted when no such rows exist.
- `--files-top N` (default 0 = off) + envelope `largest_files[]`
  (`{bytes,path}`, bytes desc, path asc tie-break). The bounded heap is
  maintained in the SAME traversal (O(N) memory, no second walk); hard
  links remain per-entry like `files`. Measured v1.4 binary delta at the
  time of writing: +16,896 B on windows/amd64 (FR-17 tax gate ≤60 KB;
  total 3,713,024 B, still under the 3,874,304 B v1.3 landing budget).
- Offline ZIP families (`disk-scanner-latest_offline_{windows,linux,darwin}.zip`)
  with both arch binaries, the platform installer, `install-offline.ps1` /
  `install-offline.sh`, SKILL.md, the BASE manifest/checksums, and a README.
  The offline installer verifies local bytes, installs under the user bin
  dir, runs setup, and ends with `setup --check --json` — one command, zero
  network. New `scripts/make-zips.py` builds deterministic ZIPs;
  `scripts/gen-manifest.sh` gains an `INCLUDE_OFFLINE` two-pass mode and
  appends `offline`/`corpus` sections (tail-only) for the final manifest.
- Compatibility corpus asset `disk-scanner-latest_compat_corpus.zip`
  (reference parsers, historical goldens, generated CORPUS-MANIFEST.json);
  packaged by the same generator and covered by the bidirectional dist
  assertion.
- CI/release: offline acceptance fixture (build ZIPs → extract → verify →
  install with the offline installer), corpus content assertions, Python
  tooling compile check, and a dedicated offline gate in release.yml.
- R-20: INSTALL.md's machine-contract tables are now generated from
  `schema --json` by `scripts/gen-docs.py` between fixed markers; `--check`
  runs in the docs gate and fails on drift. Manual edits inside the block
  are rejected by CI.
- `--files-top` is documented in all ten READMEs; `reclaimable` /
  `largest_files` are in INSTALL, SKILL and the schema registry. Q9's
  scenario now exercises the file-level answer.

### Changed

- INSTALL documents the offline package, the corpus asset, and the unsigned
  binary/SmartScreen stance (R-18 temporary position: no signing, user
  Unblock guidance, quarterly interception drill).
- FR-13 environment matrix: weak-net, no-curl/no-PS and container cells
  have fixture coverage; av-smartscreen and WSL remain quarterly **manual**
  drills (never claimed as CI-green).

### Not yet included (tracked for v2.x / later v1.4 work)

- R-18 final signing/attestation decision (due v2.0.0), FR-16 `skills emit`,
  POSIX parity. R-20 generation is implemented for the INSTALL contract
  tables; translated README prose stays hand-maintained as designed.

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
