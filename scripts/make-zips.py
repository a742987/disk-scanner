#!/usr/bin/env python3
"""Build the v1.4 release ZIP families from a prepared dist/ directory.

Offline packages (FR-15) contain the platform binaries, the matching
installer, the offline installer, SKILL.md, the BASE agent-manifest.json and
checksums_sha256.txt (generated before the ZIPs exist), plus a one-page
README. The compatibility corpus ZIP (FR-19) packages compat/ with a
generated manifest.

Usage: make-zips.py DIST VERSION
Environment: PYTHON not needed (this is the interpreter).
"""
import hashlib
import json
import os
import sys
import zipfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
FIXED_DATE = (1980, 1, 1, 0, 0, 0)  # deterministic ZIP timestamps
CORPUS_NAME = "disk-scanner-latest_compat_corpus.zip"
OFFLINE_FAMILIES = ("windows", "linux", "darwin")


def read(path):
    with open(path, "rb") as f:
        return f.read()


def sha256_bytes(data):
    return hashlib.sha256(data).hexdigest()


def add(z, name, data, executable=False):
    info = zipfile.ZipInfo(name, date_time=FIXED_DATE)
    info.compress_type = zipfile.ZIP_DEFLATED
    info.external_attr = (0o755 if executable else 0o644) << 16
    z.writestr(info, data)


def add_file(z, path, arcname, executable=False):
    add(z, arcname, read(path), executable=executable)


def offline_entries(family):
    ext = ".exe" if family == "windows" else ""
    entries = [
        (f"disk-scanner-latest_{family}_amd64{ext}", True),
        (f"disk-scanner-latest_{family}_arm64{ext}", True),
    ]
    if family == "windows":
        entries += [
            ("install.ps1", False),
            ("install-offline.ps1", False),
            ("scan-as-admin.bat", False),
        ]
    else:
        entries += [
            ("install.sh", False),
            ("install-offline.sh", False),
        ]
    entries += [
        ("SKILL.md", False),
        ("agent-manifest.json", False),
        ("checksums_sha256.txt", False),
    ]
    return entries


def offline_readme(family, version):
    command = r".\install-offline.ps1" if family == "windows" else "sh install-offline.sh"
    return f"""disk-scanner {version} - offline package ({family})

No network is used by this package.

1. Unzip anywhere writable.
2. Run:  {command}

The offline installer verifies the local binary against
checksums_sha256.txt, installs it under your user bin directory, runs
`disk-scanner setup`, and finishes with `setup --check --json` (all_ok).
No admin rights, no prompts, no system PATH edits.

Trusted source: github.com/a742987/disk-scanner releases only. sha256
covers transfer/mirror integrity, not repository provenance.
""".encode("utf-8")


def build_offline(dist, family, version):
    name = f"disk-scanner-latest_offline_{family}.zip"
    out = os.path.join(dist, name)
    with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as z:
        for arcname, executable in offline_entries(family):
            src = os.path.join(dist, arcname)
            if not os.path.isfile(src):
                raise SystemExit(f"make-zips: missing base file for offline zip: {src}")
            add_file(z, src, arcname, executable)
        add(z, "OFFLINE-README.txt", offline_readme(family, version))
    print(f"make-zips: {name} ({os.path.getsize(out)} bytes)")


def build_corpus(dist, version):
    out = os.path.join(dist, CORPUS_NAME)
    compat = os.path.join(ROOT, "compat")
    files = {}
    with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as z:
        def pack(path, arcname, executable=False):
            data = read(path)
            add(z, arcname, data, executable)
            files[arcname] = {"sha256": sha256_bytes(data), "size_bytes": len(data)}

        for name in ("parse.py", "parse.js", "run.sh", "README.md"):
            path = os.path.join(compat, name)
            if os.path.isfile(path):
                pack(path, f"compat/{name}", executable=name.endswith(".sh") or name.endswith(".py"))
        golden = os.path.join(compat, "golden")
        for name in sorted(os.listdir(golden)):
            if name.endswith(".json"):
                pack(os.path.join(golden, name), f"compat/golden/{name}")
        manifest = {
            "schema_version": 1,
            "tool": "disk-scanner",
            "version": version,
            "description": "FR-19 reference consumer corpus: historical envelope goldens "
                           "and the minimal v1.2-era parsers (Python + Node).",
            "files": files,
        }
        add(z, "compat/CORPUS-MANIFEST.json",
            (json.dumps(manifest, indent=2) + "\n").encode("utf-8"))
    print(f"make-zips: {CORPUS_NAME} ({os.path.getsize(out)} bytes)")


def main():
    if len(sys.argv) != 3:
        raise SystemExit("usage: make-zips.py DIST VERSION")
    dist, version = sys.argv[1], sys.argv[2]
    for required in ("agent-manifest.json", "checksums_sha256.txt"):
        if not os.path.isfile(os.path.join(dist, required)):
            raise SystemExit(
                f"make-zips: {required} missing; generate the BASE manifest first "
                "(INCLUDE_OFFLINE=0)"
            )
    for family in OFFLINE_FAMILIES:
        build_offline(dist, family, version)
    build_corpus(dist, version)


if __name__ == "__main__":
    main()