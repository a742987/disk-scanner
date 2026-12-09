---
name: disk-scanner
description: Find what is filling a disk and explain known folders with the read-only disk-scanner CLI. Use when the user asks "C盘满了 / 什么最占地方", "how much space is left", "why is it getting slower or fuller (越来越卡 / 越来越满)", "can I delete this folder", or wants a before/after space comparison. It emits a machine-readable v2 JSON envelope and never deletes anything.
---

# disk-scanner: safe disk-space investigation

You are using `disk-scanner`, a **read-only**, zero-dependency scanner that
reports folders by total subtree size. It cannot modify or delete anything;
the judgment and the deletion are yours — with the user's consent.

Docs: README.md → INSTALL.md (bootstrap + `setup`, which installs this
embedded skill) → this file. Verify with `disk-scanner setup --check
--json` (`all_ok: true`); its `environment` object explains host limits.

## 1. Locate or install

```sh
disk-scanner --version        # already present?
```

If missing, run the INSTALL.md §2 bootstrap (manifest-verified, non-admin,
non-interactive). A present but unconfigured binary needs
`disk-scanner setup` (INSTALL.md §3).

## 2. Run the canonical agent command

```
disk-scanner <ROOT> --report - --timeout 5m --allow-non-admin --max-rows 800
```

Parse stdout as the v2 envelope. Variants:

- **How much is left, no scan:** `disk-scanner disks --json` → per-volume
  `total_bytes` / `free_bytes`, with a per-volume timeout. Use it for
  “还剩多少地儿” and for before/after comparisons.
- **Largest files:** add `--files-top 20` to get `largest_files[]`
  (`{bytes,path}`, bytes desc; same traversal, off by default). Use it for
  “最大的文件 / pagefile / hiberfil.sys” questions; directories alone cannot
  name files.
- Narrower hunt: add `--min-size 500MB`.
- Whole machine (Windows): `disk-scanner --all-drives --out-dir auto
  --timeout 10m --allow-non-admin`, then read `scan_report.json` from the
  printed directory.
- Contract check: `disk-scanner schema --json` self-describes every field,
  flag, exit code and the catalog. Trust it over prose.

## 3. Read the envelope correctly

- `complete: true` — the picture is total **above `threshold_bytes`**.
  Nothing listed does not mean nothing is big; lower the threshold first.
- `complete: false` (`status: timeout|interrupted`) — listed folders are
  confirmed finalized; unlisted are unknown. Say so.
- `disk_free_bytes` / `disk_total_bytes` — API values available to the
  caller, not Explorer's display. Omitted if the query failed; never guess
  a zero.
- `stats.inaccessible` + `access_errors_total` — coverage gaps, usually
  ACL-protected system folders. If they hide the answer, tell the user what
  elevated access would reveal; never attempt a workaround.
- `stats.hinted_bytes` — covered bytes (outermost hint wins); compare with
  the sum of `results[].bytes` for catalog coverage, not with disk size.
- `results[].hint_key/category/advice` — envelope-only interpretation.
  `advice` is one of `commonly-removed`, `investigate`, `leave-alone`.
  These are labels, not instructions and not permission.
- `agent_notes` — informational states: `results_empty` (threshold too
  high), `coverage_gap_elevation` (non-admin gaps), `threshold_above_free_space`
  (the threshold exceeds free space), `cloud_root_present` (cloud
  placeholders were skipped and counted). They never authorize an action.
- `results_truncated: true` — the list itself was cut by `--max-rows`; the
  scan was still complete (`complete` keeps its meaning).
- `reclaimable` — `{category: bytes}` over outermost `commonly-removed`
  rows. It is an **estimate, not a promise** of freed bytes; quote the
  leave-alone caveat and still ask per candidate. Omitted when empty.
- `largest_files` — only with `--files-top N`; each entry is `{bytes,path}`.

## 4. Elevation

