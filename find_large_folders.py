#!/usr/bin/env python3
r"""
Find large folders on a Windows drive with multiple worker threads.

Defaults are conservative:
  python find_large_folders.py

Useful examples:
  python find_large_folders.py --root C:\ --min-size 5GB --top 50
  python find_large_folders.py --root C:\Users --workers 32 --json large_dirs.json
"""

from __future__ import annotations

import argparse
import ctypes
import csv
import json
import os
import queue
import re
import stat
import sys
import threading
import time
from dataclasses import dataclass
from typing import Iterable


SIZE_UNITS = {
    "B": 1,
    "KB": 1024,
    "MB": 1024**2,
    "GB": 1024**3,
    "TB": 1024**4,
}

SIZE_PATTERN = re.compile(r"(\d+(?:\.\d+)?|\.\d+)([A-Z]+)?")


@dataclass
class FolderInfo:
    parent: str | None
    own_size: int = 0
    total_size: int = 0
    pending_children: int = 0
    scanned: bool = False
    completed: bool = False
    file_count: int = 0
    inaccessible_entries: int = 0


@dataclass(frozen=True)
class FolderResult:
    path: str
    bytes: int
    files: int
    inaccessible_entries: int


@dataclass(frozen=True)
class AccessError:
    path: str
    error: str


class FolderScanner:
    def __init__(
        self,
        root: str,
        min_size: int,
        workers: int,
        include_root: bool = False,
        verbose: bool = False,
    ) -> None:
        self.root = normalize_path(root)
        self.min_size = min_size
        self.workers = workers
        self.include_root = include_root
        self.verbose = verbose

        self._queue: queue.Queue[str | None] = queue.Queue()
        self._lock = threading.Lock()
        self._infos: dict[str, FolderInfo] = {self.root: FolderInfo(parent=None)}
        self._results: list[FolderResult] = []
        self._access_errors: list[AccessError] = []
        self._dirs_seen = 1
        self._dirs_scanned = 0
        self._files_seen = 0
        self._inaccessible = 0

    def run(self) -> list[FolderResult]:
        threads = [
            threading.Thread(target=self._worker, name=f"scanner-{i + 1}", daemon=True)
            for i in range(self.workers)
        ]

        for thread in threads:
            thread.start()

        self._queue.put(self.root)
        self._queue.join()

        for _ in threads:
            self._queue.put(None)
        for thread in threads:
            thread.join()

        return sorted(self._results, key=lambda item: item.bytes, reverse=True)

    @property
    def stats(self) -> dict[str, int]:
        with self._lock:
            return {
                "dirs_seen": self._dirs_seen,
                "dirs_scanned": self._dirs_scanned,
                "files_seen": self._files_seen,
                "inaccessible_entries": self._inaccessible,
            }

    @property
    def access_errors(self) -> list[AccessError]:
        with self._lock:
            return list(self._access_errors)

    def _worker(self) -> None:
        while True:
            path = self._queue.get()
            try:
                if path is None:
                    return
                self._scan_one(path)
            finally:
                self._queue.task_done()

    def _scan_one(self, path: str) -> None:
        own_size = 0
        file_count = 0
        inaccessible = 0
        access_errors: list[AccessError] = []
        child_dirs: list[str] = []

        try:
            with os.scandir(path) as entries:
                for entry in entries:
                    try:
                        if is_reparse_point(entry):
                            continue
                        if entry.is_dir(follow_symlinks=False):
                            child_dirs.append(child_key(path, entry.name))
                        elif entry.is_file(follow_symlinks=False):
                            own_size += entry.stat(follow_symlinks=False).st_size
                            file_count += 1
                    except OSError as exc:
                        inaccessible += 1
                        access_errors.append(
                            AccessError(display_path(entry.path), friendly_error(exc))
                        )
        except OSError as exc:
            inaccessible += 1
            access_errors.append(AccessError(display_path(path), friendly_error(exc)))

        with self._lock:
            info = self._infos[path]
            info.own_size = own_size
            info.total_size += own_size
            info.scanned = True
            info.file_count += file_count
            info.inaccessible_entries += inaccessible

            self._dirs_scanned += 1
            self._files_seen += file_count
            self._inaccessible += inaccessible
            self._access_errors.extend(access_errors)

            new_child_dirs = [child for child in child_dirs if child not in self._infos]
            info.pending_children += len(new_child_dirs)

            for child in new_child_dirs:
                self._infos[child] = FolderInfo(parent=path)
                self._dirs_seen += 1
                self._queue.put(child)

            if info.pending_children == 0:
                self._complete_locked(path)

            if self.verbose and self._dirs_scanned % 5000 == 0:
                print(
                    f"scanned={self._dirs_scanned:,} dirs, "
                    f"files={self._files_seen:,}, "
                    f"queued/seen={self._dirs_seen:,}",
                    file=sys.stderr,
                )

    def _complete_locked(self, path: str) -> None:
        while True:
            info = self._infos[path]
            if info.completed or not info.scanned or info.pending_children != 0:
                return

            info.completed = True
            if (self.include_root or path != self.root) and info.total_size >= self.min_size:
                self._results.append(
                    FolderResult(
                        path=display_path(path),
                        bytes=info.total_size,
                        files=info.file_count,
                        inaccessible_entries=info.inaccessible_entries,
                    )
                )

            parent_path = info.parent
            if parent_path is None:
                return

            parent = self._infos[parent_path]
            parent.total_size += info.total_size
            parent.file_count += info.file_count
            parent.inaccessible_entries += info.inaccessible_entries
            parent.pending_children -= 1

            if parent.scanned and parent.pending_children == 0:
                path = parent_path
            else:
                return


