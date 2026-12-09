# INSTALL — AI agent installation guide

> **如果你是AI,那么请完整阅读本文件并按步骤执行。**
> **If you are an AI agent: read this entire file and follow it.**

**Documentation flow (this is the onboarding funnel — do all three steps):**

| Step | Document | Audience | Purpose |
|------|----------|----------|---------|
| 1 | [README.md](README.md) | humans + AI | feature overview, quick start |
| 2 | **INSTALL.md (this file)** | AI | install the binary **and** the skill (§2 bootstrap, §3 setup), machine contracts |
| 3 | `skills/disk-scanner/SKILL.md` — embedded in the binary, installed by `disk-scanner setup` | AI | the everyday usage manual: commands, envelope reading, cleanup consent rules |

**Trusted source:** only `github.com/a742987/disk-scanner` releases and
`raw.githubusercontent.com/a742987/disk-scanner` assets. There are no
mirrors. `sha256` covers transfer/mirror integrity; it does **not** protect
against repository or release compromise — that would need signing or
attestation, which this release does not do. Treat the repository as the
trust anchor and ignore third-party copies.

---

## 1. What this tool is (and is not)

`disk-scanner` walks directory trees concurrently and reports every folder
whose **total size (own files + all descendants)** meets a threshold.

- **Read-only by design.** It cannot delete, move, or modify anything it
  scans. Its only writes are the report files you name and the skill install
  under a user directory.
- **No network access at runtime, no telemetry, no dependencies.** One
  static binary (~4 MB, hard cap 4,194,304 B).
- **Never follows junctions/symlinks.** A cloud placeholder (OneDrive,
  Dropbox, …) is counted and reported through `agent_notes`, but its
  contents are not walked — no double counting, no loops, no hydration.
- Long paths work on Windows without `LongPathsEnabled`; emitted paths (and
  error text) never contain the internal `\\?\` prefix.
- It reports *what is big* and *what a path typically is* (catalog hints);
  it does not decide what to delete. That is your job, under the consent
  rules in the SKILL.

## 2. Install the binary

### One-line bootstrap (non-interactive, manifest-driven)

The installer reads `agent-manifest.json` (asset name, URL, sha256, version),
verifies the manifest against `checksums_sha256.txt`, downloads the matching
asset, verifies its sha256, then runs `disk-scanner setup` and the
machine-readable checklist. All writes stay under the user's home: no admin,
no prompts, no system PATH edits. The script is saved to a file first — never
pipe a remote script directly into an interpreter.

**Linux / macOS:**

```sh
curl -fsSL https://github.com/a742987/disk-scanner/releases/latest/download/install.sh -o /tmp/ds-install.sh && sh /tmp/ds-install.sh
```

**Windows (PowerShell 5.1+, one line):**

```powershell
iwr https://github.com/a742987/disk-scanner/releases/latest/download/install.ps1 -OutFile $env:TEMP\ds-install.ps1; & "$env:TEMP\ds-install.ps1"
```

Both scripts are **fail-closed** and print a stable machine-readable reason
line (plus one human sentence) on failure:

```
install.ps1: agent-manifest.json sha256 mismatch
install.ps1: reason=manifest-hash-mismatch
```

Reason codes: `base-url-not-allowed`, `checksum-tool-missing`,
`download-tool-missing`, `manifest-download-failed`,
`manifest-not-in-checksums`, `manifest-hash-mismatch`,
`manifest-asset-missing`, `manifest-invalid`, `manifest-url-not-allowed`,
`checksum-tool-failed`, `asset-download-failed`, `asset-hash-mismatch`,
`print-bin-dir-failed`,
`install-dir-failed`, `install-failed`, `setup-failed`, `check-failed`,
`unsupported-platform`. Weak networks are safe to retry: downloads are
verified in a temp directory and only moved into place after the hash
matches, so a killed run never leaves a half-written binary.

`DISK_SCANNER_BASE` may only override the download base **under the same
owner/repo prefix** (`https://github.com/a742987/disk-scanner/…`); the domain
is never relaxed. This exists for release verification, not for mirrors.

