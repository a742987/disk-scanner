package scanner

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// buildTree creates a fixture with deterministic sizes and returns root.
func buildTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	mk := func(rel string, size int) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk("big/a.bin", 3000)
	mk("big/sub/b.bin", 2000)
	mk("small/c.bin", 100)
	mk("deep/d1/d2/d3/e.bin", 700)
	if err := os.MkdirAll(filepath.Join(root, "emptysub"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func resultFor(t *testing.T, o *Outcome, rel string) Result {
	t.Helper()
	full := filepath.Clean(filepath.Join(filepath.FromSlash(rel)))
	for _, r := range o.Results {
		if r.Path == full {
			return r
		}
	}
	t.Fatalf("no result for %q, have: %v", full, o.Results)
	return Result{}
}

func TestScanAggregation(t *testing.T) {
	root := buildTree(t)
	o, err := Run(context.Background(), root, Options{Workers: 4})
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		path  string
		bytes int64
		files int64
	}{
		{"big", 5000, 2},
		{"big/sub", 2000, 1},
		{"small", 100, 1},
		{"deep", 700, 1},
		{"deep/d1", 700, 1},
		{"deep/d1/d2", 700, 1},
		{"deep/d1/d2/d3", 700, 1},
		{"emptysub", 0, 0},
	}
	if len(o.Results) != len(cases) {
		t.Fatalf("len(Results) = %d, want %d (%v)", len(o.Results), len(cases), o.Results)
	}
	for _, c := range cases {
		got := resultFor(t, o, filepath.Join(filepath.FromSlash(root), c.path))
		if got.Bytes != c.bytes || got.Files != c.files {
			t.Errorf("%s = {bytes:%d files:%d}, want {bytes:%d files:%d}",
				c.path, got.Bytes, got.Files, c.bytes, c.files)
		}
	}
	for i := 1; i < len(o.Results); i++ {
		if o.Results[i-1].Bytes < o.Results[i].Bytes {
			t.Fatalf("results not sorted descending at %d: %v", i, o.Results)
		}
	}
	if o.Results[0].Path == filepath.Clean(root) || containsResult(o, filepath.Clean(root)) {
		t.Error("root must be excluded by default")
	}
	if o.Stats.DirsSeen != 9 || o.Stats.DirsScanned != 9 {
		t.Errorf("stats dirs seen/scanned = %d/%d, want 9/9", o.Stats.DirsSeen, o.Stats.DirsScanned)
	}
	if o.Stats.FilesSeen != 4 {
		t.Errorf("stats files = %d, want 4", o.Stats.FilesSeen)
	}
	if o.Stats.Inaccessible != 0 || len(o.AccessErrors) != 0 {
		t.Errorf("unexpected inaccessible: %d %+v", o.Stats.Inaccessible, o.AccessErrors)
	}
	if o.Elapsed < 0 {
		t.Error("Elapsed must not be negative")
	}
	if o.Root != filepath.Clean(root) {
		t.Errorf("Root = %q, want %q", o.Root, filepath.Clean(root))
	}
}

func containsResult(o *Outcome, path string) bool {
	for _, r := range o.Results {
		if r.Path == path {
			return true
		}
	}
	return false
}

func TestMinSizeFilterAndIncludeRoot(t *testing.T) {
	root := buildTree(t)
	o, err := Run(context.Background(), root, Options{Workers: 2, MinSize: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Results) != 2 { // big 5000, big/sub 2000
		t.Fatalf("MinSize filter gave %d results, want 2: %v", len(o.Results), o.Results)
	}

	o, err = Run(context.Background(), root, Options{Workers: 2, MinSize: 1000, IncludeRoot: true})
	if err != nil {
		t.Fatal(err)
	}
	wantRoot := filepath.Clean(root)
	if len(o.Results) != 3 || o.Results[0].Path != wantRoot || o.Results[0].Bytes != 5800 {
		t.Fatalf("IncludeRoot gave %v, want root %q (5800) first", o.Results, wantRoot)
	}
}

func TestWorkersParity(t *testing.T) {
	// The completion chain must give identical results regardless of how
	// the work interleaves; run several worker counts repeatedly.
	root := buildTree(t)
	var baseline []Result
	for i, workers := range []int{1, 2, 4, 16, 1, 4} {
		o, err := Run(context.Background(), root, Options{Workers: workers, MinSize: 1})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			baseline = o.Results
			continue
		}
		if len(o.Results) != len(baseline) {
			t.Fatalf("workers=%d gave %d results, baseline %d", workers, len(o.Results), len(baseline))
		}
		for j := range baseline {
			if o.Results[j] != baseline[j] {
				t.Fatalf("workers=%d result[%d] = %+v, baseline %+v", workers, j, o.Results[j], baseline[j])
			}
		}
	}
}

func TestNoInfiniteLoopThroughLink(t *testing.T) {
	// POSIX symlink-to-ancestor; the Windows junction twin lives in
	// scanner_junction_test.go. Either way the scan must terminate.
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root, filepath.Join(root, "a", "loop")); err != nil {
		t.Skipf("symlink creation unsupported: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	o, err := Run(ctx, root, Options{Workers: 2})
	if err != nil {
		t.Fatal(err) // a timeout here means the invariant broke
	}
	if o.Stats.DirsSeen != 2 {
		t.Errorf("dirs seen = %d, want 2 (loop link must not be followed)", o.Stats.DirsSeen)
	}
}

func TestCancel(t *testing.T) {
	root := buildTree(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	o, err := Run(ctx, root, Options{Workers: 3})
	if err == nil {
		t.Fatal("cancelled context must surface as error")
	}
	// Run contract: on cancellation the outcome is non-nil and PARTIAL.
	if o == nil {
		t.Fatal("cancelled run must still return a partial outcome")
	}
	for _, r := range o.Results {
		if r.Path == o.Root {
			t.Error("partial results must contain only finalized folders; a pre-cancelled root is never one")
		}
	}
}

func TestRootErrors(t *testing.T) {
	root := buildTree(t)
	if _, err := Run(context.Background(), filepath.Join(root, "nope"), Options{Workers: 1}); err == nil {
		t.Error("missing root: want error")
	}
	if _, err := Run(context.Background(), filepath.Join(root, "small", "c.bin"), Options{Workers: 1}); err == nil {
		t.Error("file root: want error")
	}
	if _, err := Run(context.Background(), root, Options{Workers: 0}); err == nil {
		t.Error("workers=0: want error")
	}
}

func TestProgressCallback(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 400; i++ { // enough churn for at least one tick
		if err := os.Mkdir(filepath.Join(root, "d"+strconv.Itoa(i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var calls int
	o, err := Run(context.Background(), root, Options{
		Workers:       4,
		ProgressEvery: time.Millisecond,
		OnProgress:    func(Stats) { calls++ },
	})
	if err != nil {
		t.Fatal(err)
	}
	if o.Stats.DirsSeen != 401 {
		t.Fatalf("dirs = %d, want 401", o.Stats.DirsSeen)
	}
	if calls == 0 {
		t.Fatal("OnProgress never fired")
	}
}
