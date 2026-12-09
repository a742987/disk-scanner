package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/a742987/disk-scanner/internal/report"
	"github.com/a742987/disk-scanner/internal/scanner"
	"github.com/a742987/disk-scanner/internal/win"
)

func TestParseMaxRows(t *testing.T) {
	_, o, err := Parse([]string{"--max-rows", "800"})
	if err != nil || o.MaxRows != 800 {
		t.Fatalf("max-rows parse: %v %+v", err, o)
	}
	if _, o, _ := Parse(nil); o.MaxRows != 0 {
		t.Errorf("default max-rows = %d, want 0 (unlimited)", o.MaxRows)
	}
	for _, bad := range [][]string{{"--max-rows", "-1"}, {"--max-rows", "x"}, {"--max-rows"}} {
		if _, _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%v): want error", bad)
		}
	}
}

func TestParseMode(t *testing.T) {
	for _, mode := range []string{"normal", "elevated"} {
		_, o, err := Parse([]string{"--mode", mode})
		if err != nil || o.Mode != mode {
			t.Fatalf("--mode %s: %v %+v", mode, err, o)
		}
	}
	for _, bad := range [][]string{
		{"--mode"}, {"--mode", "x"},
		{"--mode", "normal", "--allow-non-admin"},
		{"--mode", "elevated", "--elevate"},
	} {
		if _, _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%v): want error", bad)
		}
	}
}

func TestModeNormalRunsWithoutAdmin(t *testing.T) {
	stubAdmin(t, false)
	stubCanElevate(t, true)
	tree := makeTree(t)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{tree, "--min-size", "1B", "--workers", "1", "--mode", "normal", "--report", "-"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("mode normal exit = %d, stderr %s", code, stderr.String())
	}
	var env map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("mode normal envelope: %v", err)
	}
}

func TestReplaceDashReport(t *testing.T) {
	out, ok := replaceDashReport([]string{"C:\\", "--report", "-", "--timeout", "1m"}, "C:\\tmp\\r.json")
	if !ok || out[2] != "C:\\tmp\\r.json" || out[0] != "C:\\" || out[3] != "--timeout" {
		t.Errorf("split form: ok=%v %v", ok, out)
	}
	out, ok = replaceDashReport([]string{"--report=-"}, "r.json")
	if !ok || out[0] != "--report=r.json" {
		t.Errorf("equals form: ok=%v %v", ok, out)
	}
	if _, ok := replaceDashReport([]string{"--report", "file.json"}, "r.json"); ok {
		t.Error("file report must not be treated as a relay")
	}
}

func TestElevatedModeRelay(t *testing.T) {
	stubAdmin(t, false)
	stubCanElevate(t, true)
	t.Setenv("DISK_SCANNER_NONINTERACTIVE", "")
	tree := makeTree(t)
	prevWait := elevateWaitFunc
	t.Cleanup(func() { elevateWaitFunc = prevWait })

	var stdout, stderr bytes.Buffer
	called := 0
	var gotArgs []string
	elevateWaitFunc = func(exe string, args []string) (int, error) {
		called++
		gotArgs = append([]string(nil), args...)
		path := ""
		for i := 0; i < len(args); i++ {
			if args[i] == "--report" && i+1 < len(args) {
				path = args[i+1]
			}
		}
		if path == "" || path == "-" {
			t.Fatalf("child report not redirected: %v", args)
		}
		if err := os.WriteFile(path, []byte(`{"schema_version":2,"relayed":true}`), 0o644); err != nil {
			t.Fatal(err)
		}
		return ExitOK, nil
	}
	code := Run([]string{tree, "--min-size", "1B", "--workers", "1", "--mode", "elevated", "--report", "-"}, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("elevated exit = %d, stderr %s", code, stderr.String())
	}
	if called != 1 {
		t.Fatalf("elevate wait called %d times", called)
	}
	if !strings.Contains(stdout.String(), `"relayed":true`) || !strings.HasSuffix(stdout.String(), "\n") {
		t.Errorf("relayed stdout = %q", stdout.String())
	}
	if len(gotArgs) < 2 || gotArgs[0] != tree {
		t.Errorf("child args lost the root: %v", gotArgs)
	}

	// A declined UAC prompt is exit 3 and emits nothing.
	stdout.Reset()
	stderr.Reset()
	elevateWaitFunc = func(string, []string) (int, error) { return 0, errors.New("declined at the UAC prompt") }
	if code := Run([]string{tree, "--mode", "elevated", "--report", "-"}, &stdout, &stderr); code != ExitAdmin {
		t.Fatalf("declined exit = %d, want 3", code)
	}
	if stdout.Len() != 0 || !strings.Contains(stderr.String(), "declined") {
		t.Errorf("declined output = %q / %q", stdout.String(), stderr.String())
	}

	// Headless sessions never reach the wait seam.
	called = 0
	stubCanElevate(t, false)
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{tree, "--mode", "elevated", "--report", "-"}, &stdout, &stderr); code != ExitAdmin {
		t.Fatalf("headless exit = %d, want 3", code)
	}
	if called != 0 {
		t.Error("headless elevation must not launch a child")
	}
	if !strings.Contains(stderr.String(), "interactive desktop") {
		t.Errorf("headless guidance missing: %s", stderr.String())
	}

	// Only --report - can be relayed.
	stubCanElevate(t, true)
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{tree, "--mode", "elevated", "--csv", "-"}, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("csv stream exit = %d, want 2", code)
	}
}

