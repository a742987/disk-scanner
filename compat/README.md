# Compatibility corpus (FR-19)

This directory is packaged into `disk-scanner-latest_compat_corpus.zip` on
every release. It contains:

- `parse.py` / `parse.js` — minimal v1.2-era reference consumers. They
  ignore unknown fields, enforce the legacy required keys, and exit
  non-zero on failure. Both must keep reading every later envelope.
- `golden/` — historical envelope bytes (v1.1.0, v1.2.0).
- `run.sh` — CI/release gate that builds the current binary, emits a fresh
  single envelope and a batch `scan_report.json`, and feeds all of them
  (plus the goldens) through both parsers.
- `CORPUS-MANIFEST.json` — release version plus sha256/size for every file
  inside the ZIP.

Usage (from the repository root):

```sh
python3 compat/parse.py compat/golden/*.json current-envelope.json
node    compat/parse.js compat/golden/*.json current-envelope.json
bash    compat/run.sh
```

The corpus proves the additive-envelope discipline: a v1.2-era consumer
must parse a v1.4+ envelope without changes. A failure blocks the release.