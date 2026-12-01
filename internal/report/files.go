package report

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"

	"github.com/a742987/disk-scanner/internal/scanner"
	"github.com/a742987/disk-scanner/internal/sizex"
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// jsonRow mirrors the legacy JSON object key set and order.
type jsonRow struct {
	Bytes               int64  `json:"bytes"`
	HumanSize           string `json:"human_size"`
	Files               int64  `json:"files"`
	InaccessibleEntries int64  `json:"inaccessible_entries"`
	Path                string `json:"path"`
}

func toRows(results []scanner.Result) []jsonRow {
	rows := make([]jsonRow, 0, len(results))
	for _, r := range results {
		rows = append(rows, jsonRow{
			Bytes:               r.Bytes,
			HumanSize:           sizex.Human(r.Bytes),
			Files:               r.Files,
			InaccessibleEntries: r.Denied,
			Path:                r.Path,
		})
	}
	return rows
}

// CSVFile writes the legacy schema: header bytes,human_size,files,
// inaccessible_entries,path; UTF-8 with BOM; CRLF endings.
func CSVFile(path string, results []scanner.Result) error {
	var buf bytes.Buffer
	buf.Write(utf8BOM)
	w := csv.NewWriter(&buf)
	w.UseCRLF = true // python csv.writer parity
	if err := w.Write([]string{"bytes", "human_size", "files", "inaccessible_entries", "path"}); err != nil {
		return err
	}
	for _, r := range toRows(results) {
		rec := []string{
			fmt.Sprint(r.Bytes),
			r.HumanSize,
			fmt.Sprint(r.Files),
			fmt.Sprint(r.InaccessibleEntries),
			r.Path,
		}
		if err := w.Write(rec); err != nil {
			return err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// JSONFile writes the legacy array of objects: UTF-8, indent 2, unicode
// preserved, no HTML escaping, no trailing newline.
func JSONFile(path string, results []scanner.Result) error {
	rows := toRows(results)
	if rows == nil {
		rows = []jsonRow{}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rows); err != nil {
		return err
	}
	out := bytes.TrimRight(buf.Bytes(), "\n")
	return os.WriteFile(path, out, 0o644)
}

// AccessLogFile writes tab-separated path/error lines, plain UTF-8.
func AccessLogFile(path string, errs []scanner.AccessError) error {
	var buf bytes.Buffer
	for _, e := range errs {
		fmt.Fprintf(&buf, "%s\t%s\n", e.Path, e.Err)
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// SummaryRow is one batch-mode line; the column set matches the legacy
// scan_summary.csv produced by scan_all_drives.ps1.
type SummaryRow struct {
	Drive     string
	ExitCode  int
	Seconds   float64
	Csv       string
	AccessLog string
	RunLog    string
}

// SummaryFile writes scan_summary.csv with UTF-8 BOM like PS 5.1
// Export-Csv -Encoding UTF8.
func SummaryFile(path string, rows []SummaryRow) error {
	var buf bytes.Buffer
	buf.Write(utf8BOM)
	w := csv.NewWriter(&buf)
	w.UseCRLF = true // python csv.writer parity
	if err := w.Write([]string{"Drive", "ExitCode", "Seconds", "Csv", "AccessLog", "RunLog"}); err != nil {
		return err
	}
	for _, r := range rows {
		if err := w.Write([]string{
			r.Drive,
			fmt.Sprint(r.ExitCode),
			fmt.Sprintf("%.1f", r.Seconds),
			r.Csv, r.AccessLog, r.RunLog,
		}); err != nil {
			return err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
