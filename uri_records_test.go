// The measured records are what these tests ask. They replay what CPython's sqlite3 said about opening
// the files these DSNs point at: on both kinds of host, a quoted URI landed exactly on the file the
// plain connect had written its marker into, while the unquoted spelling (the form the reference app
// itself uses at src/github_backup/cache/cache_manager.py:108) lost '#' to the fragment boundary and
// decoded a literal "%20" in a name as a space - the two ways a hand-built URI picks the wrong file.
// What a test here checks against those records is the part that transfers between machines: the escaped
// spelling of each name component (byte for byte against what CPython produced), and the decoded path
// still being the filesystem path this host handed to DSN.
package sqlitepath

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const (
	recordOnNt    = "evidence/gb_probe_sqlitepath_app_py311.txt" // CPython 3.11.9 on Windows, os.name=nt
	recordOnPosix = "evidence/gb_probe_sqlitepath_sys_py312.txt" // CPython 3.12.3 in WSL, os.name=posix
)

type probeIdentity struct {
	osName    string
	version   string
	sqliteVer string
}

type probeCase struct {
	name            string
	quotedPath      string
	dsn             string
	uriMarkerRead   bool
	naiveMarkerRead bool
	naiveError      string
}

type probeFile struct {
	identity probeIdentity
	cases    []probeCase
	summary  struct {
		files           int
		uriOpenFailures int
		names           []string
	}
}

func openRecord(t *testing.T, path string) probeFile {
	t.Helper()

	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("open %s: %v (this record is what the extracted rule was measured from; regenerate it "+
			"with evidence/gb-probe-sqlitepath.py on the interpreter named beside it)", path, err)
	}

	var file probeFile
	line := 0
	for _, raw := range strings.Split(string(text), "\n") {
		line++
		if strings.TrimSpace(raw) == "" {
			continue
		}
		var row map[string]any
		if err := json.Unmarshal([]byte(raw), &row); err != nil {
			t.Fatalf("%s line %d is not JSON (%v): %.80s", path, line, err, raw)
		}
		str := func(value any) string {
			text, ok := value.(string)
			if !ok {
				return ""
			}
			return text
		}
		boolean := func(value any) bool {
			flag, ok := value.(bool)
			return ok && flag
		}
		switch str(row["kind"]) {
		case "identity":
			file.identity = probeIdentity{osName: str(row["os_name"]), version: str(row["version"]), sqliteVer: str(row["sqlite_version"])}
		case "case":
			file.cases = append(file.cases, probeCase{
				name:            str(row["name"]),
				quotedPath:      str(row["quoted_path"]),
				dsn:             str(row["dsn"]),
				uriMarkerRead:   boolean(row["uri_marker_read"]),
				naiveMarkerRead: boolean(row["naive_marker_read"]),
				naiveError:      str(row["naive_error"]),
			})
		case "summary":
			files, ok := row["files"].(float64)
			if !ok {
				t.Fatalf("%s line %d: summary has no files count", path, line)
			}
			failures, ok := row["uri_open_failures"].(float64)
			if !ok {
				t.Fatalf("%s line %d: summary has no uri_open_failures count", path, line)
			}
			file.summary.files = int(files)
			file.summary.uriOpenFailures = int(failures)
			names, ok := row["names"].([]any)
			if !ok {
				t.Fatalf("%s line %d: summary has no names list", path, line)
			}
			for _, name := range names {
				file.summary.names = append(file.summary.names, name.(string))
			}
		}
	}
	if file.identity.osName == "" || len(file.cases) == 0 || file.summary.files == 0 {
		t.Fatalf("%s does not hold identity/case/summary lines (cases=%d)", path, len(file.cases))
	}
	if len(file.cases) != file.summary.files {
		t.Fatalf("%s carries %d case rows but its summary says %d files", path, len(file.cases), file.summary.files)
	}
	for i := range file.cases {
		if file.cases[i].name != file.summary.names[i] {
			t.Fatalf("%s: summary names case %d as %q, the case row says %q", path, i,
				file.summary.names[i], file.cases[i].name)
		}
	}
	return file
}

