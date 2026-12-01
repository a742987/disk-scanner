package pathx

import (
	"errors"
	"io/fs"
	"testing"
	"time"
)

// fakeEntry implements fs.DirEntry for classification tests.
type fakeEntry struct {
	name string
	mode fs.FileMode // full mode; Type() reports only its type bits
	info fs.FileInfo
	err  error
}

func (f fakeEntry) Name() string { return f.name }
func (f fakeEntry) IsDir() bool  { return f.mode.IsDir() }
func (f fakeEntry) Type() fs.FileMode {
	if f.mode == 0 {
		return 0 // unknown / regular with unknown type
	}
	if f.mode&fs.ModeType != 0 {
		return f.mode & fs.ModeType
	}
	if f.mode&fs.ModeDir != 0 {
		return fs.ModeDir
	}
	return 0
}
func (f fakeEntry) Info() (fs.FileInfo, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.info != nil {
		return f.info, nil
	}
	return fakeInfo{mode: f.mode}, nil
}

// fakeInfo implements fs.FileInfo.
type fakeInfo struct {
	mode fs.FileMode
	size int64
	sys  any
}

func (f fakeInfo) Name() string       { return "x" }
func (f fakeInfo) Size() int64        { return f.size }
func (f fakeInfo) Mode() fs.FileMode  { return f.mode }
func (f fakeInfo) ModTime() time.Time { return time.Time{} }
func (f fakeInfo) IsDir() bool        { return f.mode.IsDir() }
func (f fakeInfo) Sys() any           { return f.sys }

func TestDisplay(t *testing.T) {
	cases := []struct{ in, want string }{
		{`\\?\C:\Users\me`, `C:\Users\me`},
		{`\\?\C:\`, `C:\`},
		{`\\?\UNC\server\share\x`, `\\server\share\x`},
		{`C:\plain`, `C:\plain`},
		{`/home/me`, `/home/me`},
		{``, ``},
	}
	for _, c := range cases {
		if got := Display(c.in); got != c.want {
			t.Errorf("Display(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestKindClassification(t *testing.T) {
	boom := errors.New("denied")
	cases := []struct {
		name     string
		entry    fakeEntry
		wantKind EntryKind
		wantErr  bool
	}{
		{"dir", fakeEntry{mode: fs.ModeDir}, KindDir, false},
		{"symlink by type", fakeEntry{mode: fs.ModeSymlink}, KindSkip, false},
		{"socket by type", fakeEntry{mode: fs.ModeSocket}, KindSkip, false},
		{"fifo by type", fakeEntry{mode: fs.ModeNamedPipe}, KindSkip, false},
		{"regular via info", fakeEntry{mode: 0, info: fakeInfo{size: 42}}, KindFile, false},
		{"unknown socket via info", fakeEntry{mode: 0, info: fakeInfo{mode: fs.ModeSocket}}, KindSkip, false},
		{"unknown symlink via info", fakeEntry{mode: 0, info: fakeInfo{mode: fs.ModeSymlink}}, KindSkip, false},
		{"info error on file", fakeEntry{mode: 0, err: boom}, KindSkip, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			kind, fi, err := Kind(c.entry)
			if kind != c.wantKind {
				t.Errorf("Kind = %v, want %v", kind, c.wantKind)
			}
			if (err != nil) != c.wantErr {
				t.Errorf("err = %v, wantErr %v", err, c.wantErr)
			}
			if kind == KindFile && (fi == nil || fi.Size() != 42) {
				t.Errorf("KindFile should carry FileInfo with size 42, got %v", fi)
			}
		})
	}
}