func TestParseFilesTop(t *testing.T) {
	_, o, err := Parse([]string{"--files-top", "20"})
	if err != nil || o.FilesTop != 20 {
		t.Fatalf("files-top parse: %v %+v", err, o)
	}
	if _, o, _ := Parse(nil); o.FilesTop != 0 {
		t.Errorf("default files-top = %d, want 0 (off)", o.FilesTop)
	}
	for _, bad := range [][]string{{"--files-top", "-1"}, {"--files-top", "x"}, {"--files-top"}} {
		if _, _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%v): want error", bad)
		}
	}
}

func TestFilesTopIntegration(t *testing.T) {
	stubAdmin(t, true)
	tree := t.TempDir()
	for i, size := range []int{100, 500, 300} {
		name := filepath.Join(tree, fmt.Sprintf("f%d.bin", i))
		if err := os.WriteFile(name, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{tree, "--min-size", "1B", "--workers", "1", "--files-top", "2", "--report", "-"}, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr %s", code, stderr.String())
	}
	var env map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	files, ok := env["largest_files"].([]any)
	if !ok || len(files) != 2 {
		t.Fatalf("largest_files = %v", env["largest_files"])
	}
	first := files[0].(map[string]any)
	second := files[1].(map[string]any)
	if first["bytes"] != float64(500) || second["bytes"] != float64(300) {
		t.Errorf("largest_files order = %v", files)
	}
}

func TestParseControlSubcommands(t *testing.T) {
	act, o, err := Parse([]string{"disks", "--json"})
	if err != nil || act != actionDisks || !o.DisksJSON {
		t.Fatalf("disks parse: %v %+v %v", act, o, err)
	}
	act, o, err = Parse([]string{"schema", "--json"})
	if err != nil || act != actionSchema || !o.SchemaJSON {
		t.Fatalf("schema parse: %v %+v %v", act, o, err)
	}
	if _, _, err := Parse([]string{"schema"}); err == nil {
		t.Error("schema without --json must be a usage error")
	}
	if _, _, err := Parse([]string{"disks", "--nope"}); err == nil {
		t.Error("disks --nope must be a usage error")
	}
}

// stubVolumes injects the synthetic volume set from FR-02's acceptance test.
func stubVolumes(t *testing.T, vols []win.VolumeInfo) {
	t.Helper()
	prev := volumesFunc
	volumesFunc = func() ([]win.VolumeInfo, error) { return vols, nil }
	t.Cleanup(func() { volumesFunc = prev })
}

func TestDisksJSON(t *testing.T) {
	stubAdmin(t, false)
	stubVolumes(t, []win.VolumeInfo{
		{Path: `C:\`, Type: win.VolumeFixed},
		{Path: `E:\`, Type: win.VolumeRemovable},
		{Path: `N:\`, Type: win.VolumeNetwork},
		{Path: `Z:\`, Type: win.VolumeOther},
	})
	prevSpace := diskSpaceFunc
	dead := make(chan struct{})
	finished := make(chan struct{}, 1)
	diskSpaceFunc = func(path string) (int64, int64, error) {
		if strings.HasPrefix(path, `Z:`) {
			<-dead // simulate a hung/dead volume
			finished <- struct{}{}
			return 0, 0, os.ErrDeadlineExceeded
		}
		return 1000, 4000, nil
	}
	t.Cleanup(func() {
		close(dead)
		<-finished // join the leaked probe before restoring the seam (race detector)
		diskSpaceFunc = prevSpace
	})
	prevTimeout := volumeTimeout
	volumeTimeout = 20 * time.Millisecond
	t.Cleanup(func() { volumeTimeout = prevTimeout })

	var stdout, stderr bytes.Buffer
	code := Run([]string{"disks", "--json"}, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("disks exit = %d, stderr %s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), `\\?\`) {
		t.Error("disks output leaked the extended-length prefix")
	}
	if !strings.HasPrefix(stdout.String(), "{\n  \"schema_version\": 1,\n  \"tool\": \"disk-scanner\",\n  \"version\":") {
		t.Errorf("disks key order drifted:\n%.120s", stdout.String())
	}
	if got, want := objectKeysOf(t, stdout.Bytes()), []string{"schema_version", "tool", "version", "volumes"}; !equalKeyList(got, want) {
		t.Errorf("disks top-level keys = %v, want %v", got, want)
	}
	var rawTop map[string]json.RawMessage
	if err := json.Unmarshal(stdout.Bytes(), &rawTop); err != nil {
		t.Fatal(err)
	}
	var rawVolumes []json.RawMessage
	if err := json.Unmarshal(rawTop["volumes"], &rawVolumes); err != nil || len(rawVolumes) == 0 {
		t.Fatalf("volumes: %v", err)
	}
	if got, want := objectKeysOf(t, rawVolumes[0]), []string{"path", "type", "total_bytes", "free_bytes", "needs_elevation"}; !equalKeyList(got, want) {
		t.Errorf("volume keys = %v, want %v", got, want)
	}
	var rep disksReport
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("disks JSON: %v\n%s", err, stdout.String())
	}
	if len(rep.Volumes) != 4 {
		t.Fatalf("volumes = %d, want 4", len(rep.Volumes))
	}
	wantTypes := []string{win.VolumeFixed, win.VolumeRemovable, win.VolumeNetwork, win.VolumeOther}
	for i, v := range rep.Volumes {
		if v.Type != wantTypes[i] {
			t.Errorf("volume %d type = %q, want %q", i, v.Type, wantTypes[i])
		}
		if i < 3 {
			if v.TotalBytes == nil || v.FreeBytes == nil || *v.FreeBytes != 1000 || *v.TotalBytes != 4000 {
				t.Errorf("volume %d space = %+v", i, v)
			}
			if v.Error != "" {
				t.Errorf("volume %d unexpected error %q", i, v.Error)
			}
		}
	}
	z := rep.Volumes[3]
	if z.Error == "" {
		t.Error("hung volume must inline an error, not omit the row")
	}
	if z.TotalBytes != nil || z.FreeBytes != nil {
		t.Error("failed volume must omit byte fields instead of reporting zero")
	}
	if !rep.Volumes[0].NeedsElevation || rep.Volumes[1].NeedsElevation {
		t.Errorf("needs_elevation fixed/removable = %v/%v, want true/false",
			rep.Volumes[0].NeedsElevation, rep.Volumes[1].NeedsElevation)
	}
}

func TestSchemaJSON(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"schema", "--json"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("schema exit = %d: %s", code, stderr.String())
	}
	if !strings.HasPrefix(stdout.String(), "{\n  \"schema_version\": 1,\n  \"tool\": \"disk-scanner\",\n  \"version\":") {
		t.Errorf("schema key order drifted:\n%.120s", stdout.String())
	}
	wantTop := []string{
		"schema_version", "tool", "version", "envelope", "disks", "setup_check",
		"schema", "flags", "setup_flags", "subcommands", "exit_codes",
		"agent_notes", "catalog", "skills_formats", "permission_modes",
	}
	if got := objectKeysOf(t, stdout.Bytes()); !equalKeyList(got, wantTop) {
		t.Errorf("schema top-level key order = %v, want %v", got, wantTop)
	}
	var doc map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("schema JSON: %v", err)
	}
	for _, key := range []string{"envelope", "disks", "setup_check", "schema", "flags", "setup_flags", "subcommands", "exit_codes", "agent_notes", "catalog"} {
		if _, ok := doc[key]; !ok {
			t.Errorf("schema missing top-level %q", key)
		}
	}
	envelope := doc["envelope"].(map[string]any)
	fields := envelope["fields"].([]any)
	if len(fields) != len(report.EnvelopeFields()) {
		t.Errorf("schema envelope fields = %d, code fields = %d", len(fields), len(report.EnvelopeFields()))
	}
	// Every field the encoder actually emits must be registered under its
	// exact name and position. This fixture deliberately triggers every
	// optional key: non-ok status, truncation, notes and disk facts.
	p := report.EnvelopeParams{
		Tool: toolName, Version: Version(), Root: `C:\x`,
		ThresholdBytes: 1 << 30, Workers: 1, IsAdmin: false,
		DiskSpaceKnown: true, DiskFreeBytes: 1, DiskTotalBytes: 2,
		MaxRows: 1,
	}
	o := scanner.Outcome{
		Root: `C:\x`,
		Results: []scanner.Result{
			{Path: `C:\x\y`, Bytes: 10, Files: 1},
			{Path: `C:\Users\me\AppData\Local\pip\Cache`, Bytes: 5, Files: 1},
		},
		LargestFiles: []scanner.FileEntry{{Path: `C:\x\big.bin`, Bytes: 5}},
		Stats:        scanner.Stats{DirsSeen: 2, DirsScanned: 1, FilesSeen: 2, Inaccessible: 1, CloudPlaceholders: 1},
		Elapsed:      time.Second,
	}
	env := report.MakeEnvelope(p, report.StatusTimeout, "context deadline exceeded", &o)
	var buf bytes.Buffer
	if err := report.EnvelopeWriter(&buf, env); err != nil {
		t.Fatal(err)
	}
	var actual map[string]json.RawMessage
	if err := json.Unmarshal(buf.Bytes(), &actual); err != nil {
		t.Fatal(err)
	}
	registered := map[string]bool{}
	for _, f := range fields {
		fm := f.(map[string]any)
		registered[fm["name"].(string)] = true
	}
	for key := range actual {
		if !registered[key] {
			t.Errorf("envelope key %q is not registered in schema --json", key)
		}
	}
	for _, f := range fields {
		fm := f.(map[string]any)
		if _, ok := actual[fm["name"].(string)]; !ok {
			t.Errorf("registered envelope field %q never appears in a full fixture", fm["name"])
		}
	}
	// Nested tables must be registered too (stats and results[] rows).
	var nestedStats map[string]json.RawMessage
	if err := json.Unmarshal(actual["stats"], &nestedStats); err != nil {
		t.Fatal(err)
	}
	statsRegistered := map[string]bool{}
	for _, f := range envelope["stats_fields"].([]any) {
		statsRegistered[f.(map[string]any)["name"].(string)] = true
	}
	for key := range nestedStats {
		if !statsRegistered[key] {
			t.Errorf("stats key %q not registered in schema --json", key)
		}
	}
	var nestedRows []map[string]json.RawMessage
	if err := json.Unmarshal(actual["results"], &nestedRows); err != nil {
		t.Fatal(err)
	}
	rowRegistered := map[string]bool{}
	for _, f := range envelope["row_fields"].([]any) {
		rowRegistered[f.(map[string]any)["name"].(string)] = true
	}
	for _, row := range nestedRows {
		for key := range row {
			if !rowRegistered[key] {
				t.Errorf("results[] key %q not registered in schema --json", key)
			}
		}
	}
	var largestRows []map[string]json.RawMessage
	if err := json.Unmarshal(actual["largest_files"], &largestRows); err != nil {
		t.Fatal(err)
	}
	largestRegistered := map[string]bool{}
	for _, f := range envelope["largest_file_fields"].([]any) {
		largestRegistered[f.(map[string]any)["name"].(string)] = true
	}
	for _, row := range largestRows {
		for key := range row {
			if !largestRegistered[key] {
				t.Errorf("largest_files[] key %q not registered in schema --json", key)
			}
		}
	}

	flags := doc["flags"].([]any)
	if len(flags) != len(flagDefs) {
		t.Errorf("schema flags = %d, code flags = %d", len(flags), len(flagDefs))
	}
	found := false
	for _, f := range flags {
		if f.(map[string]any)["name"] == "max-rows" {
			found = true
		}
	}
	if !found {
		t.Error("schema flags missing --max-rows")
	}
	subs := doc["subcommands"].([]any)
	var names []string
	for _, s := range subs {
		names = append(names, s.(map[string]any)["name"].(string))
	}
	for _, want := range []string{"completion", "setup", "disks", "schema", "__complete"} {
		joined := strings.Join(names, ",")
		if !strings.Contains(joined, want) {
			t.Errorf("subcommands %v missing %q", names, want)
		}
	}
	notes := doc["agent_notes"].([]any)
	if len(notes) != 4 {
		t.Errorf("agent_notes enum = %v, want 4 values", notes)
	}
	cat := doc["catalog"].(map[string]any)
	if len(cat["rules"].([]any)) < 80 {
		t.Errorf("catalog rules in schema = %d, want >= 80", len(cat["rules"].([]any)))
	}
	skills := doc["skills_formats"].(map[string]any)
	if len(skills["formats"].([]any)) != 5 || len(skills["detection"].([]any)) != 3 {
		t.Errorf("skills_formats = %v", skills)
	}
	modes := doc["permission_modes"].([]any)
	if len(modes) != 2 || modes[0].(map[string]any)["name"] != "normal" || modes[1].(map[string]any)["name"] != "elevated" {
		t.Errorf("permission_modes = %v", modes)
	}
	dc := doc["disks"].(map[string]any)
	volumes := dc["volume_fields"].([]any)
	if len(volumes) != 6 {
		t.Errorf("disks volume_fields = %d, want 6", len(volumes))
	}
	setup := doc["setup_check"].(map[string]any)
	if _, ok := setup["environment_fields"]; !ok {
		t.Error("setup_check schema missing environment_fields")
	}
}

// objectKeysOf returns the key order of one JSON object.
func objectKeysOf(t *testing.T, raw []byte) []string {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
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

func equalKeyList(a, b []string) bool {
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

func TestMaxRowsIntegration(t *testing.T) {
	stubAdmin(t, true)
	tree := t.TempDir()
	for _, name := range []string{"a", "b", "c"} {
		dir := filepath.Join(tree, name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "f.bin"), make([]byte, 100), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{tree, "--min-size", "1B", "--workers", "1", "--max-rows", "1", "--report", "-"}, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr %s", code, stderr.String())
	}
	var env map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if got := len(env["results"].([]any)); got != 1 {
		t.Errorf("results = %d, want 1", got)
	}
	if env["results_truncated"] != true || env["complete"] != true {
		t.Errorf("truncated/complete = %v/%v", env["results_truncated"], env["complete"])
	}
}

func TestSetupEnvironment(t *testing.T) {
	home := isolatedHome(t)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "ccfg"))
	stubAdmin(t, false)
	stubCanElevate(t, true)
	t.Setenv("DISK_SCANNER_NONINTERACTIVE", "YES")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"setup"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("setup exit = %d: %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"setup", "--check", "--json"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("check exit = %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "\"checks\": [") ||
		strings.Index(stdout.String(), "\"checks\": [") > strings.Index(stdout.String(), "\"environment\": {") {
		t.Errorf("environment must follow checks:\n%.400s", stdout.String())
	}
	var rep checkReport
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	env := rep.Environment
	if env.IsAdmin || !env.HasConsole || !env.Headless {
		t.Errorf("environment flags = admin %v console %v headless %v", env.IsAdmin, env.HasConsole, env.Headless)
	}
	if env.LongPathPolicy == "" || env.BinDir == "" || env.Harness.Status != checkOK {
		t.Errorf("environment = %+v", env)
	}
	if env.AdminRemedy == "" {
		t.Error("non-admin environment must carry a relayable remedy")
	}
	if env.SkillsRoot == "" {
		t.Error("skills_root missing for a detected harness")
	}
	if env.BinDirWritable.Status == "" || env.BinDirOnPath.Status == "" {
		t.Errorf("bin dir checks incomplete: %+v / %+v", env.BinDirWritable, env.BinDirOnPath)
	}
	if !rep.AllOK {
		t.Error("environment is informational and must not flip all_ok")
	}
	// Key order is part of the machine contract (PRD FR-10).
	last := -1
	for _, key := range []string{`"schema_version"`, `"tool"`, `"version"`, `"all_ok"`, `"checks"`, `"environment"`} {
		idx := strings.Index(stdout.String(), key)
		if idx <= last {
			t.Fatalf("check report key order drifted at %s:\n%.300s", key, stdout.String())
		}
		last = idx
	}
	last = -1
	for _, key := range []string{
		`"is_admin"`, `"has_console"`, `"headless"`, `"long_path_policy"`,
		`"harness"`, `"skills_root"`, `"bin_dir"`, `"bin_dir_writable"`,
		`"bin_dir_on_path"`, `"admin_remedy"`,
	} {
		idx := strings.Index(stdout.String(), key)
		if idx <= last {
			t.Fatalf("environment key order drifted at %s:\n%.500s", key, stdout.String())
		}
		last = idx
	}
}