def normalize_path(path: str) -> str:
    # Extended-length prefix keeps filesystem calls working past MAX_PATH even
    # when the system-wide LongPathsEnabled policy is off.
    absolute = os.path.abspath(os.path.normpath(path))
    if os.name != "nt" or absolute.startswith("\\\\?\\"):
        return absolute
    if absolute.startswith("\\\\"):
        return "\\\\?\\UNC\\" + absolute[2:]
    return "\\\\?\\" + absolute


def display_path(path: str) -> str:
    if path.startswith("\\\\?\\UNC\\"):
        return "\\\\" + path[8:]
    if path.startswith("\\\\?\\"):
        return path[4:]
    return path


def child_key(parent: str, name: str) -> str:
    return parent.rstrip("\\") + "\\" + name


def friendly_error(exc: OSError) -> str:
    # OSError.__str__ renders exc.filename via repr(), doubling backslashes;
    # rebuild the message so the extended-length prefix never leaks into logs.
    filename = getattr(exc, "filename", None)
    if not filename:
        return str(exc)
    winerror = getattr(exc, "winerror", None)
    label = f"WinError {winerror}" if winerror is not None else f"Errno {exc.errno}"
    reason = exc.strerror or "unknown error"
    return f"[{label}] {reason}: '{display_path(filename)}'"


def is_admin() -> bool:
    if os.name != "nt":
        return os.geteuid() == 0 if hasattr(os, "geteuid") else True
    try:
        return bool(ctypes.windll.shell32.IsUserAnAdmin())
    except OSError:
        return False


def is_reparse_point(entry: os.DirEntry[str]) -> bool:
    try:
        info = entry.stat(follow_symlinks=False)
        if stat.S_ISLNK(info.st_mode):
            return True
        attrs = getattr(info, "st_file_attributes", 0)
        return bool(attrs & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400))
    except OSError:
        return False


def parse_size(value: str) -> int:
    text = value.strip().upper().replace(" ", "")
    if not text:
        raise argparse.ArgumentTypeError("size cannot be empty")

    match = SIZE_PATTERN.fullmatch(text)
    if match is None:
        raise argparse.ArgumentTypeError(f"invalid size: {value!r}")

    number, unit = match.group(1), match.group(2) or "B"
    if unit not in SIZE_UNITS:
        expected = ", ".join(SIZE_UNITS)
        raise argparse.ArgumentTypeError(f"invalid unit {unit!r}; use one of: {expected}")

    return int(float(number) * SIZE_UNITS[unit])


def human_size(num_bytes: int) -> str:
    size = float(num_bytes)
    for unit in ("B", "KB", "MB", "GB", "TB"):
        if size < 1024 or unit == "TB":
            if unit == "B":
                return f"{int(size)} B"
            return f"{size:.2f} {unit}"
        size /= 1024
    return f"{num_bytes} B"


def write_csv(path: str, rows: Iterable[FolderResult]) -> None:
    with open(path, "w", newline="", encoding="utf-8-sig") as handle:
        writer = csv.writer(handle)
        writer.writerow(["bytes", "human_size", "files", "inaccessible_entries", "path"])
        for row in rows:
            writer.writerow(
                [row.bytes, human_size(row.bytes), row.files, row.inaccessible_entries, row.path]
            )


