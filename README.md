# sqlitepath: SQLite file URIs where odd filename characters stay characters

One question, asked the way SQLite answers it: which file does a DSN open? A path passed to
`sqlite3.connect(path)` is opaque - '?' or '#' in a name are characters. A hand-built `"file://" + path`
is not - it splits at exactly those characters. This package builds the URI so the name survives:
absolute, forward slashes, leading slash, percent-encoded, with pragmas confined to the query.
`:memory:` keeps its bare form and takes its pragmas as `?_pragma=` parameters.

The application this exists for is [github_backup-go](https://github.com/hglasswater-boop/github_backup-go);
its `internal/jobs`, `internal/manifest`, `internal/remotecache`, `internal/settings` and
`internal/statecache` build their `modernc.org/sqlite` DSNs through `DSN`. Applying the pragmas is the
driver's job - this package's contract ends at the spelling.

## The measured records

Two interpreters were asked to open, by URI, files they themselves had created by plain path - names
carrying `#`, `%`, spaces, non-ASCII, an emoji, and on POSIX also `?` (illegal in a Windows name, so
that row lives only in the POSIX record):

| record | interpreter | what it proves |
| --- | --- | --- |
| `evidence/gb_probe_sqlitepath_app_py311.txt` | CPython 3.11.9 on Windows (sqlite 3.45.1) | 6/6: the quoted URI opened exactly the file whose marker was written; unquoted lost the row behind every `#` and `%`. |
| `evidence/gb_probe_sqlitepath_sys_py312.txt` | CPython 3.12.3 in WSL | 7/7, same including the `cache?one#x.db` row. |
| `gb-probe-sqlitepath.py` | both hosts | the script that produced them; re-running it is how these rules get checked when something moves. |

Two failure modes the unquoted spelling produces, read straight out of the records (`naive_*` rows, it
is the form the reference app itself writes at `src/github_backup/cache/cache_manager.py:108`):

| name | plain connect | unquoted `"file://…"` |
| --- | --- | --- |
| `hash#tag.db` | opens, marker there | reads a database named `hash` - "no such table" (the `#` began a fragment) |
| `percent%20sign.db` | opens, marker there | tries to open `percent sign.db` - the literal `%20` decoded as a space ("unable to open") |

`uri_records_test.go` replays the records against this package on whatever host runs it: every name in
a record must produce a DSN whose decoded path is exactly the filesystem path handed in, whose fragment
stays empty, and whose escaped name component matches CPython's own quoting byte for byte (both encoders
agree on everything SQLite would read as a delimiter - `%3F`/`%23`/`%25`/`%20`/UTF-8; that equality is
the contract, other spelling freedom does not matter). Verified by mutation: replacing the encoder with a
concatenation makes those same names fail with exactly the two failure modes above.

## Gates

CI runs ubuntu + windows (`go vet`, tests, `-race` where a C toolchain exists) because rooting is a
per-host question: Windows turns `\x` and drive-relative forms into rooted paths before anything gets
encoded. The extraction itself was also checked from this repo against Go on WSL2 (vet, tests twice,
`-race`): all clean, 2026-12-17.
