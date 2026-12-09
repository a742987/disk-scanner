package report

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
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

func makeJSONRow(r scanner.Result) jsonRow {
	return jsonRow{
		Bytes:               r.Bytes,
		HumanSize:           sizex.Human(r.Bytes),
		Files:               r.Files,
		InaccessibleEntries: r.Denied,
		Path:                r.Path,
	}
}

func toRows(results []scanner.Result) []jsonRow {
	rows := make([]jsonRow, 0, len(results))
	for _, r := range results {
		rows = append(rows, makeJSONRow(r))
	}
	return rows
}

// csvData renders the legacy CSV bytes: header bytes,human_size,files,
// inaccessible_entries,path; UTF-8 with BOM; CRLF endings.
func csvData(results []scanner.Result) ([]byte, error) {
	var buf bytes.Buffer
	buf.Write(utf8BOM)
	w := csv.NewWriter(&buf)
	w.UseCRLF = true // python csv.writer parity
	if err := w.Write([]string{"bytes", "human_size", "files", "inaccessible_entries", "path"}); err != nil {
		return nil, err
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
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// CSVFile writes csvData to path.
func CSVFile(path string, results []scanner.Result) error {
	data, err := csvData(results)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// CSVWriter writes csvData to a stream ("--csv -").
func CSVWriter(w io.Writer, results []scanner.Result) error {
	data, err := csvData(results)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

// jsonData renders the legacy JSON bytes: UTF-8, indent 2, unicode
// preserved, no HTML escaping, no trailing newline (json.dump parity).
func jsonData(results []scanner.Result) ([]byte, error) {
	rows := toRows(results)
	if rows == nil {
		rows = []jsonRow{}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rows); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// JSONFile writes jsonData to path.
func JSONFile(path string, results []scanner.Result) error {
	data, err := jsonData(results)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// JSONWriter writes the legacy JSON to a stream ("--json -"). Unlike the
// file form it ends with a newline: POSIX pipe/line-tool sanity, the frozen
// file schema is untouched.
func JSONWriter(w io.Writer, results []scanner.Result) error {
	data, err := jsonData(results)
	if err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		return err
	}
	_, err = w.Write([]byte("\n"))
	return err
}

// AccessLogFile writes tab-separated path/error lines, plain UTF-8.
func AccessLogFile(path string, errs []scanner.AccessError) error {
	var buf bytes.Buffer
	for _, e := range errs {
		fmt.Fprintf(&buf, "%s\t%s\n", e.Path, e.Err)
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// AccessLogWriter writes the same lines to a stream ("--access-log -").
func AccessLogWriter(w io.Writer, errs []scanner.AccessError) error {
	for _, e := range errs {
		if _, err := fmt.Fprintf(w, "%s\t%s\n", e.Path, e.Err); err != nil {
			return err
		}
	}
	return nil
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
