// Package sqlitepath builds SQLite file URIs without interpreting filename
// characters such as '?' and '#' as DSN parameters.
package sqlitepath

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

func DSN(path string, pragmas ...string) (string, error) {
	if path == ":memory:" {
		q := url.Values{}
		for _, p := range pragmas {
			q.Add("_pragma", p)
		}
		return ":memory:?" + q.Encode(), nil
	}
	if !filepath.IsAbs(path) {
		if filepath.VolumeName(path) != "" || (os.PathSeparator == '\\' && (strings.HasPrefix(path, `\`) || strings.HasPrefix(path, "/"))) {
			var err error
			path, err = filepath.Abs(path)
			if err != nil {
				return "", err
			}
		} else {
			cwd, err := os.Getwd()
			if err != nil {
				return "", err
			}
			path = cwd + string(os.PathSeparator) + path
		}
	}
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	u := url.URL{Scheme: "file", Path: path}
	q := url.Values{}
	for _, p := range pragmas {
		q.Add("_pragma", p)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}
