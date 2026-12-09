#!/usr/bin/env python3
"""Minimal v1.2-era envelope parser (FR-19 reference consumer).

It must keep parsing every later envelope: unknown fields are ignored,
required legacy keys are checked, and a non-zero exit blocks a release.
"""
import json
import sys

STATUSES = {"ok", "timeout", "interrupted", "failed"}
STAT_KEYS = ("dirs_seen", "dirs_scanned", "files_seen", "inaccessible")
ROW_KEYS = ("bytes", "human_size", "files", "inaccessible_entries", "path")


def fail(msg):
    print("compat-python: FAIL: " + msg, file=sys.stderr)
    sys.exit(1)


def is_int(v):
    return isinstance(v, int) and not isinstance(v, bool)


def is_num(v):
    return isinstance(v, (int, float)) and not isinstance(v, bool)


def check(env, where):
    if not isinstance(env, dict):
        fail(f"{where}: envelope is not an object")
    if env.get("schema_version") != 2:
        fail(f"{where}: schema_version != 2")
    for key in ("tool", "version", "root"):
        if not isinstance(env.get(key), str):
            fail(f"{where}: {key} missing or not a string")
    if not is_int(env.get("threshold_bytes")) or not is_int(env.get("workers")):
        fail(f"{where}: threshold_bytes/workers must be integers")
    if not isinstance(env.get("complete"), bool):
        fail(f"{where}: complete is not a bool")
    if env.get("status") not in STATUSES:
        fail(f"{where}: bad status {env.get('status')!r}")
    if not is_num(env.get("elapsed_seconds")):
        fail(f"{where}: elapsed_seconds is not a number")
    stats = env.get("stats")
    if not isinstance(stats, dict):
        fail(f"{where}: stats is not an object")
    for key in STAT_KEYS:
        if not is_int(stats.get(key)):
            fail(f"{where}: stats.{key} is not an integer")
    rows = env.get("results")
    if not isinstance(rows, list):
        fail(f"{where}: results is not an array")
    for i, row in enumerate(rows):
        if not isinstance(row, dict):
            fail(f"{where}: results[{i}] is not an object")
        for key in ROW_KEYS:
            if key not in row:
                fail(f"{where}: results[{i}] missing legacy key {key!r}")
        if not is_int(row["bytes"]) or not is_int(row["files"]) or not is_int(row["inaccessible_entries"]):
            fail(f"{where}: results[{i}] numeric fields are not integers")
        for key in ("human_size", "path"):
            if not isinstance(row[key], str):
                fail(f"{where}: results[{i}].{key} is not a string")
    errs = env.get("access_errors")
    if not isinstance(errs, list):
        fail(f"{where}: access_errors is not an array")
    for i, err in enumerate(errs):
        if not isinstance(err, dict) or not isinstance(err.get("path"), str) or not isinstance(err.get("error"), str):
            fail(f"{where}: access_errors[{i}] must have string path/error")
    if not is_int(env.get("access_errors_total")) or not isinstance(env.get("access_errors_truncated"), bool):
        fail(f"{where}: access_errors_total/truncated missing or wrong type")
    if env.get("status") != "ok" and not isinstance(env.get("error"), str):
        fail(f"{where}: non-ok envelope must carry error text")


def main(paths):
    if not paths:
        fail("usage: parse.py ENVELOPE.json...")
    total = 0
    for path in paths:
        try:
            with open(path, encoding="utf-8-sig") as f:
                data = json.load(f)
        except Exception as exc:  # noqa: BLE001 - the CLI wants the reason
            fail(f"{path}: cannot parse JSON: {exc}")
        envs = data if isinstance(data, list) else [data]
        for i, env in enumerate(envs):
            check(env, f"{path}[{i}]")
        total += len(envs)
    print(f"compat-python: OK ({total} envelope(s) from {len(paths)} file(s))")


if __name__ == "__main__":
    main(sys.argv[1:])