// TestNamesFromTheRecordsOpenThroughThisConstructionHere replays the recorded name list against this
// package on the host running it: every DSN must decode back to exactly the filesystem path handed in
// (with the leading slash and forward slashes the record's quoted_path uses), keep '#' out of the
// fragment position, put the pragma parameter into the query, and spell each name component byte for
// byte the way CPython spelled it in the record. Escapes need not agree on reserved characters that
// SQLite accepts either way; the names here cover exactly the ones that split a URI if left raw.
func TestNamesFromTheRecordsOpenThroughThisConstructionHere(t *testing.T) {
	path := recordOnPosix
	wantOS := "posix"
	if runtime.GOOS == "windows" {
		path = recordOnNt
		wantOS = "nt"
	}
	record := openRecord(t, path)
	if record.identity.osName != wantOS {
		t.Fatalf("%s was read as the %s half but says os_name=%s", path, wantOS, record.identity.osName)
	}

	root := t.TempDir()
	for _, testCase := range record.cases {
		local := filepath.Join(root, testCase.name)
		dsn, err := DSN(local, "busy_timeout(5000)")
		if err != nil {
			t.Errorf("DSN(%s): %v", testCase.name, err)
			continue
		}
		parsed, err := url.Parse(dsn)
		if err != nil {
			t.Errorf("the URL this package built for %s does not parse (%v): %s", testCase.name, err, dsn)
			continue
		}
		absolute, err := filepath.Abs(local)
		if err != nil {
			t.Errorf("abs(%s): %v", testCase.name, err)
			continue
		}
		wantDecoded := filepath.ToSlash(absolute)
		if !strings.HasPrefix(wantDecoded, "/") {
			// Windows drive letters need the root slash the package adds; POSIX roots already have one.
			wantDecoded = "/" + wantDecoded
		}
		if parsed.Path != wantDecoded {
			t.Errorf("%s: decoded path=%s expected=%s (dsn=%s)", testCase.name, parsed.Path, wantDecoded, dsn)
		}
		if parsed.Fragment != "" {
			t.Errorf("%s: fragment=%q means an unescaped '#' moved out of the name (dsn=%s)",
				testCase.name, parsed.Fragment, dsn)
		}
		if got := parsed.Query().Get("_pragma"); got != "busy_timeout(5000)" {
			t.Errorf("%s: _pragma=%q (dsn=%s)", testCase.name, got, dsn)
		}

		// The leaf spelling compared against CPython's own. Both records were produced by
		// urllib.parse.quote with safe="/", and Go's encoder matches it on every character SQLite would
		// otherwise read as a delimiter - that equality is the contract; anything else may differ freely.
		wantLeaf := testCase.quotedPath[strings.LastIndex(testCase.quotedPath, "/")+1:]
		gotLeaf := dsn[strings.LastIndex(dsn, "/")+1 : strings.Index(dsn, "?_pragma")]
		if gotLeaf != wantLeaf {
			t.Errorf("%s: this package spelled the component %q, the reference spelled it %q",
				testCase.name, gotLeaf, wantLeaf)
		}
	}
}

// TestTheUnquotedSpellingBreaksOnTheSameNames reads the failure half straight out of the record: the
// naive form is exactly what cache_manager.py:108 writes ("file://" + path + "?mode=ro"), and here it
// lost the marker wherever the name carried '#' or '%' - a fragment boundary and a decoded escape.
// Names without those characters open either way, which is why the app never noticed.
func TestTheUnquotedSpellingBreaksOnTheSameNames(t *testing.T) {
	for _, path := range []string{recordOnNt, recordOnPosix} {
		record := openRecord(t, path)
		if record.summary.uriOpenFailures != 0 {
			t.Errorf("%s: its own quoted URIs failed to open %d of %d files - re-measure before trusting the rule",
				path, record.summary.uriOpenFailures, record.summary.files)
		}
		for _, testCase := range record.cases {
			if !testCase.uriMarkerRead {
				t.Errorf("%s (%s): the quoted URI did not reach the file the plain connect wrote (naive_error=%q)",
					testCase.name, path, testCase.naiveError)
			}
			special := strings.ContainsAny(testCase.name, "#%")
			switch {
			case special && testCase.naiveMarkerRead:
				t.Errorf("%s (%s): the unquoted spelling claims to have read the marker through a '#'/%% name; "+
					"that contradicts every earlier record - re-run evidence/gb-probe-sqlitepath.py",
					testCase.name, path)
			case special && !strings.Contains(testCase.naiveError, "no such table") &&
				!strings.Contains(testCase.naiveError, "unable to open"):
				t.Errorf("%s (%s): expected the naive form to fail at the fragment boundary or a decoded escape, "+
					"it said %q instead", testCase.name, path, testCase.naiveError)
			case !special && !testCase.naiveMarkerRead:
				t.Errorf("%s (%s): an ordinary name failed even the naive form - the probe or the host changed",
					testCase.name, path)
			}
		}
	}
}
