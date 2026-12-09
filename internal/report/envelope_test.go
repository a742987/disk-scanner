package report

import (
	"bytes"
	"encoding/json"
	"fmt"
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
			{Path: `C:\Users\me\AppData\Local\pip\Cache`, Bytes: 5010, Files: 3, Denied: 1},
		},
		AccessErrors: []scanner.AccessError{
			{Path: `C:\secret`, Err: "[WinError 5] Access is denied"},
		},
		LargestFiles: []scanner.FileEntry{
			{Path: `C:\Users\me\big.bin`, Bytes: 4096},
		},
		Stats:   scanner.Stats{DirsSeen: 10, DirsScanned: 9, FilesSeen: 42, Inaccessible: 1, CloudPlaceholders: 2},
		Elapsed: 1234 * time.Millisecond,
	}
}

func envelopeParams() EnvelopeParams {
	return EnvelopeParams{
		Tool: "disk-scanner", Version: "1.1.0", Root: `C:\Users\me`,
		ThresholdBytes: 1 << 30, Workers: 8,
	}
}

// objectKeys returns the key order of one JSON object.
func objectKeys(t *testing.T, data []byte) []string {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		t.Fatalf("not an object: %v %v", tok, err)
	}
	var keys []string
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, tok.(string))
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			t.Fatal(err)
		}
	}
	return keys
}

