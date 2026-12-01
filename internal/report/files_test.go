package report

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/a742987/disk-scanner/internal/scanner"
)

// bom is the UTF-8 byte order mark, written as an escape sequence only —
// never as a literal source character (the Go compiler rejects it).
var bom = string([]byte{0xEF, 0xBB, 0xBF})

func TestCSVFileLegacySchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.csv")
	results := []scanner.Result{
		{Path: `C:\R&D\app`, Bytes: 1048576, Files: 3, Denied: 2},
		{Path: `C:\x`, Bytes: 1, Files: 1, Denied: 0},
	}
	if err := CSVFile(path, results); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(raw), bom) {
		t.Error("CSV must start with UTF-8 BOM")
	}
	if !strings.Contains(string(raw), "\r\n") {
		t.Error("CSV must use CRLF line endings like python csv.writer")
	}
	r := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(raw), bom)))
	recs, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"bytes", "human_size", "files", "inaccessible_entries", "path"},
		{"1048576", "1.00 MB", "3", "2", `C:\R&D\app`},
		{"1", "1 B", "1", "0", `C:\x`},
	}
	if !reflect.DeepEqual(recs, want) {
		t.Errorf("CSV records = %v, want %v", recs, want)
	}
}

func TestJSONFileParity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.json")
	results := []scanner.Result{{Path: `\\server\share\a&b`, Bytes: 1024, Files: 2, Denied: 0}}
	if err := JSONFile(path, results); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	want := `[
  {
    "bytes": 1024,
    "human_size": "1.00 KB",
    "files": 2,
    "inaccessible_entries": 0,
    "path": "\\\\server\\share\\a&b"
  }
]`
	if got != want {
		t.Errorf("JSON =\n%s\nwant (python json.dump indent=2, ensure_ascii=False)\n%s", got, want)
	}
	if strings.Contains(got, `\u0026`) {
		t.Error(`& must not be HTML-escaped to \u0026 (python ensure_ascii=False parity)`)
	}
}

func TestJSONFileEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.json")
	if err := JSONFile(path, nil); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if string(raw) != "[]" {
		t.Errorf("empty JSON = %q, want []", raw)
	}
}

func TestAccessLogFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "err.txt")
	errs := []scanner.AccessError{
		{Path: `C:\a`, Err: "[WinError 5] Access is denied"},
		{Path: `C:\b`, Err: "[WinError 2] The system cannot find the file specified"},
	}
	if err := AccessLogFile(path, errs); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	want := "C:\\a\t[WinError 5] Access is denied\nC:\\b\t[WinError 2] The system cannot find the file specified\n"
	if string(raw) != want {
		t.Errorf("access log = %q, want %q", raw, want)
	}
}

func TestSummaryFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scan_summary.csv")
	rows := []SummaryRow{{
		Drive: `C:\`, ExitCode: 0, Seconds: 61.5,
		Csv: `C:\out\large_folders_c.csv`, AccessLog: `x.txt`, RunLog: `x.log`,
	}}
	if err := SummaryFile(path, rows); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(raw), bom) {
		t.Error("summary CSV must carry UTF-8 BOM (PS 5.1 Export-Csv parity)")
	}
	r := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(raw), bom)))
	recs, _ := r.ReadAll()
	want := [][]string{
		{"Drive", "ExitCode", "Seconds", "Csv", "AccessLog", "RunLog"},
		{`C:\`, "0", "61.5", `C:\out\large_folders_c.csv`, "x.txt", "x.log"},
	}
	if !reflect.DeepEqual(recs, want) {
		t.Errorf("summary = %v, want %v", recs, want)
	}
}