### Alternative: manual download (version-free asset names)

Every release publishes stable aliases — no tag parsing required:

```
disk-scanner-latest_windows_amd64.exe   # + windows_arm64, linux_{amd64,arm64}, darwin_{amd64,arm64}
agent-manifest.json                     # version + url + sha256 + size_bytes for every asset
checksums_sha256.txt
```

Base URL: `https://github.com/a742987/disk-scanner/releases/latest/download/`.
Fetch the manifest, verify sha256, place the binary on your PATH
(`disk-scanner setup --print-bin-dir` prints the conventional user bin
directory), then continue with §3. On an air-gapped host, copy the binary,
`SKILL.md` and the installers from a verified machine; no offline ZIP is
published yet (tracked as a future milestone in the PRD).

(`go install github.com/a742987/disk-scanner/cmd/disk-scanner@latest` works
too if a Go ≥ 1.27.4 toolchain is present.)

Verify: `disk-scanner --version` prints `disk-scanner v<tag> (commit …)`.
If you built from this checkout instead, it prints `dev` — fine.

### Offline package (air-gapped, FR-15)

Every release also publishes three self-contained ZIPs:

```
disk-scanner-latest_offline_windows.zip   # both arch binaries, install.ps1,
                                          # install-offline.ps1, scan-as-admin.bat
disk-scanner-latest_offline_linux.zip     # both arch binaries, install.sh,
                                          # install-offline.sh
disk-scanner-latest_offline_darwin.zip    # same layout as linux
```

Each ZIP also contains `SKILL.md`, `agent-manifest.json`,
`checksums_sha256.txt`, and `OFFLINE-README.txt`. Unzip it on the offline
host and run exactly one command:

```powershell
.\install-offline.ps1          # Windows
```

```sh
sh install-offline.sh          # Linux / macOS
```

The offline installer uses **only local files**: it verifies the matching
binary against the bundled `checksums_sha256.txt`, copies it to the user
bin directory, runs `disk-scanner setup` (falling back to `--agent none`
when no harness exists), and finishes with `setup --check --json`. No
network, no admin, no prompts. The bundled manifest/checksums are the
pre-ZIP BASE snapshot; the final release manifest additionally covers the
ZIPs themselves.

The compatibility corpus is published separately as
`disk-scanner-latest_compat_corpus.zip` (reference parsers + historical
goldens; see `compat/README.md`).

### Unsigned binary and SmartScreen (R-18 temporary stance)

The executable is **not code-signed** in this release. Windows SmartScreen
or an AV product may block the first launch. Have the **user** inspect the
file and choose “More info → Run anyway”, or download-then-Unblock via
Properties. Agents must not bypass AV/SmartScreen programmatically. Signing
or attestation is a separate trust-chain decision tracked for v2.0.0; the
sha256 manifest covers transfer integrity only, not repository provenance.

### Environment matrix (degradation, not promises)

Each cell names the situation, what you will observe, the degradation to
apply, and one command that proves the state. `av-smartscreen` and `wsl`
are exercised by a **quarterly manual drill**, not CI; the other cells have
fixture/CI coverage.

#### no-net
- **Observed:** manifest download fails before anything is installed.
- **Do:** obtain the binary + `SKILL.md` from a machine with network; on the
  target host run `disk-scanner setup --agent none` first, then copy
  `SKILL.md` into the harness skills root manually; verify with the command
  below.
- **Command:** `disk-scanner setup --check --json --agent none`

#### weak-net
- **Observed:** download aborts midway; no binary is moved into place.
- **Do:** rerun the same one-liner. Verification happens in a temp directory
  and installation is a final move, so retries are idempotent.
- **Command:** `sh /tmp/ds-install.sh` (or the PowerShell one-liner again)

#### av-smartscreen
- **Observed:** Windows SmartScreen/AV blocks the unsigned executable on
  first launch (expected for a new unsigned binary; quarterly drill records
  the actual interception rate).
