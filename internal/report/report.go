// Package report renders scan outcomes: the console table, the legacy CSV
// and JSON schemas (field-for-field compatible with the Python scanner),
// access logs, and the batch-mode summary.
//
// Encoding invariants (docs/PRD.md §1):
//   - large-folder CSV and summary CSV are UTF-8 WITH BOM (Excel-friendly),
//     CRLF line endings via encoding/csv;
//   - JSON and access logs are plain UTF-8, JSON matches json.dump
//     (indent=2, ensure_ascii=False, no HTML escaping, no trailing newline).
package report

import (
	"fmt"
	"io"

	"github.com/a742987/disk-scanner/internal/scanner"
	"github.com/a742987/disk-scanner/internal/sizex"
)

// TableParams controls the console/run-log rendering.
type TableParams struct {
	Root    string // display path, already computed by the scanner
	MinSize int64
	Workers int
	Top     int // rows printed; 0 prints an empty table body
}

// Table writes the legacy report: header, top-N rows, summary stats and
// the first 20 access errors.
func Table(w io.Writer, o *scanner.Outcome, p TableParams) {
	fmt.Fprintf(w, "Large folders under %s\n", p.Root)
	fmt.Fprintf(w, "Threshold: %s | Workers: %d\n", sizex.Human(p.MinSize), p.Workers)
	fmt.Fprint(w, "\n")
	fmt.Fprintf(w, "%12s  %12s  %8s  %s\n", "Size", "Files", "Denied", "Path")
	fmt.Fprintln(w, rule)

	rows := o.Results
	if p.Top >= 0 && len(rows) > p.Top {
		rows = rows[:p.Top]
	}
	for _, r := range rows {
		fmt.Fprintf(w, "%12s  %12s  %8s  %s\n",
			sizex.Human(r.Bytes), Commas(r.Files), Commas(r.Denied), r.Path)
	}

	fmt.Fprintf(w, "\nDone in %.1fs. Scanned %s folders, %s files, %s inaccessible entries.\n",
		o.Elapsed.Seconds(),
		Commas(o.Stats.DirsScanned), Commas(o.Stats.FilesSeen), Commas(o.Stats.Inaccessible))

	if len(o.AccessErrors) > 0 {
		fmt.Fprint(w, "\nPaths that still could not be read as administrator:\n")
		shown := o.AccessErrors
		if len(shown) > 20 {
			shown = shown[:20]
		}
		for _, ae := range shown {
			fmt.Fprintf(w, "- %s: %s\n", ae.Path, ae.Err)
		}
		if rest := len(o.AccessErrors) - len(shown); rest > 0 {
			fmt.Fprintf(w, "... %s more\n", Commas(int64(rest)))
		}
	}
}

const rule = "------------------------------------------------------------------------------------------"

// commas renders n with thousands separators, legacy f"{n:,}" style.
func Commas(n int64) string {
	if n < 0 {
		return "-" + Commas(-n)
	}
	digits := fmt.Sprint(n)
	groups := (len(digits) - 1) / 3
	out := make([]byte, 0, len(digits)+groups)
	for i, c := range []byte(digits) {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, c)
	}
	return string(out)
}
