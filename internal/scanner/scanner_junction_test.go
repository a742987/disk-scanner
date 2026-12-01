//go:build windows

package scanner

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/a742987/disk-scanner/internal/pathx"
)

func mkJunction(t *testing.T, link, target string) {
	t.Helper()
	out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
	if err != nil {
		t.Skipf("mklink /J unavailable: %v: %s", err, out)
	}
}

// A junction back to an ancestor must not loop the walk, and a sibling
// junction must not double-count the subtree it points into.
func TestJunctionNoDoubleCountNoLoop(t *testing.T) {
	root := t.TempDir()
	a := root + `\a`
	if err := os.Mkdir(a, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a+`\f.bin`, make([]byte, 1000), 0o644); err != nil {
		t.Fatal(err)
	}
	mkJunction(t, root+`\j`, a)    // sibling alias of a
	mkJunction(t, a+`\back`, root) // junction to ancestor (loop bait)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	o, err := Run(ctx, root, Options{Workers: 4})
	if err != nil {
		t.Fatal(err)
	}
	if o.Stats.DirsSeen != 2 { // root + a only
		t.Errorf("dirs seen = %d, want 2", o.Stats.DirsSeen)
	}
	if containsResult(o, filepathClean(a)) {
		for _, r := range o.Results {
			if r.Path == filepathClean(a) && r.Bytes != 1000 {
				t.Errorf("a bytes = %d, want 1000 (junction j must not double-count)", r.Bytes)
			}
		}
	} else {
		t.Errorf("a missing from results: %v", o.Results)
	}
	if containsResult(o, filepathClean(root+`\j`)) {
		t.Error("junction j must never appear as a scanned folder")
	}
}

func filepathClean(p string) string { return pathx.Display(pathx.Normalize(p)) }

// Files under paths longer than MAX_PATH must be counted even when the
// system-wide LongPathsEnabled policy is off.
func TestLongPathScan(t *testing.T) {
	root := t.TempDir()
	normRoot := pathx.Normalize(root)
	seg := strings.Repeat("l", 120)
	l1 := pathx.Join(normRoot, seg+"1")
	l2 := pathx.Join(l1, seg+"2")
	l3 := pathx.Join(l2, seg+"3") // >260 chars total
	if err := os.MkdirAll(l3, 0o755); err != nil {
		t.Skipf("cannot create long test path: %v", err)
	}
	if err := os.WriteFile(pathx.Join(l3, "big.bin"), make([]byte, 4096), 0o644); err != nil {
		t.Fatalf("write under long path: %v", err)
	}

	o, err := Run(context.Background(), root, Options{Workers: 2, MinSize: 4000})
	if err != nil {
		t.Fatal(err)
	}
	want := filepathClean(l3)
	if !containsResult(o, want) {
		t.Fatalf("deep long-path folder missing from results: %v", o.Results)
	}
	if len(o.AccessErrors) != 0 {
		t.Errorf("unexpected access errors: %v", o.AccessErrors)
	}
	for _, ae := range o.AccessErrors {
		if strings.Contains(ae.Err, `\\?\`) || strings.Contains(ae.Path, `\\?\`) {
			t.Errorf("extended-length prefix leaked into output: %+v", ae)
		}
	}
}