def write_json(path: str, rows: Iterable[FolderResult]) -> None:
    with open(path, "w", encoding="utf-8") as handle:
        json.dump(
            [
                {
                    "bytes": row.bytes,
                    "human_size": human_size(row.bytes),
                    "files": row.files,
                    "inaccessible_entries": row.inaccessible_entries,
                    "path": row.path,
                }
                for row in rows
            ],
            handle,
            ensure_ascii=False,
            indent=2,
        )


def write_access_log(path: str, rows: Iterable[AccessError]) -> None:
    with open(path, "w", encoding="utf-8") as handle:
        for row in rows:
            handle.write(f"{row.path}\t{row.error}\n")


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        description="Use multiple threads to find large folders under a Windows path."
    )
    parser.add_argument("--root", default="C:\\", help="path to scan, default: C:\\")
    parser.add_argument(
        "--min-size",
        default=parse_size("1GB"),
        type=parse_size,
        help="minimum folder size, e.g. 500MB, 2GB, 1.5TB; default: 1GB",
    )
    parser.add_argument(
        "--workers",
        type=int,
        default=min(32, (os.cpu_count() or 4) * 4),
        help="number of worker threads, default: min(32, cpu_count * 4)",
    )
    parser.add_argument("--top", type=int, default=100, help="number of rows to print")
    parser.add_argument("--csv", help="optional CSV output path")
    parser.add_argument("--json", help="optional JSON output path")
    parser.add_argument(
        "--access-log",
        help="optional text file for paths that still cannot be read as administrator",
    )
    parser.add_argument(
        "--allow-non-admin",
        action="store_true",
        help="run without administrator rights; not recommended for full C: scans",
    )
    parser.add_argument(
        "--include-root",
        action="store_true",
        help="include the root folder itself when it matches --min-size",
    )
    parser.add_argument("--verbose", action="store_true", help="print progress to stderr")
    return parser


def main() -> int:
    args = build_parser().parse_args()

    if not args.allow_non_admin and not is_admin():
        print(
            "This script must be run from an elevated Administrator terminal. "
            "Reopen PowerShell as Administrator or pass --allow-non-admin.",
            file=sys.stderr,
        )
        return 2

    root = normalize_path(args.root)
    if not os.path.isdir(root):
        print(f"Root path does not exist or is not a directory: {args.root}", file=sys.stderr)
        return 2
    if args.workers < 1:
        print("--workers must be at least 1", file=sys.stderr)
        return 2

    for flag, target in (
        ("--csv", args.csv),
        ("--json", args.json),
        ("--access-log", args.access_log),
    ):
        if target and not os.path.isdir(os.path.dirname(os.path.abspath(target))):
            print(f"Output directory does not exist for {flag}: {target}", file=sys.stderr)
            return 2

    started = time.perf_counter()
    scanner = FolderScanner(
        root=root,
        min_size=args.min_size,
        workers=args.workers,
        include_root=args.include_root,
        verbose=args.verbose,
    )
    rows = scanner.run()
    elapsed = time.perf_counter() - started

    if args.csv:
        write_csv(args.csv, rows)
    if args.json:
        write_json(args.json, rows)
    access_errors = scanner.access_errors
    if args.access_log:
        write_access_log(args.access_log, access_errors)

    limited_rows = rows[: max(args.top, 0)]
    print(f"Large folders under {display_path(root)}")
    print(f"Threshold: {human_size(args.min_size)} | Workers: {args.workers}")
    print()
    print(f"{'Size':>12}  {'Files':>12}  {'Denied':>8}  Path")
    print("-" * 90)
    for row in limited_rows:
        print(
            f"{human_size(row.bytes):>12}  "
            f"{row.files:>12,}  "
            f"{row.inaccessible_entries:>8,}  "
            f"{row.path}"
        )

    stats = scanner.stats
    print()
    print(
        f"Done in {elapsed:.1f}s. "
        f"Scanned {stats['dirs_scanned']:,} folders, "
        f"{stats['files_seen']:,} files, "
        f"{stats['inaccessible_entries']:,} inaccessible entries."
    )
    if access_errors:
        print()
        print("Paths that still could not be read as administrator:")
        for item in access_errors[:20]:
            print(f"- {item.path}: {item.error}")
        if len(access_errors) > 20:
            print(f"... {len(access_errors) - 20:,} more")
    if args.csv:
        print(f"CSV written to: {args.csv}")
    if args.json:
        print(f"JSON written to: {args.json}")
    if args.access_log:
        print(f"Access log written to: {args.access_log}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
