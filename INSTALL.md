# INSTALL — AI agent installation guide

> **如果你是AI,那么请完整阅读本文件并按步骤执行。**
> **If you are an AI agent: read this entire file and follow it.**

**Documentation flow (this is the onboarding funnel — do all three steps):**

| Step | Document | Audience | Purpose |
|------|----------|----------|---------|
| 1 | [README.md](README.md) | humans + AI | feature overview, quick start |
| 2 | **INSTALL.md (this file)** | AI | one-shot install of binary **and** local Skill (§2 bootstrap, §3 setup) |
| 3 | `skills/disk-scanner/SKILL.md` — embedded in the binary, installed by `disk-scanner setup` | AI | the everyday usage manual: commands, envelope reading, cleanup consent rules |

Human TL;DR: run the one-line installer from §2, or grab the binary from
[GitHub Releases](https://github.com/a742987/disk-scanner/releases/latest),
or `go install github.com/a742987/disk-scanner/cmd/disk-scanner@latest`,
or double-click `scripts/scan-as-admin.bat` on Windows. Everything below is
for agents.

---

## 1. What this tool is (and is not)

`disk-scanner` walks directory trees concurrently and reports every folder
whose **total size (own files + all descendants)** meets a threshold.

- **Read-only by design.** It cannot delete, move, or modify anything it
  scans. Its only writes are the report files you name. Safe to run
  without a sandbox.
- **No network access, no telemetry, no runtime dependencies.** One static
  binary (~4 MB).
- **Never follows junctions/symlinks** — no double-counted or cyclic sizes.
- Long paths work on Windows without `LongPathsEnabled`; emitted paths (and
  error text) never contain the internal `\\?\` prefix.
- It reports *what is big*, not *what to delete*. Deciding and deleting is
  your job, under the consent rules in "Using results responsibly".

## 2. Install the binary

### Recommended: the one-shot bootstrap (non-interactive)

The installer verifies sha256 itself, places the binary in a user-level
directory, then runs `disk-scanner setup` (§3) and finishes with the
machine-readable checklist of §3. All writes stay under the user's home:
no admin, no prompts, no system PATH edits.

**Linux / macOS:**

```sh
curl -fsSLo ds-install.sh \
  https://github.com/a742987/disk-scanner/releases/latest/download/install.sh
sh ds-install.sh
```

**Windows (PowerShell 5.1+):**

```powershell
Invoke-WebRequest -Uri "https://github.com/a742987/disk-scanner/releases/latest/download/install.ps1" `
  -OutFile "$env:TEMP\ds-install.ps1"
& "$env:TEMP\ds-install.ps1"
```

### Alternative: manual download (version-free asset names)

Every release publishes stable aliases — no tag parsing required:

```
disk-scanner-latest_windows_amd64.exe   # + windows_arm64, linux_{amd64,arm64}, darwin_{amd64,arm64}
agent-manifest.json                     # version + url + sha256 for every asset and the skill file
checksums_sha256.txt
```

Base URL: `https://github.com/a742987/disk-scanner/releases/latest/download/`.
Fetch the manifest, verify sha256, place the binary on your PATH
(`disk-scanner setup --print-bin-dir` prints the conventional user bin
directory), then continue with §3.

(Either OS: `go install github.com/a742987/disk-scanner/cmd/disk-scanner@latest` if a Go ≥ 1.24 toolchain is present.)

Verify: `disk-scanner --version` prints `disk-scanner v<tag> (commit …)`.
If you built from this checkout instead, it prints `dev` — fine.

## 3. Install the skill — `disk-scanner setup` (no download)

The everyday usage manual (`skills/disk-scanner/SKILL.md`: canonical
command, envelope interpretation, cleanup playbook, consent rules) is
**embedded in the binary**. `setup` installs the byte-identical copy that
matches the CLI contract you actually have — no second download, no version
drift, works offline:

```sh
disk-scanner setup                    # detects a Claude-Code-style harness
                                      # (CLAUDE_CONFIG_DIR, else ~/.claude)
                                      # → <skills>/disk-scanner/SKILL.md
disk-scanner setup --skill-dir DIR    # any other harness: writes DIR/disk-scanner/SKILL.md
disk-scanner setup --agent none       # skip the skill (scan-only host)
```

`setup` is idempotent (re-running reports "already current"), never
elevates, never touches PATH or the scanned trees, and never prompts —
safe in headless agent sessions. In Claude Code the skill becomes available
as `/disk-scanner` in a new session or after a skill reload.

### Completion checklist — one machine-readable command

```sh
disk-scanner setup --check --json
```

Exit code `0` and `"all_ok": true` means the install is done. Fixed shape
(indent 2, this key order):

```json
{
  "schema_version": 1,
  "tool": "disk-scanner",
  "version": "dev",
  "all_ok": true,
  "checks": [
    { "name": "binary",   "status": "ok", "detail": "disk-scanner v… (commit …) at <path>" },
    { "name": "envelope", "status": "ok", "detail": "micro-scan … round-tripped through the v2 envelope" },
    { "name": "skill",    "status": "ok", "detail": "<path>/disk-scanner/SKILL.md" }
  ]
}
```

| Check | Proves | On `fail` |
|-------|--------|-----------|
| `binary` | the executable runs and reports its version | re-run a §2 installer |
| `envelope` | a real micro-scan round-trips through the v2 envelope (scanner → report → JSON) | file a bug with the `detail` text |
| `skill` | SKILL.md at the expected path matches this binary's embedded copy (else `outdated` / `not installed`) | run `disk-scanner setup`; use `--skill-dir DIR` when no harness was detected |

`status` is one of `ok` / `fail` / `skip` (only the skill skips, under
`--agent none`); `skip` counts toward `all_ok`.

**Fallback (air-gapped or custom harness):** the same file is a release
asset (`SKILL.md`, sha256 in `agent-manifest.json`) and lives in this repo
at `skills/disk-scanner/SKILL.md` — copy or download it wherever persistent
skills live, keeping the `name`/`description` frontmatter; that is how a
harness decides when to trigger it.

## 4. The one command you should run

```
disk-scanner <ROOT> --report - --timeout 5m --allow-non-admin
```

- `--report -` → the **v2 JSON envelope** on stdout. Whenever any output
  flag is `-`, the human console table is suppressed: stdout is pure
  payload.
- `--timeout 5m` → scan aborts after the duration; the envelope is still
  emitted, marked `complete: false`. Accepts Go durations: `30s`, `90s`,
  `10m`, `1h30m`.
- `--allow-non-admin` → never blocks waiting for elevation (Elevation
  policy below).

Stream rules:

- At most one of `--csv/--json/--access-log/--report` may be `-` (else exit 2).
- `-` needs no pre-existing directory; file paths do (pre-flight exit 2).
- `--json -` streams the legacy row array; `--report -` is the superset you
  want.
- Batch mode (multiple roots or `--out-dir`) ignores these flags — it
  writes `scan_report.json` into the result directory automatically.

## 5. The v2 envelope schema (contract)

`--report -` (and `scan_report.json`, as an array of these) emits exactly
these fields, in this order:

```json
{
  "schema_version": 2,
  "tool": "disk-scanner",
  "version": "1.1.0",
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
    "inaccessible": 0
  },
  "results": [
    {
      "bytes": 7000000,
      "human_size": "6.68 MB",
      "files": 2,
      "inaccessible_entries": 0,
      "path": "C:\\example\\data\\big"
    }
  ],
  "access_errors": [
    { "path": "C:\\example\\locked", "error": "[WinError 5] Access is denied" }
  ],
  "access_errors_total": 1,
  "access_errors_truncated": false
}
```

| Field | Contract |
|-------|----------|
| `complete` | `true` only if the whole tree was walked. On `timeout`/`interrupted`, `results` holds **only finalized folders** (bottom-up aggregation: a folder appears only when its entire subtree settled). Missing = unknown, not small. |
| `status` | `ok` \| `timeout` \| `interrupted` \| `failed` |
| `error` | present when `status != "ok"` |
| `threshold_bytes` | folders below it are absent by design; lower it before concluding "nothing is big" |
| `results[].*` | identical row schema to legacy CSV/JSON; sorted `bytes` desc, equal sizes tie-broken by path (case-insensitive) — **stable across runs, safe to diff** |
| `results[].files` | regular files in subtree; hard links counted once per entry (documented limitation) |
| `inaccessible` / `access_errors` | honest coverage of unreadable entries. `access_errors` caps at 100 — trust `access_errors_total`, check `access_errors_truncated` |
| `stats.dirs_seen` vs `dirs_scanned` | equal ⇒ everything discovered was walked; gap ⇒ cancellation |

Encoding: UTF-8, indent 2, no HTML escaping (unicode paths raw), no BOM.
Files carry no trailing newline; the stdout stream ends with `\n`.

## 6. Elevation policy (agents: read carefully)

- On Windows, full-drive scans need an elevated token to see system
  folders. **Never pass `--elevate` from an agent session** — UAC needs a
  human and would strand an invisible elevated child.
- The binary refuses anyway when the prompt cannot reach a human: no
  console session, or `DISK_SCANNER_NONINTERACTIVE=1` set. Then
  `--elevate` exits `3` with guidance instead of hanging.
- **Correct agent pattern:** run with `--allow-non-admin`, inspect
  `stats.inaccessible`; if it hides the answer, ask the user to relaunch
  your session elevated — do not work around it.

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

1. **Never delete anything because a scan "said it's big."** Present top
   candidates with sizes, explain what each path typically is, and ask the
   user before any removal.
2. State `complete: false` explicitly in your summary ("scanned part of the
   tree before the deadline; these are the largest confirmed folders").
3. Do not dump whole report files into chat when paths contain personal
   data; quote only the rows you discuss.
4. Access-error paths are the OS's, not yours to speculate about; report
   counts unless the user asks for names.
5. Safe-to-suggest first: package-manager caches, browser caches,
   installer leftovers, old downloads. Never propose deleting `Windows\`,
   `Program Files\`, or profile roots wholesale.

## 9. Quick reference

```
disk-scanner <ROOT...> [--min-size 1GB] [--top 100] [--report -] [--json -]
             [--timeout 5m] [--allow-non-admin] [--all-drives] [--out-dir DIR]
             [--include-root] [--verbose] [--elevate]

disk-scanner setup [--agent auto|claude|none] [--skill-dir DIR]
             [--check [--json]] [--print-bin-dir]
```

- Single root → console + optional direct outputs. Multiple roots (or
  `--out-dir`) → batch directory: per-root triad + `scan_summary.csv` +
  `scan_report.json`.
- `disk-scanner setup` — install the embedded skill; `setup --check --json`
  — verify the whole install in one machine-readable command (§3).
- `disk-scanner completion powershell|bash|zsh|fish --auto-install` — tab
  completion for human shells.
- The legacy compatibility layer (CSV/JSON file schemas, ordering) is
  frozen; the v2 envelope is additive and will not change it.
