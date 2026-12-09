package scanner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSizedFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(int64(size)); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestLargestFilesTopN(t *testing.T) {
	root := t.TempDir()
	writeSizedFile(t, filepath.Join(root, "a.bin"), 1000)
	writeSizedFile(t, filepath.Join(root, "nested", "b.bin"), 3000)
	writeSizedFile(t, filepath.Join(root, "nested", "c.bin"), 2000)
	writeSizedFile(t, filepath.Join(root, "d.bin"), 500)

	o, err := Run(context.Background(), root, Options{Workers: 2, FilesTop: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(o.LargestFiles) != 2 {
		t.Fatalf("largest files = %d, want 2: %+v", len(o.LargestFiles), o.LargestFiles)
	}
	if o.LargestFiles[0].Bytes != 3000 || o.LargestFiles[1].Bytes != 2000 {
		t.Errorf("order/bytes = %+v, want 3000 then 2000", o.LargestFiles)
	}
	if !strings.HasSuffix(o.LargestFiles[0].Path, "b.bin") || !strings.HasSuffix(o.LargestFiles[1].Path, "c.bin") {
		t.Errorf("paths = %+v", o.LargestFiles)
	}
	for _, f := range o.LargestFiles {
		if strings.Contains(f.Path, `\\?\`) {
			t.Errorf("extended-length prefix leaked: %q", f.Path)
		}
	}
}

func TestLargestFilesDisabledAndTieBreak(t *testing.T) {
	root := t.TempDir()
	writeSizedFile(t, filepath.Join(root, "z.bin"), 100)
	writeSizedFile(t, filepath.Join(root, "x.bin"), 100)
	writeSizedFile(t, filepath.Join(root, "y.bin"), 100)

	o, err := Run(context.Background(), root, Options{Workers: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(o.LargestFiles) != 0 {
		t.Errorf("FilesTop=0 must not collect files: %+v", o.LargestFiles)
	}

	o, err = Run(context.Background(), root, Options{Workers: 1, FilesTop: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(o.LargestFiles) != 2 {
		t.Fatalf("largest files = %d, want 2", len(o.LargestFiles))
	}
	if !strings.HasSuffix(o.LargestFiles[0].Path, "x.bin") || !strings.HasSuffix(o.LargestFiles[1].Path, "y.bin") {
		t.Errorf("tie-break must prefer lexicographically smaller paths: %+v", o.LargestFiles)
	}
}