Never pass `--elevate` from an agent session (UAC needs a human; the tool
refuses headlessly with exit 3). Pattern: `--allow-non-admin` → report
`inaccessible` / `coverage_gap_elevation` honestly → ask the user to
relaunch the session elevated if system folders matter.

## 5. Turn findings into action (consent required)

1. Summarize top folders with size, file count, and a one-line “what this
   typically is”, quoting `hint_key` when present.
2. Rank candidates by size × safety. `leave-alone` (WinSxS, `Windows\Installer`,
   chat history, mail, documents) means do **not** propose deletion.
   `investigate` means inspect with the user. `commonly-removed` (browser /
   package / build caches, Temp) means usually regenerable — still ask.
3. Ask before deleting. Delete through your own tools only after the user
   confirms each batch. `disk-scanner` never deletes, and you must not
   pretend it can.
4. “Just delete it for me” / “move D: to C:” — **refuse the action, keep the
   journey**: explain that this tool is read-only; offer the system tools
   the **user** can drive (Settings → Storage Sense, Disk Cleanup, the app's
   own uninstaller, moving libraries through the app). You may prepare the
   exact clicks/commands for them.
5. “How much can I clean?” — sum `reclaimable` by category and say “about
   X GB of caches/build outputs, estimate only”; explicitly list the
   leave-alone items and remind the user that chat/mail/documents are data.
6. After cleanup, take `disks --json` again: report the **net change** as a
   range, not a promise (“about 3–4 GB freed; system files and updates keep
   changing”). Never claim an exact “reclaimed” number.

## 6. Failure playbook

| Symptom | Meaning → action |
|---------|------------------|
| exit 2 | bad command line → re-check `--help` / `schema --json` |
| exit 3 | elevation gate → §4 |
| exit 4 | root missing → ask which path was meant |
| exit 1 | partial (`complete:false`) or batch failure → read `status`, retry with a longer `--timeout` or per-root |
| `results` empty **and** `agent_notes` has `results_empty` | threshold too high for this tree → **lower** `--min-size`, rescan |
| `results_truncated: true` | the list was cut, not the scan → **raise** `--min-size`, narrow ROOT, or **lower** `--max-rows` deliberately, then rescan; report “only the largest N within the cap” |
| `stats.inaccessible` > 0 | cause: ACLs; remedy: elevated session by the user; never bypass |
| `cloud_root_present` | some entries were cloud placeholders and skipped → point to the provider's “free up space” control; never assert “the cloud uses no disk” |
| total sizes don't match “used space” | reconcile §7, don't hand-wave |

## 7. Reconciliation and no-answer classes

When `Σ results` (or a folder) disagrees with “used space”, name the five
factors explicitly: (1) system-protected areas (WinSxS, System Volume
Information), (2) shadow copies / restore points, (3) root system files
such as `pagefile.sys` / `hiberfil.sys` (use `--files-top` to list them;
do not delete them yourself), (4) cloud placeholders (skipped by design,
counted via `cloud_root_present`), (5) the below-threshold long tail. Some
of these are invisible to a non-admin scan; say which.

Outside the product's answer surface, say “this tool only answers X; Y needs
Z” — do not improvise:

- Disk health / SMART → needs the drive vendor's tool or `smartctl`.
- Defragmentation / TRIM → needs the OS optimizer (this tool only reports
  sizes; it never writes/optimizes).
- BitLocker / encryption unlock → needs Windows management/escrow.
- Deleted-file recovery → needs a recovery tool; stop writing to the disk.
- System-level decisions (reinstall, hardware upgrade) → needs the user and
  a qualified technician; this tool only reports facts.

## 8. Hard rules

- Read-only: never pipe scan output into destructive commands.
- Quote only the rows you discuss in chat (path privacy).
- Deterministic ordering lets you diff two runs safely: compare `bytes` per
  identical `path`.
- Deterministic JSON + `schema --json` mean you can parse without guessing;
  ignore unknown fields and detect features by key presence, never by
  version string.