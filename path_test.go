package sqlitepath

import (
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCurrentDriveRootedPath(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows rooted path convention")
	}
	directory := t.TempDir()
	t.Chdir(directory)
	dsn, err := DSN(`\cache.db`, "busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	want := "/" + filepath.ToSlash(filepath.VolumeName(directory)) + "/cache.db"
	if u.Path != want {
		t.Fatalf("rooted path=%s expected=%s", u.Path, want)
	}
}

func TestDSNEscapesLiteralQueryAndFragmentCharacters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache?one#x.db")
	dsn, err := DSN(path, "busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if u.Fragment != "" || u.Query().Get("_pragma") != "busy_timeout(5000)" || !strings.HasSuffix(u.Path, "cache?one#x.db") {
		t.Fatal(dsn)
	}
	if os.PathSeparator == '\\' && !strings.HasPrefix(u.Path, "/") {
		t.Fatal("drive URI missing root slash", dsn)
	}
}
