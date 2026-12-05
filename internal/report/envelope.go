package report

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"os"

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
}

type envelopeStats struct {
	DirsSeen     int64 `json:"dirs_seen"`
	DirsScanned  int64 `json:"dirs_scanned"`
	FilesSeen    int64 `json:"files_seen"`
	Inaccessible int64 `json:"inaccessible"`
}

type accessErrorRow struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

// Envelope is one scan rendered for machines. Field order here IS the
// emitted JSON key order (encoding/json struct order) — pinned byte-level
// by tests, like the other frozen schemas.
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

	Results []jsonRow `json:"results"` // legacy row schema, same order

	AccessErrors          []accessErrorRow `json:"access_errors"`
	AccessErrorsTotal     int64            `json:"access_errors_total"`
	AccessErrorsTruncated bool             `json:"access_errors_truncated"`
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
		Results:        []jsonRow{},
		AccessErrors:   []accessErrorRow{},
	}
	if o != nil {
		env.Root = o.Root
		env.ElapsedSeconds = math.Round(o.Elapsed.Seconds()*10) / 10
		env.Stats = envelopeStats{
			DirsSeen:     o.Stats.DirsSeen,
			DirsScanned:  o.Stats.DirsScanned,
			FilesSeen:    o.Stats.FilesSeen,
			Inaccessible: o.Stats.Inaccessible,
		}
		env.Results = toRows(o.Results)
		env.AccessErrorsTotal = int64(len(o.AccessErrors))
		for _, ae := range o.AccessErrors {
			if len(env.AccessErrors) >= maxEnvelopeAccessErrors {
				env.AccessErrorsTruncated = true
				break
			}
			env.AccessErrors = append(env.AccessErrors, accessErrorRow{Path: ae.Path, Error: ae.Err})
		}
	}
	return env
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
