#!/usr/bin/env python3
"""Generate the INSTALL.md machine-contract tables from `schema --json` (R-20).

The block between the BEGIN/END markers is generated; never hand-edit it.
Usage:
    python3 scripts/gen-docs.py           # rewrite INSTALL.md
    python3 scripts/gen-docs.py --check   # fail if the block is stale
"""
import json
import os
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
START = "<!-- BEGIN GENERATED: machine-contract (run scripts/gen-docs.py; do not edit) -->"
END = "<!-- END GENERATED: machine-contract -->"
INSTALL = os.path.join(ROOT, "INSTALL.md")


def load_schema():
    try:
        out = subprocess.check_output(
            ["go", "run", "./cmd/disk-scanner", "schema", "--json"],
            cwd=ROOT,
            stderr=subprocess.PIPE,
        )
    except subprocess.CalledProcessError as exc:
        sys.stderr.write(exc.stderr.decode("utf-8", "replace"))
        raise SystemExit("gen-docs: schema --json failed")
    return json.loads(out.decode("utf-8"))


def escape_cell(text):
    return str(text).replace("|", "\\|").replace("\n", " ")


def table(fields):
    lines = ["| # | Field | Type | Condition |", "|---:|---|---|---|"]
    for f in fields:
        lines.append(
            f"| {f['order']} | `{f['name']}` | `{escape_cell(f['type'])}` | {escape_cell(f['condition'])} |"
        )
    return "\n".join(lines)


def render(doc):
    env = doc["envelope"]
    parts = [
        "#### Envelope top-level fields",
        table(env["fields"]),
        "#### `stats` fields",
        table(env["stats_fields"]),
        "#### Envelope-only `results[]` fields",
        table(env["row_diff"]),
    ]
    if env.get("largest_file_fields"):
        parts += ["#### `largest_files[]` fields", table(env["largest_file_fields"])]
    disks = doc["disks"]
    parts += ["#### `disks --json` top-level fields", table(disks["fields"])]
    parts += ["#### `disks --json` volume fields", table(disks["volume_fields"])]
    setup = doc["setup_check"]
    parts += ["#### `setup --check --json` top-level fields", table(setup["fields"])]
    parts += ["#### `setup --check --json` check entry fields", table(setup["check_fields"])]
    parts += ["#### `setup --check --json` environment fields", table(setup["environment_fields"])]
    skills = doc.get("skills_formats", {})
    if skills.get("formats"):
        rows = ["| Format | Kind | Target | Frontmatter |", "|---|---|---|---|"]
        for f in skills["formats"]:
            fm = ", ".join(f.get("frontmatter") or []) or "—"
            rows.append(
                f"| `{f['name']}` | `{escape_cell(f['kind'])}` | "
                f"`{escape_cell(f['target'])}` | {escape_cell(fm)} |"
            )
        parts += ["#### Skill formats (`skills emit`)", "\n".join(rows)]
    if skills.get("detection"):
        rows = ["| Harness | Env override | Home | Format |", "|---|---|---|---|"]
        for h in skills["detection"]:
            rows.append(
                f"| `{h['harness']}` | `{escape_cell(h['env'])}` | "
                f"`{escape_cell(h['home'])}` | `{h['format']}` |"
            )
        parts += ["#### Harness detection (`setup --agent auto`)", "\n".join(rows)]
    modes = doc.get("permission_modes", [])
    if modes:
        rows = ["| Mode | UAC | Admin | Requires interactive | Behavior |", "|---|---|---|---|---|"]
        for m in modes:
            rows.append(
                f"| `{m['name']}` | {'yes' if m['uac'] else 'no'} | "
                f"{'yes' if m['admin'] else 'no'} | "
                f"{'yes' if m['requires_interactive'] else 'no'} | "
                f"{escape_cell(m['description'])} |"
            )
        parts += ["#### Permission modes", "\n".join(rows)]
    return START + "\n\n" + "\n\n".join(parts) + "\n\n" + END


def replace_block(text, block, check):
    start = text.find(START)
    end = text.find(END)
    if start >= 0 and end >= 0:
        end += len(END)
        current = text[start:end]
        if check:
            if current != block:
                sys.stderr.write(
                    "gen-docs: INSTALL.md machine-contract block is stale; "
                    "run: python3 scripts/gen-docs.py\n"
                )
                sys.exit(1)
            return text
        return text[:start] + block + text[end:]

    if check:
        raise SystemExit("gen-docs: generated block markers not found in INSTALL.md")

    # One-time migration: replace the old handwritten field table.
    legacy = text.find("| Field | Contract |")
    notes = text.find("\nNotes:\n", legacy)
    if legacy < 0 or notes < 0:
        raise SystemExit("gen-docs: markers and legacy table not found in INSTALL.md")
    return text[:legacy] + block + "\n\n" + text[notes + 1 :]


def main():
    check = "--check" in sys.argv[1:]
    doc = load_schema()
    block = render(doc)
    with open(INSTALL, encoding="utf-8") as f:
        text = f.read()
    updated = replace_block(text, block, check)
    if not check and updated != text:
        with open(INSTALL, "w", encoding="utf-8", newline="\n") as f:
            f.write(updated)
        print("gen-docs: INSTALL.md machine-contract block updated")
    elif check:
        print("gen-docs: INSTALL.md machine-contract block is current")


if __name__ == "__main__":
    main()