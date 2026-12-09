---
name: "disk-scanner"
description: "Find what is filling a disk and explain known folders with the read-only disk-scanner CLI. Use when the user asks \"C盘满了 / 什么最占地方\", \"how much space is left\", \"why is it getting slower or fuller (越来越卡 / 越来越满)\", \"can I delete this folder\", or wants a before/after space comparison. It emits a machine-readable v2 JSON envelope and never deletes anything."
metadata:
  short-description: "Find what is filling a disk and explain known folders with the read-only disk..."
---

# disk-scanner: safe disk-space investigation

`disk-scanner` is a **read-only**, zero-dependency scanner that reports
folders by total subtree size. It cannot modify or delete anything; judgment
and deletion are yours — with the user's consent.

Docs: README.md → INSTALL.md → this file. Verify with
`disk-scanner setup --check --json` (`all_ok: true`); its `environment`
object explains host limits.

## 1. Install or locate

```sh
disk-scanner --version
```

If missing, run the INSTALL.md §2 bootstrap (manifest-verified, non-admin,
non-interactive); a present but unconfigured binary needs `disk-scanner
setup`. `setup --agent auto` renders and installs the skill into every
detected user-level harness (Claude/Codex/Cursor); other harnesses use
`--skill-dir DIR` or `disk-scanner skills emit --format
codex|cursor|agents-md|plain`.

## 2. Canonical agent command

```
disk-scanner <ROOT> --report - --timeout 5m --mode normal --max-rows 800
```

Parse stdout as the v2 envelope. Variants:

- **Free space, no scan:** `disk-scanner disks --json` → per-volume
  `total_bytes` / `free_bytes`, per-volume timeout. Use for “还剩多少地儿”
  and before/after comparisons.
- **Largest files:** add `--files-top 20` → `largest_files[]`
  (`{bytes,path}`, bytes desc; same traversal, off by default). Use for
  “最大的文件 / pagefile / hiberfil.sys”; directories cannot name files.
- Narrower hunt: add `--min-size 500MB`.
- Whole machine: `disk-scanner --all-drives --out-dir auto --timeout 10m
  --mode normal`, then read `scan_report.json` from the printed directory.
- Contract check: `disk-scanner schema --json` self-describes every field,
  flag, exit code and the catalog. Trust it over prose.

## 3. Read the envelope correctly

- `complete: true` — the picture is total **above `threshold_bytes`**.
  Nothing listed does not mean nothing is big; lower the threshold first.
- `complete: false` (`status: timeout|interrupted`) — listed folders are
  finalized; unlisted are unknown. Say so.
- `disk_free_bytes` / `disk_total_bytes` — API values available to the
  caller, not Explorer's display; omitted if the query failed. Never guess
  a zero.
- `stats.inaccessible` + `access_errors_total` — coverage gaps, usually
  ACL-protected system folders. If they hide the answer, say what elevated
  access would reveal; never work around it.
- `stats.hinted_bytes` — covered bytes (outermost hint wins); compare with
  the sum of `results[].bytes`, not with disk size.
- `results[].hint_key/category/advice` — envelope-only interpretation.
  `advice` is `commonly-removed`, `investigate` or `leave-alone`; labels,
  not instructions and not permission.
- `agent_notes` — `results_empty` (threshold too high),
  `coverage_gap_elevation` (non-admin gaps), `threshold_above_free_space`,
  `cloud_root_present` (cloud placeholders skipped and counted). They never
  authorize an action.
- `results_truncated: true` — the list was cut by `--max-rows`; the scan was
  still complete.
- `reclaimable` — `{category: bytes}` over outermost `commonly-removed`
  rows. An **estimate, not a promise**; quote the leave-alone caveat and
  still ask per candidate. Omitted when empty.
- `largest_files` — only with `--files-top N`; entries are `{bytes,path}`.

## 4. Permission modes