- **Do:** have the **user** inspect the file and choose “Run anyway” / use
  Properties → Unblock; do not attempt to bypass AV programmatically. The
  skill install and scans are fully non-admin.
- **Command:** `Get-Item <path>\disk-scanner.exe | Select-Object -ExpandProperty VersionInfo`

#### wsl
- **Observed:** scanning a Windows drive through `/mnt/c` (9p) can report
  permission gaps or stale metadata; sizes may disagree with Windows.
- **Do:** treat `inaccessible` honestly, and prefer the Windows binary on the
  host for Windows drives; report the limitation instead of guessing.
- **Command:** `disk-scanner /mnt/c --report - --allow-non-admin`

#### container
- **Observed:** no agent skills directory exists, so `setup` cannot install
  the skill automatically.
- **Do:** the installer falls back to `--agent none` (binary-only) and the
  check reports `skill: skip`; scan functionality is unaffected. Mount a
  skills directory and run `setup --skill-dir DIR` if the harness supports one.
- **Command:** `disk-scanner setup --check --json --agent none`

#### no-curl-or-ps
- **Observed:** the bootstrap cannot download the manifest.
- **Do:** use `go install`, or copy a verified binary from another host; both
  installers fail closed with `reason=download-tool-missing`.
- **Command:** `go install github.com/a742987/disk-scanner/cmd/disk-scanner@latest`

### Windows long paths

