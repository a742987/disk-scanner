package report

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/a742987/disk-scanner/internal/scanner"
)

func envelopeOutcome() *scanner.Outcome {
	return &scanner.Outcome{
		Root: `C:\Users\me`,
		Results: []scanner.Result{
			{Path: `C:\Users\测试\AppData`, Bytes: 5010, Files: 3, Denied: 1},
		},
		AccessErrors: []scanner.AccessError{
			{Path: `C:\secret`, Err: "[WinError 5] Access is denied"},
		},
		Stats:   scanner.Stats{DirsSeen: 10, DirsScanned: 9, FilesSeen: 42, Inaccessible: 1},
		Elapsed: 1234 * time.Millisecond,
	}
}

func envelopeParams() EnvelopeParams {
	return EnvelopeParams{
		Tool: "disk-scanner", Version: "1.1.0", Root: `C:\Users\me`,
		ThresholdBytes: 1 << 30, Workers: 8,
	}
}

func TestEnvelopeSchemaBytes(t *testing.T) {
	env := MakeEnvelope(envelopeParams(), StatusOK, "", envelopeOutcome())
	var buf bytes.Buffer
	if err := EnvelopeWriter(&buf, env); err != nil {
		t.Fatal(err)
	}
	out := buf.String()

	// Top-level key ORDER is part of the v2 contract.
	if !strings.HasPrefix(out, "{\n  \"schema_version\": 2,\n  \"tool\": \"disk-scanner\",\n  \"version\": \"1.1.0\",\n") {
		t.Errorf("envelope head wrong:\n%.120s", out)
	}
	// Legacy row schema embedded unchanged.
	if !strings.Contains(out, "\"human_size\": \"4.89 KB\"") {
		t.Errorf("legacy row fields missing:\n%s", out)
	}
	// No HTML escaping: unicode stays raw (json.dump ensure_ascii=False);
	// only the JSON-mandated backslash doubling is present.
	if !strings.Contains(out, `C:\\Users\\测试\\AppData`) || strings.Contains(out, `\u`) {
		t.Errorf("unicode escaped:\n%s", out)
	}
	for _, want := range []string{
		"\"complete\": true",
		"\"status\": \"ok\"",
		"\"threshold_bytes\": 1073741824",
		"\"elapsed_seconds\": 1.2",
		"\"dirs_scanned\": 9",
		"\"access_errors_total\": 1",
		"\"access_errors_truncated\": false",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if !strings.HasSuffix(out, "\n") {
		t.Error("stream form must end with a newline (pipe sanity)")
	}
	// Top-level error field is omitempty on success; access_errors rows
	// legitimately carry their own "error" key, hence the indent check.
	if strings.Contains(out, "\n  \"error\"") {
		t.Error("status ok must omit the top-level error field")
	}
}

func TestEnvelopeFileNoTrailingNewline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "env.json")
	env := MakeEnvelope(envelopeParams(), StatusOK, "", envelopeOutcome())
	if err := EnvelopeFile(path, env); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.HasSuffix(raw, []byte("\n")) {
		t.Error("file form must not end with a newline (legacy JSON file parity)")
	}
	var back Envelope
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("round trip: %v", err)
	}
	if back.SchemaVersion != 2 || !back.Complete || len(back.Results) != 1 {
		t.Errorf("round trip = %+v", back)
	}
}

func TestEnvelopeAccessErrorsTruncated(t *testing.T) {
	o := envelopeOutcome()
	o.AccessErrors = nil
	for i := 0; i < 150; i++ {
		o.AccessErrors = append(o.AccessErrors, scanner.AccessError{Path: "p", Err: "e"})
	}
	env := MakeEnvelope(envelopeParams(), StatusOK, "", o)
	if len(env.AccessErrors) != maxEnvelopeAccessErrors {
		t.Fatalf("inline errors = %d, want cap %d", len(env.AccessErrors), maxEnvelopeAccessErrors)
	}
	if env.AccessErrorsTotal != 150 || !env.AccessErrorsTruncated {
		t.Errorf("total/truncated = %d/%v", env.AccessErrorsTotal, env.AccessErrorsTruncated)
	}
}

func TestEnvelopeNilOutcome(t *testing.T) {
	env := MakeEnvelope(envelopeParams(), StatusFailed, "scanner: root missing", nil)
	if env.Complete || env.Status != StatusFailed || env.Error == "" {
		t.Errorf("failed envelope = %+v", env)
	}
	if env.Root != `C:\Users\me` { // falls back to params
		t.Errorf("root fallback = %q", env.Root)
	}
	if env.Results == nil || env.AccessErrors == nil {
		t.Error("arrays must serialize as [] not null")
	}
	buf := new(bytes.Buffer)
	if err := EnvelopeWriter(buf, env); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "\"results\": null") || strings.Contains(buf.String(), "\"access_errors\": null") {
		t.Errorf("null arrays leaked:\n%s", buf.String())
	}
}

func TestScanReportFileArray(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scan_report.json")
	envs := []Envelope{
		MakeEnvelope(envelopeParams(), StatusOK, "", envelopeOutcome()),
		MakeEnvelope(envelopeParams(), StatusTimeout, "context deadline exceeded", envelopeOutcome()),
	}
	if err := ScanReportFile(path, envs); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(raw, []byte("[\n")) || bytes.HasSuffix(raw, []byte("\n")) {
		t.Error("array file: indent 2, no trailing newline")
	}
	var back []Envelope
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if len(back) != 2 || back[1].Complete || back[1].Status != StatusTimeout {
		t.Errorf("round trip = %+v", back)
	}
}