func TestEnvelopeSchemaBytes(t *testing.T) {
	p := envelopeParams()
	p.IsAdmin = false
	p.DiskSpaceKnown = true
	p.DiskFreeBytes = 100 << 20 // below the 1GB threshold
	p.DiskTotalBytes = 10 << 30
	env := MakeEnvelope(p, StatusOK, "", envelopeOutcome())
	env.ResultsTruncated = true // exercise the tail key in the order pin
	var buf bytes.Buffer
	if err := EnvelopeWriter(&buf, env); err != nil {
		t.Fatal(err)
	}
	out := buf.String()

	// Top-level key ORDER is part of the v2 contract. The v1.3 additions
	// follow the original 15 keys in PRD §6.1 order.
	wantTop := []string{
		"schema_version", "tool", "version", "root", "threshold_bytes", "workers",
		"complete", "status", "elapsed_seconds", "stats", "results",
		"access_errors", "access_errors_total", "access_errors_truncated",
		"disk_free_bytes", "disk_total_bytes", "catalog_version",
		"agent_notes", "results_truncated", "reclaimable", "largest_files",
	}
	if got := objectKeys(t, buf.Bytes()); !equalStrings(got, wantTop) {
		t.Errorf("top-level key order:\n got %v\nwant %v", got, wantTop)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(buf.Bytes(), &top); err != nil {
		t.Fatal(err)
	}
	wantStats := []string{"dirs_seen", "dirs_scanned", "files_seen", "inaccessible", "hinted_bytes"}
	if got := objectKeys(t, top["stats"]); !equalStrings(got, wantStats) {
		t.Errorf("stats key order:\n got %v\nwant %v", got, wantStats)
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(top["results"], &rows); err != nil || len(rows) != 1 {
		t.Fatalf("results: %v (%d rows)", err, len(rows))
	}
	wantRow := []string{"bytes", "human_size", "files", "inaccessible_entries", "path", "hint_key", "category", "advice"}
	if got := objectKeys(t, rows[0]); !equalStrings(got, wantRow) {
		t.Errorf("envelope row key order:\n got %v\nwant %v", got, wantRow)
	}

	// Legacy row schema embedded unchanged, legacy values intact.
	if !strings.Contains(out, "\"human_size\": \"4.89 KB\"") {
		t.Errorf("legacy row fields missing:\n%s", out)
	}
	// No HTML escaping: unicode stays raw (json.dump ensure_ascii=False);
	// only the JSON-mandated backslash doubling is present.
	if !strings.Contains(out, `C:\\Users\\me\\AppData`) || strings.Contains(out, `\u`) {
		t.Errorf("unicode escaped:\n%s", out)
	}
	for _, want := range []string{
		"\"complete\": true",
		"\"status\": \"ok\"",
		"\"threshold_bytes\": 1073741824",
		"\"elapsed_seconds\": 1.2",
		"\"dirs_scanned\": 9",
		"\"hinted_bytes\": 5010",
		"\"access_errors_total\": 1",
		"\"access_errors_truncated\": false",
		"\"disk_free_bytes\": 104857600",
		"\"disk_total_bytes\": 10737418240",
		"\"catalog_version\": ",
		"\"hint_key\": \"pkg.pip.windows\"",
		"\"category\": \"package-cache\"",
		"\"advice\": \"commonly-removed\"",
		"\"results_truncated\": true",
		"\"agent_notes\": [",
		"\"reclaimable\": {",
		"\"package-cache\": 5010",
		"\"largest_files\": [",
		"\"path\": \"C:\\\\Users\\\\me\\\\big.bin\"",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	var rawTop map[string]json.RawMessage
	if err := json.Unmarshal(buf.Bytes(), &rawTop); err != nil {
		t.Fatal(err)
	}
	var largest []json.RawMessage
	if err := json.Unmarshal(rawTop["largest_files"], &largest); err != nil || len(largest) != 1 {
		t.Fatalf("largest_files: %v (%d rows)", err, len(largest))
	}
	if got := objectKeys(t, largest[0]); !equalStrings(got, []string{"bytes", "path"}) {
		t.Errorf("largest_files row keys = %v", got)
	}
	if !strings.Contains(out, "\""+NoteThresholdAboveFreeSpace+"\"") ||
		!strings.Contains(out, "\""+NoteCoverageGapElevation+"\"") ||
		!strings.Contains(out, "\""+NoteCloudRootPresent+"\"") {
		t.Errorf("agent_notes missing expected values:\n%s", out)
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

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestAgentNotesClosedEnum(t *testing.T) {
	empty := &scanner.Outcome{Results: []scanner.Result{}, Stats: scanner.Stats{}}
	one := &scanner.Outcome{Results: []scanner.Result{{Path: `C:\a`, Bytes: 1}}}
	cases := []struct {
		name string
		p    EnvelopeParams
		o    *scanner.Outcome
		want []string
	}{
		{"none", envelopeParams(), one, nil},
		{"empty", envelopeParams(), empty, []string{NoteResultsEmpty}},
		{"adminGap", EnvelopeParams{IsAdmin: true}, &scanner.Outcome{Stats: scanner.Stats{Inaccessible: 4, CloudPlaceholders: 1}}, []string{NoteResultsEmpty, NoteCloudRootPresent}},
		{"nonAdminGap", envelopeParams(), &scanner.Outcome{Results: []scanner.Result{{Path: `C:\a`, Bytes: 1}}, Stats: scanner.Stats{Inaccessible: 4}}, []string{NoteCoverageGapElevation}},
		{"threshold", EnvelopeParams{DiskSpaceKnown: true, DiskFreeBytes: 5, ThresholdBytes: 10}, empty, []string{NoteResultsEmpty, NoteThresholdAboveFreeSpace}},
	}
	for _, tc := range cases {
		env := MakeEnvelope(tc.p, StatusOK, "", tc.o)
		if !equalStrings(env.AgentNotes, tc.want) {
			t.Errorf("%s: notes = %v, want %v", tc.name, env.AgentNotes, tc.want)
		}
	}
}

func TestMaxRowsTruncatesTail(t *testing.T) {
	o := &scanner.Outcome{Results: []scanner.Result{
		{Path: `C:\a`, Bytes: 300},
		{Path: `C:\b`, Bytes: 200},
		{Path: `C:\c`, Bytes: 100},
	}}
	p := envelopeParams()
	p.MaxRows = 2
	env := MakeEnvelope(p, StatusOK, "", o)
	if len(env.Results) != 2 || !env.ResultsTruncated {
		t.Fatalf("results=%d truncated=%v", len(env.Results), env.ResultsTruncated)
	}
	if env.Results[0].Path != `C:\a` || env.Results[1].Path != `C:\b` {
		t.Errorf("tail (smallest) rows must be the ones removed: %+v", env.Results)
	}
	if !env.Complete {
		t.Error("--max-rows must not change complete semantics")
	}
	if env.Stats.HintedBytes != 0 {
		t.Errorf("hinted_bytes must cover the full result set, got %d", env.Stats.HintedBytes)
	}
	env = MakeEnvelope(p, StatusOK, "", &scanner.Outcome{Results: []scanner.Result{{Path: `C:\a`, Bytes: 1}}})
	if env.ResultsTruncated {
		t.Error("results_truncated must stay absent when nothing was cut")
	}
}

// canonicalMaxRows pairs with the payload budget (PRD §10.2, revised after
// FR-04 added ~100 B of hint tail to ~60% of rows). SKILL.md must carry the
// same value; the docs-contract test checks that.
const canonicalMaxRows = 800

// TestCanonicalPayloadBudget is the deterministic drill-tree assertion:
// at the canonical --max-rows value, a worst-case-ish envelope (100-char
// Windows paths, 60% hint coverage) must fit the 256 KiB context budget.
func TestCanonicalPayloadBudget(t *testing.T) {
	longPrefix := `C:\data\` + strings.Repeat("x", 40)
	results := make([]scanner.Result, canonicalMaxRows)
	for i := 0; i < canonicalMaxRows; i++ {
		var path string
		if i%5 < 3 { // 60% hit a catalog rule
			path = longPrefix + `\Users\me\AppData\Local\pip\Cache`
		} else {
			path = `C:\data\` + strings.Repeat("y", 50) + `\folder` + fmt.Sprint(i)
		}
		results[i] = scanner.Result{
			Path: path, Bytes: int64(canonicalMaxRows-i) * 1000, Files: int64(i), Denied: 0,
		}
	}
	p := envelopeParams()
	p.MaxRows = canonicalMaxRows
	p.DiskSpaceKnown = true
	p.DiskFreeBytes, p.DiskTotalBytes = 1, 2
	env := MakeEnvelope(p, StatusOK, "", &scanner.Outcome{Root: `C:\data`, Results: results})
	var buf bytes.Buffer
	if err := EnvelopeWriter(&buf, env); err != nil {
		t.Fatal(err)
	}
	if len(env.Results) != canonicalMaxRows {
		t.Fatalf("rows = %d, want %d", len(env.Results), canonicalMaxRows)
	}
	if buf.Len() > 262144 {
		t.Fatalf("canonical envelope = %d bytes, over the 262144 B context budget", buf.Len())
	}
	t.Logf("canonical envelope: %d rows, %d bytes", len(env.Results), buf.Len())
}

func TestReclaimableUsesFullResultsWhenTruncated(t *testing.T) {
	o := &scanner.Outcome{Results: []scanner.Result{
		{Path: `C:\Users\me\AppData\Local\pip\Cache`, Bytes: 300},
		{Path: `C:\Windows\Temp`, Bytes: 200},
		{Path: `C:\Users\me\Downloads`, Bytes: 100},
	}}
	p := envelopeParams()
	p.MaxRows = 1
	env := MakeEnvelope(p, StatusOK, "", o)
	if len(env.Results) != 1 || !env.ResultsTruncated {
		t.Fatalf("truncation = %d/%v", len(env.Results), env.ResultsTruncated)
	}
	if env.Reclaimable["package-cache"] != 300 || env.Reclaimable["temp"] != 200 {
		t.Errorf("reclaimable must cover the full result set, got %v", env.Reclaimable)
	}
	if _, ok := env.Reclaimable["downloads"]; ok {
		t.Error("investigate rows must not be reclaimable")
	}
}

func TestLargestFilesOmittedByDefault(t *testing.T) {
	env := MakeEnvelope(envelopeParams(), StatusOK, "", &scanner.Outcome{
		Results: []scanner.Result{{Path: `C:\a`, Bytes: 1}},
	})
	var buf bytes.Buffer
	if err := EnvelopeWriter(&buf, env); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "largest_files") {
		t.Errorf("largest_files must be omitted without --files-top:\n%s", buf.String())
	}
}

func TestNoDiskSpaceKeysWhenUnknown(t *testing.T) {
	var buf bytes.Buffer
	if err := EnvelopeWriter(&buf, MakeEnvelope(envelopeParams(), StatusOK, "", envelopeOutcome())); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, key := range []string{"\"disk_free_bytes\"", "\"disk_total_bytes\""} {
		if strings.Contains(out, key) {
			t.Errorf("unknown volume must omit %s:\n%s", key, out)
		}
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
