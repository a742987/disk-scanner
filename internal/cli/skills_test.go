package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	diskscanner "github.com/a742987/disk-scanner"
	"github.com/a742987/disk-scanner/internal/skillfmt"
)

func TestSkillsEmitCLI(t *testing.T) {
	for _, format := range skillfmt.Names() {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"skills", "emit", "--format", format}, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%s: exit %d, stderr %s", format, code, stderr.String())
		}
		want, err := skillfmt.Render(diskscanner.SkillMarkdown(), format)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(stdout.Bytes(), want) {
			t.Errorf("%s: CLI output differs from renderer", format)
		}
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"skills", "emit", "--format=claude"}, &stdout, &stderr); code != ExitOK {
		t.Errorf("--format=claude exit = %d", code)
	}
	for _, bad := range [][]string{
		{"skills"},
		{"skills", "emit"},
		{"skills", "emit", "--format", "nope"},
		{"skills", "emit", "--format"},
		{"skills", "emit", "--format", "claude", "extra"},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := Run(bad, &stdout, &stderr); code != ExitUsage {
			t.Errorf("%v exit = %d, want 2", bad, code)
		}
	}
}

func TestSkillsSchemaMapping(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"schema", "--json"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("schema exit = %d", code)
	}
	var doc map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	formats := doc["skills_formats"].(map[string]any)
	var names []string
	for _, f := range formats["formats"].([]any) {
		names = append(names, f.(map[string]any)["name"].(string))
	}
	if strings.Join(names, ",") != strings.Join(skillfmt.Names(), ",") {
		t.Errorf("formats = %v, want %v", names, skillfmt.Names())
	}
	var harnesses []string
	for _, h := range formats["detection"].([]any) {
		harnesses = append(harnesses, h.(map[string]any)["harness"].(string))
	}
	if strings.Join(harnesses, ",") != "claude,codex,cursor" {
		t.Errorf("detection = %v", harnesses)
	}
}

func TestSetupAutoInstallsAllDetectedHarnesses(t *testing.T) {
	home := isolatedHome(t)
	for _, dir := range []string{".claude", ".codex", ".cursor"} {
		if err := os.Mkdir(filepath.Join(home, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"setup"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("setup exit = %d, stderr %s", code, stderr.String())
	}
	for _, want := range []string{"harness: claude", "harness: codex", "harness: cursor"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("setup output missing %q:\n%s", want, stdout.String())
		}
	}

	claudePath := filepath.Join(home, ".claude", "skills", "disk-scanner", "SKILL.md")
	codexPath := filepath.Join(home, ".codex", "skills", "disk-scanner", "SKILL.md")
	cursorPath := filepath.Join(home, ".cursor", "rules", "disk-scanner.mdc")
	checkFile := func(path, format string) {
		t.Helper()
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		want, err := skillfmt.Render(diskscanner.SkillMarkdown(), format)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s does not match %s format", path, format)
		}
	}
	checkFile(claudePath, skillfmt.FormatClaude)
	checkFile(codexPath, skillfmt.FormatCodex)
	checkFile(cursorPath, skillfmt.FormatCursor)

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"setup"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("second setup exit = %d", code)
	}
	if n := strings.Count(stdout.String(), "already current"); n != 3 {
		t.Errorf("second setup current count = %d, want 3:\n%s", n, stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"setup", "--check", "--json"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("check exit = %d, stderr %s", code, stderr.String())
	}
	var rep checkReport
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if !rep.AllOK || rep.Checks[2].Name != "skill" || rep.Checks[2].Status != checkOK {
		t.Errorf("check = %+v", rep)
	}
	for _, path := range []string{claudePath, codexPath, cursorPath} {
		if !strings.Contains(rep.Checks[2].Detail, path) {
			t.Errorf("skill detail missing %s: %s", path, rep.Checks[2].Detail)
		}
	}
	if !strings.Contains(rep.Environment.Harness.Detail, "claude") ||
		!strings.Contains(rep.Environment.Harness.Detail, "codex") ||
		!strings.Contains(rep.Environment.Harness.Detail, "cursor") {
		t.Errorf("environment harness = %+v", rep.Environment.Harness)
	}

	// One stale target must fail the aggregate check.
	if err := os.WriteFile(codexPath, []byte("# stale\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"setup", "--check", "--json"}, &stdout, &stderr); code != ExitPartial {
		t.Fatalf("stale check exit = %d, want 1", code)
	}
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.AllOK || rep.Checks[2].Status != checkFail || !strings.Contains(rep.Checks[2].Detail, "codex: outdated") {
		t.Errorf("stale check = %+v", rep)
	}
}

func TestSetupExplicitHarnessCreatesRoot(t *testing.T) {
	home := isolatedHome(t)
	for _, tc := range []struct{ agent, rel string }{
		{"codex", filepath.Join(".codex", "skills", "disk-scanner", "SKILL.md")},
		{"cursor", filepath.Join(".cursor", "rules", "disk-scanner.mdc")},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"setup", "--agent", tc.agent}, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%s setup exit = %d, stderr %s", tc.agent, code, stderr.String())
		}
		if _, err := os.Stat(filepath.Join(home, tc.rel)); err != nil {
			t.Errorf("%s target missing: %v", tc.agent, err)
		}
	}
}
