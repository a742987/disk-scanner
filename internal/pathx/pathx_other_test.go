//go:build !windows

package pathx

import (
	"os"
	"testing"
)

func TestNormalizeUnix(t *testing.T) {
	cases := []struct{ in, want string }{
		{"/", "/"},
		{"/tmp/../etc", "/etc"},
		{"relative", func() string { wd, _ := os.Getwd(); return wd + "/relative" }()},
	}
	for _, c := range cases {
		if got := Normalize(c.in); got != c.want {
			t.Errorf("Normalize(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestJoinUnix(t *testing.T) {
	if got := Join("/", "tmp"); got != "/tmp" {
		t.Errorf("Join(/, tmp) = %q", got)
	}
	if got := Join("/a/b/", "c"); got != "/a/b/c" {
		t.Errorf("Join(/a/b/, c) = %q", got)
	}
}

func TestSymlinkSkippedEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	if err := os.WriteFile(tmp+"/real.txt", []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(tmp+"/real.txt", tmp+"/link.txt"); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}
	entries, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, e := range entries {
		if e.Name() != "link.txt" {
			continue
		}
		found = true
		if kind, _, _ := Kind(e); kind != KindSkip {
			t.Errorf("symlink classified as %v, want KindSkip", kind)
		}
	}
	if !found {
		t.Fatal("symlink entry missing")
	}
}
