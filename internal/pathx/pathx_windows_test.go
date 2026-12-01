//go:build windows

package pathx

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestNormalizeWindows(t *testing.T) {
	cases := []struct{ in, want string }{
		{`C:\`, `\\?\C:\`},
		{`C:\Users\me`, `\\?\C:\Users\me`},
		{`C:\Users\me\`, `\\?\C:\Users\me`},
		{`\\server\share\x`, `\\?\UNC\server\share\x`},
		{`\\?\C:\already`, `\\?\C:\already`},
		{`\\?\UNC\server\share`, `\\?\UNC\server\share`},
	}
	for _, c := range cases {
		if got := Normalize(c.in); got != c.want {
			t.Errorf("Normalize(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := Normalize("relative"); !strings.HasPrefix(got, `\\?\`) {
		t.Errorf("Normalize(relative) = %q, want extended-length prefix", got)
	}
}

func TestJoinWindows(t *testing.T) {
	cases := []struct{ parent, name, want string }{
		{`\\?\C:\`, `Users`, `\\?\C:\Users`},
		{`\\?\C:\a`, `b`, `\\?\C:\a\b`},
		{`\\?\UNC\server\share`, `x`, `\\?\UNC\server\share\x`},
	}
	for _, c := range cases {
		if got := Join(c.parent, c.name); got != c.want {
			t.Errorf("Join(%q, %q) = %q, want %q", c.parent, c.name, got, c.want)
		}
	}
}

func TestRoundTripWindows(t *testing.T) {
	cases := []struct{ in, want string }{
		{`C:\Windows`, `C:\Windows`},
		{`C:\Windows\`, `C:\Windows`},
		{`\\server\share\data`, `\\server\share\data`},
	}
	for _, c := range cases {
		if got := Display(Normalize(c.in)); got != c.want {
			t.Errorf("Display(Normalize(%q)) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestJunctionSkippedEndToEnd creates a real directory junction (mklink /J
// needs no admin) and proves Kind() refuses to treat it as a child dir.
func TestJunctionSkippedEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	target := tmp + `\real`
	link := tmp + `\junction`
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target+`\f.bin`, make([]byte, 1024), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
	if err != nil {
		t.Skipf("mklink /J unavailable: %v: %s", err, out)
	}

	entries, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]EntryKind{}
	for _, e := range entries {
		kind, _, _ := Kind(e)
		seen[e.Name()] = kind
	}
	if got := seen["junction"]; got != KindSkip {
		t.Errorf("junction classified as %v, want KindSkip", got)
	}
	if got := seen["real"]; got != KindDir {
		t.Errorf("real dir classified as %v, want KindDir", got)
	}
}
