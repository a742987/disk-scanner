package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	diskscanner "github.com/a742987/disk-scanner"
)

// isolatedHome redirects every home-dependent lookup (USERPROFILE on
// Windows, HOME elsewhere) plus CLAUDE_CONFIG_DIR into a temp dir so the
// test never touches the real ~/.claude.
func isolatedHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CURSOR_HOME", "")
	return home
}

func TestParseSetup(t *testing.T) {
	act, o, err := Parse([]string{"setup", "--check", "--json", "--agent", "claude"})
	if err != nil || act != actionSetup || !o.SetupCheck || !o.SetupJSON || o.SetupAgent != "claude" {
		t.Fatalf("setup parse: act=%v err=%v o=%+v", act, err, o)
	}
	if _, o, err := Parse([]string{"--verbose", "setup", "--print-bin-dir"}); err != nil || !o.SetupPrintBinDir {
		t.Fatalf("setup after flags: err=%v o=%+v", err, o)
	}
	for _, bad := range [][]string{
		{"setup", "--nope"},
		{"setup", "junk"},
		{"setup", "--agent", "elvish"},
		{"setup", "--json"},      // --json without --check
		{"setup", "--agent"},     // missing value
		{"setup", "--skill-dir"}, // missing value
	} {
		if _, _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%v): want error", bad)
		}
	}
}

func TestSetupPrintBinDir(t *testing.T) {
	isolatedHome(t)
	t.Setenv("LOCALAPPDATA", filepath.Join(t.TempDir(), "LocalAppData"))
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"setup", "--print-bin-dir"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit = %d, stderr %s", code, stderr.String())
	}
	dir := strings.TrimSpace(stdout.String())
	if dir == "" || strings.Contains(dir, `\\?\`) {
		t.Errorf("bin dir = %q", dir)
	}
}

func TestSetupInstallAndCheck(t *testing.T) {
	home := isolatedHome(t)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude-config"))
	var stdout, stderr bytes.Buffer

	// auto-install lands under the configured harness dir
	if code := Run([]string{"setup"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("setup exit = %d, stderr %s", code, stderr.String())
	}
	target := filepath.Join(home, "claude-config", "skills", "disk-scanner", "SKILL.md")
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("skill not installed: %v", err)
	}
	if !bytes.Equal(raw, diskscanner.SkillMarkdown()) {
		t.Error("installed skill differs from the embedded bytes")
	}

	// idempotent: re-run reports current, still byte-identical
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"setup"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("second setup: %d %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "already current") {
		t.Errorf("second setup should report current: %s", stdout.String())
	}

	// --check --json passes, with a stable machine shape
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"setup", "--check", "--json"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("check exit = %d, out=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	var rep checkReport
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("check output not JSON: %v\n%s", err, stdout.String())
	}
	if rep.SchemaVersion != 1 || rep.Tool != toolName || !rep.AllOK || len(rep.Checks) != 3 {
		t.Errorf("check report = %+v", rep)
	}
	for _, c := range rep.Checks {
		if c.Status != checkOK {
			t.Errorf("check %s = %s (%s), want ok", c.Name, c.Status, c.Detail)
		}
	}
	if !strings.HasPrefix(stdout.String(), "{\n  \"schema_version\": 1,\n  \"tool\"") {
		t.Errorf("check JSON key order drifted:\n%.100s", stdout.String())
	}

	// a drifted skill file fails the check until setup upgrades it
	if err := os.WriteFile(target, []byte("# stale\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"setup", "--check"}, &stdout, &stderr); code != ExitPartial {
		t.Fatalf("stale skill exit = %d, want 1; out=%s", code, stdout.String())
	}
	if !strings.Contains(stderr.String(), "FAILED") {
		t.Errorf("human check missing failure banner: %s", stderr.String())
	}
	stdout.Reset()
	if code := Run([]string{"setup"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("repair setup: %d", code)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"setup", "--check", "--json"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("post-repair check exit = %d, stderr %s", code, stderr.String())
	}
}

func TestSetupSkillDirAndNone(t *testing.T) {
	isolatedHome(t)
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"setup", "--skill-dir", dir}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("--skill-dir exit = %d: %s", code, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "disk-scanner", "SKILL.md")); err != nil {
		t.Errorf("--skill-dir layout: %v", err)
	}
	if !strings.Contains(stdout.String(), "harness: custom") {
		t.Errorf("missing harness label: %s", stdout.String())
	}

	// --agent none skips the skill install by design
	isolatedHome(t)
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"setup", "--agent", "none"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("--agent none exit = %d", code)
	}
	if !strings.Contains(stdout.String(), "skipped") {
		t.Errorf("--agent none output = %s", stdout.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"setup", "--check", "--json", "--agent", "none"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("--agent none check exit = %d, want 0 (skip counts green); out=%s", code, stdout.String())
	}
	var rep checkReport
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Checks[2].Status != checkSkip {
		t.Errorf("skill check = %+v, want skip", rep.Checks[2])
	}

	// auto with NO harness anywhere: guidance + exit 1 (never a silent ok)
	empty := isolatedHome(t)
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"setup"}, &stdout, &stderr); code != ExitPartial {
		t.Fatalf("no-harness setup exit = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "--skill-dir") {
		t.Errorf("missing guidance: %s", stderr.String())
	}
	_ = empty
}

func TestSetupNoHarnessCheckFails(t *testing.T) {
	isolatedHome(t)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"setup", "--check", "--json"}, &stdout, &stderr); code != ExitPartial {
		t.Fatalf("no-harness check exit = %d, want 1", code)
	}
	var rep checkReport
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.AllOK || rep.Checks[0].Status != checkOK || rep.Checks[1].Status != checkOK || rep.Checks[2].Status != checkFail {
		t.Errorf("report = %+v", rep)
	}
}

// Setup must never leak the internal extended-length prefix (invariant #1)
// even though it writes under normalized-style user dirs.
func TestSetupOutputClean(t *testing.T) {
	home := isolatedHome(t)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "ccfg"))
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"setup"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if code := Run([]string{"setup", "--check", "--json"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("check exit %d: %s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), `\\?\`) || strings.Contains(stderr.String(), `\\?\`) {
		t.Errorf("extended-length prefix leaked in setup output:\n%s%s", stdout.String(), stderr.String())
	}
}
