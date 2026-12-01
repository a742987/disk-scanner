package report

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/a742987/disk-scanner/internal/scanner"
)

func sampleOutcome() *scanner.Outcome {
	return &scanner.Outcome{
		Root: `C:\test`,
		Results: []scanner.Result{
			{Path: `C:\test\big`, Bytes: 5000, Files: 2, Denied: 1},
			{Path: `C:\test\small`, Bytes: 512, Files: 1, Denied: 0},
		},
		AccessErrors: []scanner.AccessError{
			{Path: `C:\test\locked`, Err: "[WinError 5] Access is denied"},
		},
		Stats:   scanner.Stats{DirsSeen: 3, DirsScanned: 3, FilesSeen: 3, Inaccessible: 1},
		Elapsed: 1234 * time.Millisecond,
	}
}

func TestTableGolden(t *testing.T) {
	var buf bytes.Buffer
	Table(&buf, sampleOutcome(), TableParams{Root: `C:\test`, MinSize: 1024, Workers: 32, Top: 10})
	got := buf.String()

	wantHead := "Large folders under C:\\test\nThreshold: 1.00 KB | Workers: 32\n\n        Size         Files    Denied  Path\n"
	if !strings.HasPrefix(got, wantHead) {
		t.Errorf("table head mismatch:\n got %q\nwant prefix %q", got[:min(len(got), 120)], wantHead)
	}
	wantRow := fmt.Sprintf("%12s  %12s  %8s  %s", "4.88 KB", "2", "1", `C:\test\big`)
	if !strings.Contains(got, wantRow) {
		t.Errorf("row formatting mismatch, got:\n%s", got)
	}
	if !strings.Contains(got, "Done in 1.2s. Scanned 3 folders, 3 files, 1 inaccessible entries.") {
		t.Errorf("stats line mismatch, got:\n%s", got)
	}
	if !strings.Contains(got, "- C:\\test\\locked: [WinError 5] Access is denied") {
		t.Errorf("access error line missing:\n%s", got)
	}
	if !strings.Contains(got, "\n"+strings.Repeat("-", 90)+"\n") {
		t.Error("90-column rule missing")
	}
}

func TestTableTopZero(t *testing.T) {
	var buf bytes.Buffer
	Table(&buf, sampleOutcome(), TableParams{Root: `C:\test`, MinSize: 0, Workers: 1, Top: 0})
	if strings.Contains(buf.String(), `C:\test\big`) {
		t.Error("Top=0 must print header but no rows")
	}
}

func TestTableTopNAndMore(t *testing.T) {
	o := sampleOutcome()
	o.AccessErrors = nil
	for i := 0; i < 25; i++ {
		o.AccessErrors = append(o.AccessErrors, scanner.AccessError{Path: "p", Err: "e"})
	}
	var buf bytes.Buffer
	Table(&buf, o, TableParams{Root: `R`, MinSize: 0, Workers: 1, Top: 1})
	if n := strings.Count(buf.String(), "\n- p: e"); n != 20 {
		t.Errorf("shown access errors = %d, want 20", n)
	}
	if !strings.Contains(buf.String(), "... 5 more") {
		t.Error("more-ellipsis line missing")
	}
}

func TestCommas(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0"}, {999, "999"}, {1000, "1,000"}, {1234567, "1,234,567"}, {100, "100"},
	}
	for _, c := range cases {
		if got := commas(c.in); got != c.want {
			t.Errorf("commas(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}