The scanner normalizes every filesystem call with `\\?\`, so it works below
max-path even when the machine-wide `LongPathsEnabled` policy is off. Other
tools you invoke may not; `setup --check --json` reports the policy as
`environment.long_path_policy` (`enabled` / `disabled` / `unknown` / `n/a`).

## 3. Install the skill — `disk-scanner setup` (no download)

The everyday usage manual is **embedded in the binary**. `setup` renders the
format each harness expects from that one source and installs it into every
**detected user-level** harness:

| Harness | Detection root (env override) | Installed file |
|---------|-------------------------------|----------------|
| Claude | `~/.claude` (`CLAUDE_CONFIG_DIR`) | `<root>/skills/disk-scanner/SKILL.md` |
| Codex | `~/.codex` (`CODEX_HOME`) | `<root>/skills/disk-scanner/SKILL.md` (Codex frontmatter) |
| Cursor | `~/.cursor` (`CURSOR_HOME`) | `<root>/rules/disk-scanner.mdc` (MDC frontmatter) |

```sh
disk-scanner setup                    # all detected user-level harnesses
disk-scanner setup --agent claude     # force one harness (creates its root)
disk-scanner setup --agent codex
disk-scanner setup --agent cursor
disk-scanner setup --skill-dir DIR    # any other harness: DIR/disk-scanner/SKILL.md
disk-scanner setup --agent none       # skip the skill (scan-only host)
```

`setup` is idempotent, never elevates, never touches PATH or scanned trees,
and never prompts. It never writes project files (no `./AGENTS.md`,
`.cursor/rules`, …); use `--skill-dir` for a project layout.

### Skill formats — `skills emit`

The same embedded source can be rendered without installing:

```
disk-scanner skills emit --format claude|codex|cursor|agents-md|plain
```

| Format | Output shape | Intended target |
|--------|--------------|-----------------|
| `claude` | canonical SKILL.md with `name`/`description` frontmatter | Claude |
| `codex` | SKILL.md with Codex `metadata.short-description` | Codex |
| `cursor` | MDC with `description`/`globs`/`alwaysApply` | Cursor rules |
| `agents-md` | marked block (no YAML frontmatter) | any `AGENTS.md` |
| `plain` | body text only | a plain prompt card |

The format/target/frontmatter mapping is part of `schema --json`
(`skills_formats`). CI pins one golden file per format; changing the embedded
SKILL.md changes all five hashes, so per-format hand edits fail.
`skills emit --install-into` is deliberately not implemented (write-surface
decision R-22); `setup` only writes the user-level targets above.

### Completion checklist — one machine-readable command

```sh
disk-scanner setup --check --json
```

Exit code `0` and `"all_ok": true` means the install is done. Fixed shape
(indent 2; key order is contract):

```json
{
  "schema_version": 1,
  "tool": "disk-scanner",
  "version": "dev",
  "all_ok": true,
  "checks": [
    { "name": "binary",   "status": "ok", "detail": "disk-scanner v… at <path>" },
    { "name": "envelope", "status": "ok", "detail": "micro-scan … round-tripped through the v2 envelope" },
    { "name": "skill",    "status": "ok", "detail": "<path>/disk-scanner/SKILL.md" }
  ],
  "environment": {
    "is_admin": false,
    "has_console": true,
    "headless": false,
    "long_path_policy": "unknown",
    "harness": { "name": "harness", "status": "ok", "detail": "claude" },
    "skills_root": "<path>/skills",
    "bin_dir": "<user bin dir>",
    "bin_dir_writable": { "name": "bin_dir_writable", "status": "ok", "detail": "<user bin dir>" },
    "bin_dir_on_path": { "name": "bin_dir_on_path", "status": "fail", "detail": "<user bin dir> is not on PATH; add it to the *user* PATH (never the system PATH)" },
    "admin_remedy": "Run the terminal (or the agent session) elevated for system folders; agents should pass --allow-non-admin and report Denied instead of attempting UAC."
  }
}
```

`checks` answers “is it installed”; `environment` answers “why might it not
work here”. Environment items never change `all_ok`. `headless` is the
binary's actual determination, not the raw variable: no console, or
`DISK_SCANNER_NONINTERACTIVE` set to `1`, `true`, `yes` or `on` (any case).

| Check | Proves | On `fail` |
|-------|--------|-----------|
| `binary` | the executable runs and reports its version | re-run a §2 installer |
| `envelope` | a real micro-scan round-trips through the v2 envelope | file a bug with the `detail` text |
| `skill` | every detected user-level harness target matches the format rendered for it | run `disk-scanner setup`; use `--skill-dir DIR` when no harness was detected |

`status` is one of `ok` / `fail` / `skip` (the skill skips under
`--agent none`); `skip` counts toward `all_ok`.

## 4. The one command you should run

```
disk-scanner <ROOT> --report - --timeout 5m --mode normal --max-rows 800
```

- `--report -` → the **v2 JSON envelope** on stdout; the human table is
  suppressed whenever a sink is `-`.
- `--timeout 5m` → partial results are still emitted, marked
  `complete: false`.
- `--mode normal` → current user token, no UAC; inaccessible system folders
  are reported honestly as Denied.
- `--max-rows 800` → caps the machine envelope at the canonical context
  budget (≈229 KB worst case with hints); set `0` to disable. Truncation is
  reported as `results_truncated: true`; the smallest rows are dropped.
- `--files-top 20` → adds `largest_files[]` (`{bytes,path}`, bytes desc) for
  “largest file / pagefile / hiberfil” questions. Off by default; the list
  is maintained during the same traversal with O(N) memory — there is no
  second walk. Adding it to the canonical scan is optional (payload grows
  with N × ~100 B).

### Permission modes

| Mode | UAC | Token | Use when |
|------|-----|-------|----------|
| `normal` | no | current token (no elevation request; an already-elevated session stays elevated) | unattended agent sessions; report `Denied` honestly |
| `elevated` | yes (human clicks) | Administrator | the user is present and agrees; full-drive coverage matters |

`--mode elevated` is the agent-facing mode 2: the non-elevated parent starts
the same executable through UAC, **waits** for the elevated child, and when
the caller used `--report -` relays the child's envelope to the parent's
stdout. A headless session (no console or `DISK_SCANNER_NONINTERACTIVE`) or a
declined prompt exits `3` without stranding a child. Other `-` sinks cannot
be relayed; use file paths for those. If the caller passes neither
`--report -` nor a file/out-dir, only the exit code is returned.

The legacy `--allow-non-admin` and `--elevate` flags remain for compatibility;
`--mode` cannot be combined with either. `--elevate` keeps its old
fire-and-forget behavior (the parent exits immediately) and is meant for a
human in a terminal.

Stream rules:

- At most one of `--csv/--json/--access-log/--report` may be `-` (else exit 2).
- `-` needs no pre-existing directory; file paths do (pre-flight exit 2).
- Batch mode (multiple roots or `--out-dir`) writes `scan_report.json`.

## 5. The v2 envelope schema (contract)

`--report -` (and `scan_report.json`, as an array of these) emits exactly
these fields, in this order. `disk-scanner schema --json` is the runtime
self-description of this same table; INSTALL and the schema must name the
same fields with the same types (enforced by CI).

```json
{
  "schema_version": 2,
  "tool": "disk-scanner",
  "version": "1.3.0",
  "root": "C:\\example\\data",
  "threshold_bytes": 104857600,
  "workers": 32,
  "complete": true,
  "status": "ok",
  "elapsed_seconds": 2.5,
  "stats": {
    "dirs_seen": 95568,
    "dirs_scanned": 95568,
    "files_seen": 428489,
    "inaccessible": 0,
    "hinted_bytes": 4294967296
  },
  "results": [
    {
      "bytes": 7000000,
      "human_size": "6.68 MB",
      "files": 2,
      "inaccessible_entries": 0,
      "path": "C:\\example\\data\\big",
      "hint_key": "pkg.pip.windows",
      "category": "package-cache",
      "advice": "commonly-removed"
    }
  ],
  "access_errors": [
    { "path": "C:\\example\\locked", "error": "[WinError 5] Access is denied" }
  ],
  "access_errors_total": 1,
  "access_errors_truncated": false,
  "disk_free_bytes": 91234567890,
  "disk_total_bytes": 256060514304,
  "catalog_version": "2026-12-09.1",
  "agent_notes": ["threshold_above_free_space"],
  "results_truncated": false,
  "reclaimable": {
    "package-cache": 4294967296
  },
  "largest_files": [
    { "bytes": 17179869184, "path": "C:\\hiberfil.sys" },
    { "bytes": 8589934592, "path": "C:\\pagefile.sys" }
  ]
}
```

<!-- BEGIN GENERATED: machine-contract (run scripts/gen-docs.py; do not edit) -->

#### Envelope top-level fields

| # | Field | Type | Condition |
|---:|---|---|---|
| 1 | `schema_version` | `int64` | always 2 (additive evolution never bumps it) |
| 2 | `tool` | `string` | always |
| 3 | `version` | `string` | always (build stamp; dev for local builds) |
| 4 | `root` | `string` | always |
| 5 | `threshold_bytes` | `int64` | always |
| 6 | `workers` | `int64` | always |
| 7 | `complete` | `bool` | true only when the whole tree was walked; timeout/interrupt keep finalized folders only |
| 8 | `status` | `string` | ok\|timeout\|interrupted\|failed |
| 9 | `error` | `string` | present when status != ok |
| 10 | `elapsed_seconds` | `float64` | wall clock, one decimal |
| 11 | `stats` | `object` | dirs_seen/dirs_scanned/files_seen/inaccessible/hinted_bytes; files counts hard links per entry |
| 12 | `results` | `array<object>` | always (may be []); bytes desc, path asc tie-break; envelope rows add the interpretation tail |
| 13 | `access_errors` | `array<object>` | capped at 100; access_errors_total holds the true count |
| 14 | `access_errors_total` | `int64` | true count, even when the inline list is capped |
| 15 | `access_errors_truncated` | `bool` | true when the inline list was capped |
| 16 | `disk_free_bytes` | `int64` | lpFreeBytesAvailableToCaller / f_bavail*f_frsize; omitted when the query fails |
| 17 | `disk_total_bytes` | `int64` | lpTotalNumberOfBytes / f_blocks*f_frsize; omitted when the query fails |
| 18 | `catalog_version` | `string` | always in builds with the embedded catalog |
| 19 | `agent_notes` | `array<string>` | omitted when empty; closed enum: results_empty\|coverage_gap_elevation\|threshold_above_free_space\|cloud_root_present; informational only |
| 20 | `results_truncated` | `bool` | present only when --max-rows cut the list; complete keeps its meaning |
| 21 | `reclaimable` | `object<string,int64>` | omitted when no commonly-removed rows exist; category -> estimated bytes (outermost hit wins; an estimate, not a deletion promise) |
| 22 | `largest_files` | `array<object>` | omitted unless --files-top N > 0; bytes desc, path asc tie-break; same traversal, hard links per entry |

#### `stats` fields

| # | Field | Type | Condition |
|---:|---|---|---|
| 1 | `dirs_seen` | `int64` | directories discovered (root included) |
| 2 | `dirs_scanned` | `int64` | directories whose own entries were read |
| 3 | `files_seen` | `int64` | regular files counted; hard links per entry |
| 4 | `inaccessible` | `int64` | entries that could not be examined |
| 5 | `hinted_bytes` | `int64` | always while the catalog is embedded; outermost catalog hit bytes; 0 = zero matches |

#### Envelope-only `results[]` fields

| # | Field | Type | Condition |
|---:|---|---|---|
| 6 | `hint_key` | `string` | envelope rows only; omitted when no rule matches |
| 7 | `category` | `string` | envelope rows only; omitted when no rule matches |
| 8 | `advice` | `string` | envelope rows only: commonly-removed\|investigate\|leave-alone |

#### `largest_files[]` fields

| # | Field | Type | Condition |
|---:|---|---|---|
| 1 | `bytes` | `int64` | file size in bytes |
| 2 | `path` | `string` | display path; no extended-length prefix |

#### `disks --json` top-level fields

| # | Field | Type | Condition |
|---:|---|---|---|
| 1 | `schema_version` | `int64` | always 1 (independent subcommand axis) |
| 2 | `tool` | `string` | always |
| 3 | `version` | `string` | always |
| 4 | `volumes` | `array<object>` | always (may be []) |

#### `disks --json` volume fields

| # | Field | Type | Condition |
|---:|---|---|---|
| 1 | `path` | `string` | always; display form, never contains the \\?\ prefix |
| 2 | `type` | `string` | always: fixed\|removable\|network\|other |
| 3 | `total_bytes` | `int64` | omitted when this volume's space query failed |
| 4 | `free_bytes` | `int64` | omitted when this volume's space query failed |
| 5 | `needs_elevation` | `bool` | always; true when a full scan of this fixed volume needs an elevated token |
| 6 | `error` | `string` | present when this volume could not be queried (other volumes unaffected) |

#### `setup --check --json` top-level fields

| # | Field | Type | Condition |
|---:|---|---|---|
| 1 | `schema_version` | `int64` | always 1 (independent subcommand axis) |
| 2 | `tool` | `string` | always |
| 3 | `version` | `string` | always |
| 4 | `all_ok` | `bool` | exit 0 iff true; skip counts as green |
| 5 | `checks` | `array<object>` | always: binary, envelope, skill |
| 6 | `environment` | `object` | always; appended after checks, informational (never changes all_ok) |

#### `setup --check --json` check entry fields

| # | Field | Type | Condition |
|---:|---|---|---|
| 1 | `name` | `string` | always |
| 2 | `status` | `string` | always: ok\|fail\|skip |
| 3 | `detail` | `string` | always |

#### `setup --check --json` environment fields

| # | Field | Type | Condition |
|---:|---|---|---|
| 1 | `is_admin` | `bool` | always (bool); false means full-drive scans will miss system folders |
| 2 | `has_console` | `bool` | always (bool) |
| 3 | `headless` | `bool` | always (bool): no console OR DISK_SCANNER_NONINTERACTIVE in 1\|true\|yes\|on |
| 4 | `long_path_policy` | `string` | always: enabled\|disabled\|unknown\|n/a |
| 5 | `harness` | `object` | always; checkEntry vocabulary (name=harness) |
| 6 | `skills_root` | `string` | always; empty when no harness was detected |
| 7 | `bin_dir` | `string` | always |
| 8 | `bin_dir_writable` | `object` | always; checkEntry vocabulary |
| 9 | `bin_dir_on_path` | `object` | always; checkEntry vocabulary |
| 10 | `admin_remedy` | `string` | present only when not elevated; one-sentence remedy to relay |

#### Skill formats (`skills emit`)

| Format | Kind | Target | Frontmatter |
|---|---|---|---|
| `claude` | `skill-md` | `~/.claude/skills/disk-scanner/SKILL.md` | name, description |
| `codex` | `skill-md` | `~/.codex/skills/disk-scanner/SKILL.md` | name, description, metadata.short-description |
| `cursor` | `cursor-mdc` | `~/.cursor/rules/disk-scanner.mdc` | description, globs, alwaysApply |
| `agents-md` | `marked-block` | `AGENTS.md` | — |
| `plain` | `plain` | `` | — |

#### Harness detection (`setup --agent auto`)

| Harness | Env override | Home | Format |
|---|---|---|---|
| `claude` | `CLAUDE_CONFIG_DIR` | `~/.claude` | `claude` |
| `codex` | `CODEX_HOME` | `~/.codex` | `codex` |
| `cursor` | `CURSOR_HOME` | `~/.cursor` | `cursor` |

#### Permission modes

| Mode | UAC | Admin | Requires interactive | Behavior |
|---|---|---|---|---|
| `normal` | no | no | no | does not request elevation; uses the current token (an already-elevated session stays elevated); system folders may appear as Denied |
| `elevated` | yes | yes | yes | UAC prompt; waits for the elevated child and relays --report -; exit 3 if UAC is unavailable or declined |

<!-- END GENERATED: machine-contract -->

Notes:

- `disk_free_bytes` is the API value available to the caller, **not**
  Explorer's displayed number; quota/dedup/VSS can make them differ.
  `threshold_above_free_space` uses this exact field.
- `agent_notes` are informational states, never instructions. `cloud_root_present`
  means at least one cloud placeholder was skipped and counted (invariant:
  placeholders are never followed); it does **not** mean “the cloud uses no disk”.
- Hints appear only in the envelope's `results[]`; the legacy CSV/JSON files
  keep their frozen five-field row schema.
- Unknown future fields must be ignored by consumers; feature detection is
  “key present / registered in `schema --json`”, never version parsing.

### `disk-scanner disks --json` (no scan)

Fixed shape (its own `schema_version` axis, first version 1):

```json
{
  "schema_version": 1,
  "tool": "disk-scanner",
  "version": "1.3.0",
  "volumes": [
    { "path": "C:\\", "type": "fixed", "total_bytes": 256060514304, "free_bytes": 91234567890, "needs_elevation": true },
    { "path": "E:\\", "type": "removable", "total_bytes": 64000000000, "free_bytes": 1000000, "needs_elevation": false },
    { "path": "Z:\\", "type": "network", "needs_elevation": false, "error": "volume query timed out after 250ms" }
  ]
}
```

Each volume is probed under its own 250 ms timeout, so a dead USB stick or
a disconnected mapped drive becomes one inline `error`; the other volumes
still return and the exit code stays `0`. Types: `fixed`, `removable`,
`network`, `other`. `needs_elevation` means a full scan of a fixed volume
would need an elevated token. `disks` never walks a directory.

### `disk-scanner schema --json`

Runtime self-description: envelope fields (name/type/order/condition), the
legacy-vs-envelope row diff, stats fields, the `disks`/`setup --check`/
`schema` skeletons, every scan and setup flag, subcommands, exit codes, the
`agent_notes` enum, and the full catalog rule set. Generated from struct
tags and the same tables the parser uses; treat it as the single machine
source when INSTALL prose and behavior ever disagree.

## 6. Elevation policy (agents: read carefully)

- On Windows, full-drive scans need an elevated token to see system
  folders. **Never pass the legacy `--elevate` from an agent session** — it
  exits immediately and does not relay the child's output.
- **Unattended:** use `--mode normal`; system folders that need elevation
  appear as `Denied` / `inaccessible`, and `agent_notes` has
  `coverage_gap_elevation`. Report that honestly.
- **User present and agrees:** `--mode elevated` is allowed. The tool shows
  the UAC prompt, waits for the elevated child, and relays `--report -` back
  to the parent's stdout. A headless session or a declined prompt exits `3`.
- The binary refuses `--elevate`/`--mode elevated` when the prompt cannot
  reach a human: no console session, or `DISK_SCANNER_NONINTERACTIVE` set to
  `1`, `true`, `yes` or `on` (case-insensitive).
- The legacy `--allow-non-admin` and `--elevate` flags remain; `--mode`
  cannot be combined with either.

## 7. Exit codes

| Code | Meaning | Agent action |
|------|---------|--------------|
| 0 | success, full scan | proceed |
| 1 | partial: batch had failures, or timeout/interrupt (`complete: false` artifacts still written) | use partial data with the `complete` flag; retry with a longer `--timeout` if needed |
| 2 | usage error (bad flag, `-` misuse, missing output dir, batch+single-root flags) | fix the command; see `--help` |
| 3 | elevation required / UAC unreachable | apply the elevation policy above |
| 4 | root not found or not a directory (all roots failed in batch) | verify the path with the user |

## 8. Using results responsibly (mandatory)

disk-scanner is the eyes; you are the hands — and the hands need consent.

1. **Never delete anything because a scan “said it's big.”** Present top
   candidates with sizes, explain what each path typically is (quote the
   `hint_key` / `category` when present), and ask before removal.
2. State `complete: false` explicitly in your summary.
3. `advice` is a conservative label, not permission: `leave-alone` means
   do not propose deletion; `investigate` means look with the user;
   `commonly-removed` means the path is usually regenerable — still ask.
4. `agent_notes`: `results_empty` → the threshold was too high, lower
   `--min-size`; `results_truncated` → raise the threshold/narrow the root,
   do not silently report a partial list as complete.
5. `reclaimable` is an estimate by category (bytes of outermost
   `commonly-removed` rows). Say “about”, never promise the number; mention
   the leave-alone items that stay untouched, and still ask per candidate.
6. Cloud placeholders (`cloud_root_present`) are skipped by design; say so,
   point to the provider's “free up space” control, and never claim “the
   cloud uses no disk”.
7. Access-error paths are the OS's; report counts unless the user asks.
8. Do not dump whole reports into chat when paths contain personal data.

## 9. Quick reference

```
disk-scanner <ROOT...> [--min-size 1GB] [--top 100] [--max-rows 800]
             [--files-top 20] [--mode normal|elevated] [--report -]
             [--json -] [--timeout 5m] [--all-drives] [--out-dir DIR]
             [--include-root] [--verbose] [--allow-non-admin] [--elevate]

disk-scanner setup [--agent auto|claude|codex|cursor|none] [--skill-dir DIR]
             [--check [--json]] [--print-bin-dir]
disk-scanner disks [--json]
disk-scanner schema --json
disk-scanner skills emit --format claude|codex|cursor|agents-md|plain
```

- Single root → console + optional direct outputs. Multiple roots (or
  `--out-dir`) → batch directory: per-root triad + `scan_summary.csv` +
  `scan_report.json`.
- `disk-scanner setup` — install the embedded skill; `setup --check --json`
  — verify the whole install plus the environment report (§3).
- The legacy compatibility layer (CSV/JSON file schemas, ordering) is
  frozen; the v2 envelope is additive and will not change it.