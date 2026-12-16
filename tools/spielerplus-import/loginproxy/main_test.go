package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// TestCaptureFilePath_StaysWithinCaptureDir is a regression test for a
// CodeQL finding ("Uncontrolled data used in path expression"): the
// request's method, URL path, and query string are all attacker-
// influenced, and filepath.Join's implicit Clean resolves ".." lexically
// with no awareness of captureDir's own boundary - a sufficiently deep
// ".." in any of them could otherwise make capture() write outside
// captureDir entirely.
func TestCaptureFilePath_StaysWithinCaptureDir(t *testing.T) {
	const captureDir = "/secrets/capture" // matches the real default; deliberately shallow

	cases := []struct {
		name      string
		method    string
		urlPath   string
		rawQuery  string
		wantInDir bool
	}{
		{"normal GET", "GET", "/team", "", true},
		{"normal GET with query", "GET", "/events", "offset=5", true},
		{"traversal in URL path", "GET", "/../../../../../../../../etc/passwd", "", true},
		{"traversal in query", "GET", "/events", "x=../../../../../../../../etc/passwd", true},
		// The actual finding: before captureFileName sanitized method, a
		// method token with enough ".." made the joined path resolve
		// outside captureDir - contained must still be true (the ".."
		// characters are stripped, not left to escape).
		{"traversal in method", "GET/../../../../../../../../tmp/pwn", "/team", "", true},
		{"empty method", "", "/team", "", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			file, contained := captureFilePath(captureDir, 1, tc.method, 200, tc.urlPath, tc.rawQuery, ".html")
			if contained != tc.wantInDir {
				t.Fatalf("captureFilePath(%+v) contained = %v, want %v (file = %q)", tc, contained, tc.wantInDir, file)
			}
			if !contained {
				return
			}
			if !strings.HasPrefix(file, captureDir+"/") {
				t.Errorf("file = %q, want a path under %q", file, captureDir)
			}
			// file's basename may still contain literal ".." characters
			// (e.g. "..etc_passwd.html") - harmless on its own, since the
			// "/" that would have made it a path separator was already
			// replaced with "_"; what matters, and what's asserted above
			// via wantInDir/HasPrefix, is that the result resolves inside
			// captureDir, not that every dot is gone.
			if strings.Contains(filepath.Dir(file), "..") {
				t.Errorf("file = %q, want no \"..\" path segment in its directory portion", file)
			}
		})
	}
}

// TestCaptureFilePath_DetectsEscape proves the containment check in
// captureFilePath is a real guarantee and not vacuously true - i.e. that
// joining captureDir with an *unsanitized* attacker-controlled method
// (the exact pre-fix behavior) really can resolve outside captureDir, so
// there was something for the fix to actually prevent.
func TestCaptureFilePath_DetectsEscape(t *testing.T) {
	const captureDir = "/secrets/capture"
	unsanitizedMethod := "GET/../../../../../../../../tmp/pwn"
	name := fmt.Sprintf("%04d_%s_%d_%s%s", 1, unsanitizedMethod, 200, "team", ".html")
	file := filepath.Join(captureDir, name)
	rel, err := filepath.Rel(captureDir, file)
	escaped := err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator))
	if !escaped {
		t.Fatalf("expected an unsanitized method to escape captureDir, got file = %q (rel = %q)", file, rel)
	}
}
