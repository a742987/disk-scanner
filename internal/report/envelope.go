package report

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"os"

	"github.com/a742987/disk-scanner/internal/catalog"
	"github.com/a742987/disk-scanner/internal/scanner"
)

// The v2 envelope is the machine-facing contract for automation (AI agents,
// scripts): invocation metadata, honest completeness, stats, and the SAME
// row objects as the legacy JSON schema, so one schema lesson covers both.
// It is additive — the frozen legacy CSV/JSON files are untouched.

// Status values for Envelope.Status.
const (
	StatusOK          = "ok"          // scan completed
	StatusTimeout     = "timeout"     // --timeout deadline hit; results partial
	StatusInterrupted = "interrupted" // cancelled (e.g. Ctrl+C); results partial
	StatusFailed      = "failed"      // scan did not produce an outcome
)

// AgentNote values form the closed enumeration from FR-05. Names describe a
// state only; they are suggestions, never commands.
const (
	NoteResultsEmpty            = "results_empty"
	NoteCoverageGapElevation    = "coverage_gap_elevation"
	NoteThresholdAboveFreeSpace = "threshold_above_free_space"
	NoteCloudRootPresent        = "cloud_root_present"
)

// maxEnvelopeAccessErrors caps the inline error list; the true count is
// always in AccessErrorsTotal so consumers can tell truncation happened.
const maxEnvelopeAccessErrors = 100

// EnvelopeParams describes the invocation behind an envelope. The zero
// Outcome case (failed root) falls back to Params.Root for display.
type EnvelopeParams struct {
	Tool           string
	Version        string // build stamp; "dev" for local builds
	Root           string // display path of the scanned root
	ThresholdBytes int64
	Workers        int

	IsAdmin bool // drives coverage_gap_elevation
	MaxRows int  // 0 = unlimited; truncates the rendered envelope rows only

	DiskFreeBytes  int64
	DiskTotalBytes int64
	DiskSpaceKnown bool // omit both keys when the volume query failed
}

type envelopeStats struct {
	DirsSeen     int64 `json:"dirs_seen"`
	DirsScanned  int64 `json:"dirs_scanned"`
	FilesSeen    int64 `json:"files_seen"`
	Inaccessible int64 `json:"inaccessible"`
	// HintedBytes is always present while the embedded catalog exists:
	// 0 means "catalog present, zero matches" (FR-04).
	HintedBytes int64 `json:"hinted_bytes"`
}

type accessErrorRow struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

type largestFileRow struct {
	Bytes int64  `json:"bytes"`
	Path  string `json:"path"`
}

// envelopeRow is the legacy row plus the envelope-only interpretation tail.
// CSV/JSON file rows remain exactly the five legacy fields.
type envelopeRow struct {
	jsonRow
	HintKey  string `json:"hint_key,omitempty"`
	Category string `json:"category,omitempty"`
	Advice   string `json:"advice,omitempty"`
}

// Envelope is one scan rendered for machines. Field order here IS the
// emitted JSON key order (encoding/json struct order) — pinned byte-level
// by tests, like the other frozen schemas. v1.3 additions start after
// access_errors_truncated, in the PRD §6.1 order.
type Envelope struct {
	SchemaVersion  int    `json:"schema_version"`
	Tool           string `json:"tool"`
	Version        string `json:"version"`
	Root           string `json:"root"`
	ThresholdBytes int64  `json:"threshold_bytes"`
	Workers        int    `json:"workers"`

	// Complete is true only when the whole tree was walked; on timeout or
	// interrupt the results hold finalized folders only.
	Complete bool   `json:"complete"`
	Status   string `json:"status"`
	Error    string `json:"error,omitempty"` // present when Status != "ok"

	ElapsedSeconds float64       `json:"elapsed_seconds"`
	Stats          envelopeStats `json:"stats"`

	Results []envelopeRow `json:"results"` // legacy row schema + hint tail

	AccessErrors          []accessErrorRow `json:"access_errors"`
	AccessErrorsTotal     int64            `json:"access_errors_total"`
	AccessErrorsTruncated bool             `json:"access_errors_truncated"`

	DiskFreeBytes    *int64   `json:"disk_free_bytes,omitempty"`
	DiskTotalBytes   *int64   `json:"disk_total_bytes,omitempty"`
	CatalogVersion   string   `json:"catalog_version,omitempty"`
	AgentNotes       []string `json:"agent_notes,omitempty"`
	ResultsTruncated bool     `json:"results_truncated,omitempty"`

	// v1.4 additions, in PRD §6.1 order.
	Reclaimable  map[string]int64 `json:"reclaimable,omitempty"`
	LargestFiles []largestFileRow `json:"largest_files,omitempty"`
}

