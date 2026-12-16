package main

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestState_Capture_WritesInsideDirRegardlessOfRequest is a regression
// test for a CodeQL finding ("Uncontrolled data used in path
// expression"): the request's method, URL path, and query string are all
// attacker-influenced. The fix removes all of them from the filesystem
// path entirely - the captured body's filename is just an internal
// counter plus a fixed extension - so there is nothing left for a
// malicious value to escape captureDir with, regardless of what it
// contains.
func TestState_Capture_WritesInsideDirRegardlessOfRequest(t *testing.T) {
	dir := t.TempDir()
	st := &state{captureDir: dir}

	cases := []struct {
		name    string
		method  string
		urlPath string
		query   string
	}{
		{"normal", http.MethodGet, "/team", ""},
		{"traversal in URL path", http.MethodGet, "/../../../../../../../../etc/passwd", ""},
		{"traversal in query", http.MethodGet, "/events", "x=../../../../../../../../etc/passwd"},
		// A method token is attacker-influenced (an HTTP client picks its
		// own request line) - deep enough ".." to escape dir if it were
		// ever used in a path expression, regardless of how many path
		// segments t.TempDir() itself happens to nest under.
		{"traversal in method", "GET" + strings.Repeat("/..", 30) + "/tmp/pwn", "/team", ""},
	}

	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := &http.Request{Method: tc.method, URL: &url.URL{Path: tc.urlPath, RawQuery: tc.query}}
			st.capture(req, 200, "text/html", []byte("body"))

			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatalf("ReadDir(%s) error = %v", dir, err)
			}
			for _, e := range entries {
				full := filepath.Join(dir, e.Name())
				rel, err := filepath.Rel(dir, full)
				if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
					t.Errorf("case %d (%s): capture escaped captureDir: %s", i, tc.name, full)
				}
			}
			if _, err := os.Stat("/tmp/pwn_200_team.html"); err == nil {
				os.Remove("/tmp/pwn_200_team.html")
				t.Errorf("case %d (%s): wrote outside captureDir entirely", i, tc.name)
			}
		})
	}
}

// TestCaptureIndexLine_IsSingleLine proves index.log can't be used to
// forge extra log lines via a newline smuggled in a header/query value -
// captureIndexLine's output must always be exactly one line.
func TestCaptureIndexLine_IsSingleLine(t *testing.T) {
	cases := []struct {
		name     string
		method   string
		status   int
		urlPath  string
		rawQuery string
	}{
		{"normal", "GET", 200, "/team", ""},
		{"normal with query", "GET", 200, "/events", "offset=5"},
		{"newline in path", "GET", 200, "/team\nFAKE\tLINE\t200\t/evil", ""},
		{"newline in query", "GET", 200, "/events", "x=1\nFAKE\tLINE"},
		{"newline in method", "GET\nFAKE", 200, "/team", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			line := captureIndexLine(1, tc.method, tc.status, tc.urlPath, tc.rawQuery)
			if strings.ContainsAny(line, "\n\r") {
				t.Errorf("captureIndexLine(%+v) = %q, contains a newline", tc, line)
			}
		})
	}
}

// TestState_Capture_WritesIndexLine confirms index.log actually records
// one readable line per capture, so the counter-only filename stays
// traceable back to the request that produced it.
func TestState_Capture_WritesIndexLine(t *testing.T) {
	dir := t.TempDir()
	st := &state{captureDir: dir}

	req := &http.Request{Method: http.MethodGet, URL: &url.URL{Path: "/team"}}
	st.capture(req, 200, "text/html", []byte("<html></html>"))

	data, err := os.ReadFile(filepath.Join(dir, "index.log"))
	if err != nil {
		t.Fatalf("read index.log: %v", err)
	}
	line := strings.TrimSpace(string(data))
	if !strings.Contains(line, "GET") || !strings.Contains(line, "team") || !strings.Contains(line, "200") {
		t.Errorf("index.log = %q, want it to mention GET, team, and 200", line)
	}

	if _, err := os.Stat(filepath.Join(dir, "0001.html")); err != nil {
		t.Errorf("expected 0001.html to exist: %v", err)
	}
}
