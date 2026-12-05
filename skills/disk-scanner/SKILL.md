---
name: disk-scanner
description: Find which folders consume disk space on Windows/Linux/macOS using the read-only disk-scanner CLI. Use when asked to free up disk space, "what's filling up C:", find large folders/caches, or diagnose a nearly-full drive. Emits a machine-readable v2 JSON envelope; never deletes anything.
---

# disk-scanner: safe disk-space investigation

You are using `disk-scanner`, a **read-only**, zero-dependency scanner that
reports folders by total subtree size. It cannot modify or delete anything;
the judgment and the deletion are yours — with the user's consent.

Documentation funnel: **README.md** (overview, human+AI) → **INSTALL.md**
(AI install guide: bootstrap + `disk-scanner setup`, which installs *this
very skill* from the binary's embedded copy) → **this file** (everyday
usage manual). If you are reading this without having read INSTALL.md,
read it — and make sure this skill is properly installed per its §3
(`disk-scanner setup --check --json` → `all_ok: true` confirms it), so
future sessions get it automatically.

## 1. Locate or install the binary

```sh
disk-scanner --version        # already present?
```

If missing, run the one-shot bootstrap from INSTALL.md §2
(`install.sh` / `install.ps1` — checksum-verified, non-admin,
non-interactive; it ends with `setup --check --json` proving the install).
The skill pack is embedded in the binary, so a present-but-unconfigured
binary just needs `disk-scanner setup` (see INSTALL.md §3). Do not
`go install` from a scanned directory. On a developer Windows box it is
often already sitting next to the repo as `disk-scanner.exe` — prefer the
installed copy over rebuilding unless asked.

## 2. Run the canonical agent command

```
disk-scanner <ROOT> --report - --timeout 5m --allow-non-admin
```

Parse stdout as the v2 envelope. Variants:

- Narrower hunt: add `--min-size 500MB`.
- Whole machine (Windows): `disk-scanner --all-drives --out-dir auto
  --timeout 10m --allow-non-admin`, then read `scan_report.json` from the
  printed result directory (array of envelopes, one per drive).
- Quick console view for a human sitting with you: drop `--report -`,
  add `--top 15`.

## 3. Read the envelope correctly

- `complete: true` — the picture is total **above `threshold_bytes`**.
  Nothing listed does not mean nothing is big; lower the threshold first.
- `complete: false` (`status: timeout|interrupted`) — listed folders are
  confirmed finalized; unlisted are unknown. Say so in your summary.
- `stats.inaccessible` + `access_errors_total` — coverage gaps, usually
  ACL-protected system folders. If they hide the answer, tell the user
  what elevated access would reveal; never attempt to work around it.
- Paths in output are clean: no `\\?\` prefixes; on Windows they may
  contain 8.3 short names if the *input* had them — normalize inputs
  (`C:\Users\name`, not `ADMINI~1`).

## 4. Elevation

Never pass `--elevate` from an agent session (UAC needs a human; the tool
refuses headlessly with exit 3). Pattern: `--allow-non-admin` → report
Denied honestly → ask the user to relaunch the session elevated if system
folders matter for their question.

## 5. Turn findings into action (consent required)

1. Summarize top folders with human size, file count, and a one-line
   "what this typically is" (e.g. `AppData\Local\pip\Cache`, browser
   cache, `Downloads`, container/VM images).
2. Propose deletion candidates ranked by size × safety; explicitly exclude
   system roots (`Windows\`, `Program Files\`), profile roots, and anything
   the user did not discuss.
3. Ask before deleting. Delete through your own tools only after the user
   confirms each batch — disk-scanner will not, and you should not pretend
   it can.
4. After cleanup, offer a re-scan (`--report -` again) to show freed space.

## 6. Failure playbook

| Symptom | Meaning → action |
|---------|------------------|
| exit 2 | bad command line → re-check flags against `--help` |
| exit 3 | elevation gate → §4 |
| exit 4 | root does not exist → ask the user which path they meant |
| exit 1 | partial results or batch failure → read `complete`/`status`, retry with longer `--timeout` or per-root scan |
| empty `results` | threshold too high for that tree → lower `--min-size` |

## 7. Hard rules

- Read-only: never pipe scan output into destructive commands "for tidiness".
- Quote only the rows you discuss in chat (path privacy).
- Deterministic ordering lets you diff two runs (before/after cleanup)
  safely: compare `bytes` per identical `path` values.