- `--mode normal` (recommended for unattended work): no elevation request;
  uses the current token (an already-elevated session stays elevated).
  Report `inaccessible` / `coverage_gap_elevation` honestly.
- `--mode elevated`: UAC prompt; use only when the user is present and
  agrees. The tool waits for the elevated child and relays `--report -` to
  stdout; headless or declined UAC exits 3.
- Never pass the legacy `--elevate` from an agent: it exits immediately and
  does not relay the child's output.

If system folders hide the answer and the user is absent, say what an
elevated session would reveal; never attempt a bypass.

## 5. Turn findings into action (consent required)

1. Summarize top folders with size, file count, and a one-line “what this
   typically is”, quoting `hint_key` when present.
2. Rank by size × safety. `leave-alone` (WinSxS, `Windows\Installer`, chat
   history, mail, documents) means do **not** propose deletion.
   `investigate` means inspect with the user. `commonly-removed` (browser /
   package / build caches, Temp) means usually regenerable — still ask.
3. Ask before deleting. Delete through your own tools only after the user
   confirms each batch. `disk-scanner` never deletes; never pretend it can.
4. “Just delete it for me” / “move D: to C:” — **refuse the action, keep the
   journey**: the tool is read-only; offer system tools the **user** can
   drive (Storage Sense, Disk Cleanup, the app's uninstaller, moving
   libraries through the app). You may prepare exact clicks/commands.
5. “How much can I clean?” — sum `reclaimable` by category: “about X GB of
   caches/build outputs, estimate only”; list leave-alone items and remind
   the user that chat/mail/documents are data.
6. After cleanup, take `disks --json` again and report the **net change** as
   a range (“about 3–4 GB freed; system files keep changing”), never an
   exact “reclaimed” number.

## 6. Failure playbook

| Symptom | Meaning → action |
|---------|------------------|
| exit 2 | bad command line → re-check `--help` / `schema --json` |
| exit 3 | permission gate → §4 |
| exit 4 | root missing → ask which path was meant |
| exit 1 | partial (`complete:false`) or batch failure → read `status`, retry with a longer `--timeout` or per-root |
| `results` empty **and** `agent_notes` has `results_empty` | threshold too high → **lower** `--min-size`, rescan |
| `results_truncated: true` | the list was cut, not the scan → **raise** `--min-size`, narrow ROOT, or deliberately lower `--max-rows`, then rescan; report “only the largest N within the cap” |
| `stats.inaccessible` > 0 | ACLs; the user may run an elevated session; never bypass |
| `cloud_root_present` | cloud placeholders were skipped → point to the provider's “free up space” control; never assert “the cloud uses no disk” |
| sizes don't match “used space” | reconcile §7 |

## 7. Reconciliation and no-answer classes

When `Σ results` (or a folder) disagrees with “used space”, name five
factors: (1) system-protected areas (WinSxS, System Volume Information),
(2) shadow copies / restore points, (3) root system files such as
`pagefile.sys` / `hiberfil.sys` (use `--files-top`; do not delete them
yourself), (4) cloud placeholders (skipped; `cloud_root_present`), (5) the
below-threshold long tail. Some are invisible to a non-admin scan; say which.

Outside the answer surface, say “this tool only answers X; Y needs Z”:

- Disk health / SMART → the drive vendor's tool or `smartctl`.
- Defragmentation / TRIM → the OS optimizer (this tool only reports sizes).
- BitLocker / encryption unlock → Windows management/escrow.
- Deleted-file recovery → a recovery tool; stop writing to the disk.
- reinstall / hardware upgrade → the user and a qualified technician; this
  tool only reports facts.

## 8. Hard rules

- Read-only: never pipe scan output into destructive commands.
- Quote only the rows you discuss in chat (path privacy).
- Deterministic ordering lets you diff two runs: compare `bytes` per
  identical `path`.
- `schema --json` + deterministic JSON mean you can parse without guessing;
  ignore unknown fields, detect features by key presence, never by version.