// MakeEnvelope builds the v2 view of one scan. o may be nil (failed root):
// the envelope then carries empty lists and Status/errText for context.
func MakeEnvelope(p EnvelopeParams, status, errText string, o *scanner.Outcome) Envelope {
	env := Envelope{
		SchemaVersion:  2,
		Tool:           p.Tool,
		Version:        p.Version,
		Root:           p.Root,
		ThresholdBytes: p.ThresholdBytes,
		Workers:        p.Workers,
		Complete:       status == StatusOK,
		Status:         status,
		Error:          errText,
		CatalogVersion: catalog.Version(),
		Results:        []envelopeRow{},
		AccessErrors:   []accessErrorRow{},
	}
	if p.DiskSpaceKnown {
		free, total := p.DiskFreeBytes, p.DiskTotalBytes
		env.DiskFreeBytes = &free
		env.DiskTotalBytes = &total
	}
	if o == nil {
		return env
	}
	env.Root = o.Root
	env.ElapsedSeconds = math.Round(o.Elapsed.Seconds()*10) / 10
	env.Stats = envelopeStats{
		DirsSeen:     o.Stats.DirsSeen,
		DirsScanned:  o.Stats.DirsScanned,
		FilesSeen:    o.Stats.FilesSeen,
		Inaccessible: o.Stats.Inaccessible,
		HintedBytes:  catalog.HintedBytes(catalogRows(o.Results)),
	}
	env.Results = toEnvelopeRows(o.Results)
	if p.MaxRows > 0 && len(env.Results) > p.MaxRows {
		env.Results = env.Results[:p.MaxRows]
		env.ResultsTruncated = true
	}
	if rec := catalog.Reclaimable(catalogRows(o.Results)); len(rec) > 0 {
		env.Reclaimable = rec
	}
	if len(o.LargestFiles) > 0 {
		env.LargestFiles = make([]largestFileRow, len(o.LargestFiles))
		for i, f := range o.LargestFiles {
			env.LargestFiles[i] = largestFileRow{Bytes: f.Bytes, Path: f.Path}
		}
	}
	env.AccessErrorsTotal = int64(len(o.AccessErrors))
	for _, ae := range o.AccessErrors {
		if len(env.AccessErrors) >= maxEnvelopeAccessErrors {
			env.AccessErrorsTruncated = true
			break
		}
		env.AccessErrors = append(env.AccessErrors, accessErrorRow{Path: ae.Path, Error: ae.Err})
	}
	env.AgentNotes = agentNotes(p, status, o)
	return env
}

func catalogRows(results []scanner.Result) []catalog.Row {
	rows := make([]catalog.Row, len(results))
	for i, r := range results {
		rows[i] = catalog.Row{Path: r.Path, Bytes: r.Bytes}
	}
	return rows
}

func toEnvelopeRows(results []scanner.Result) []envelopeRow {
	rows := make([]envelopeRow, 0, len(results))
	for _, r := range results {
		row := envelopeRow{jsonRow: makeJSONRow(r)}
		if rule, ok := catalog.Match(r.Path); ok {
			row.HintKey = rule.HintKey
			row.Category = rule.Category
			row.Advice = rule.Advice
		}
		rows = append(rows, row)
	}
	return rows
}

func agentNotes(p EnvelopeParams, status string, o *scanner.Outcome) []string {
	notes := make([]string, 0, 4)
	if status == StatusOK && len(o.Results) == 0 {
		notes = append(notes, NoteResultsEmpty)
	}
	if o.Stats.Inaccessible > 0 && !p.IsAdmin {
		notes = append(notes, NoteCoverageGapElevation)
	}
	if p.DiskSpaceKnown && p.ThresholdBytes > p.DiskFreeBytes {
		notes = append(notes, NoteThresholdAboveFreeSpace)
	}
	if o.Stats.CloudPlaceholders > 0 {
		notes = append(notes, NoteCloudRootPresent)
	}
	return notes
}

// encodeEnvelope marshals with the house JSON style: indent 2, unicode
// preserved, no HTML escaping. Encoder.Encode appends a newline; the file
// helpers trim it to match the legacy file convention (no trailing newline).
func encodeEnvelope(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func encodeEnvelopeFileBytes(path string, v any) error {
	var buf bytes.Buffer
	if err := encodeEnvelope(&buf, v); err != nil {
		return err
	}
	return os.WriteFile(path, bytes.TrimRight(buf.Bytes(), "\n"), 0o644)
}

// EnvelopeWriter streams one envelope to stdout ("--report -"); the trailing
// newline is kept for pipe sanity.
func EnvelopeWriter(w io.Writer, env Envelope) error {
	return encodeEnvelope(w, env)
}

// EnvelopeFile writes one envelope to path, no trailing newline.
func EnvelopeFile(path string, env Envelope) error {
	return encodeEnvelopeFileBytes(path, env)
}

// ScanReportFile writes the batch-mode machine artifact scan_report.json:
// an array of envelopes (one per scanned root), no trailing newline.
func ScanReportFile(path string, envs []Envelope) error {
	if envs == nil {
		envs = []Envelope{}
	}
	return encodeEnvelopeFileBytes(path, envs)
}
