"""Measure which file a SQLite URI actually opens (sqlitepath URI probe).

The point: sqlite3.connect(path) treats the name as opaque bytes - '?' or '#' in a filename are
characters, not parameters - while a hand-built "file://" string without quoting splits at those very
characters (the reference app itself does that at cache_manager.py:108 for mode=ro). The quoted form
built here must land exactly on the file that the plain connect used.

Construction below mirrors internal/sqlitepath/path.go's contract on the Python side: absolutize with
os.path.abspath, switch backslashes to forward slashes, ensure a leading slash, then percent-encode
with urllib.parse.quote(safe="/:") and append ?_pragma=... . One JSON record per file: identity first.
"""

import json
import os
import sqlite3
import sys
import tempfile
import urllib.parse

MARKER_TABLE = "probe_marker"
# Windows forbids '?' in a file name, so the question-mark row belongs to POSIX only; '#' and '%' are
# legal on both and are the interesting ones for a URI anyway.
NAMES = [
    "plain.db",
    "hash#tag.db",
    "percent%20sign.db",
    "sp ace.db",
    "unicode-un\u00efc\u00f8de.db",
    "emoji-\U0001f600.db",
]
if os.name != "nt":
    NAMES.insert(1, "cache?one#x.db")


def emit(record):
    print(json.dumps(record, sort_keys=True))


def uri_for(absolute_path, pragma):
    slash = absolute_path.replace("\\", "/")
    if not slash.startswith("/"):
        # Windows drive root -> the form SQLite accepts on nt (file:/D:/...).
        quoted = "/" + urllib.parse.quote(slash, safe="/:")
    else:
        quoted = urllib.parse.quote(slash, safe="/")
    return "file:///" + quoted.lstrip("/") + "?_pragma=" + urllib.parse.quote(pragma, safe="()"), quoted


def main():
    emit({
        "kind": "identity",
        "implementation": sys.implementation.name,
        "version": ".".join(str(p) for p in sys.version_info[:3]),
        "os_name": os.name,
        "sys_platform": sys.platform,
        "sqlite_version": sqlite3.sqlite_version,
    })

    root = tempfile.mkdtemp(prefix="gb-sqlitepath-")
    failures = 0
    for name in NAMES:
        path = os.path.join(root, name)
        with sqlite3.connect(path) as conn:
            conn.execute(f"CREATE TABLE {MARKER_TABLE} (k TEXT PRIMARY KEY, v TEXT)")
            conn.execute(f"INSERT INTO {MARKER_TABLE} VALUES (?, ?)", (name, name))
            conn.commit()

        dsn, quoted = uri_for(os.path.abspath(path), "busy_timeout(5000)")
        row_via_uri = None
        try:
            with sqlite3.connect(dsn, uri=True) as conn:
                row_via_uri = conn.execute(f"SELECT v FROM {MARKER_TABLE}").fetchone()
        except Exception as exc:  # noqa: BLE001 - the record says which error, not the traceback
            failures += 1
            emit({"kind": "uri_open", "name": name, "dsn": dsn, "error": repr(exc)})
            continue

        naive = "file:///" + os.path.abspath(path).replace("\\", "/").lstrip("/") + "?mode=ro"
        naive_row = None
        naive_error = None
        try:
            with sqlite3.connect(naive, uri=True) as conn:
                naive_row = conn.execute(f"SELECT v FROM {MARKER_TABLE}").fetchone()
        except Exception as exc:  # noqa: BLE001
            naive_error = repr(exc)

        emit({
            "kind": "case",
            "name": name,
            "absolute": os.path.abspath(path),
            "quoted_path": quoted,
            "dsn": dsn,
            "uri_marker_read": row_via_uri is not None and row_via_uri[0] == name,
            "naive_unquoted_dsn": naive,
            "naive_marker_read": naive_row is not None and naive_row[0] == name,
            "naive_error": naive_error,
        })

    emit({"kind": "summary", "files": len(NAMES), "uri_open_failures": failures, "names": NAMES})


if __name__ == "__main__":
    main()
