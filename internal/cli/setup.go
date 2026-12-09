package cli

// The `setup` subcommand (docs/ROADMAP.md P1): "download one file, run one
// setup". The SKILL.md that ships inside THIS binary (root package
// diskscanner, go:embed) is written to the detected agent harness's skills
// directory, byte-identical, so the agent contract can never drift from the
// executable. `setup --check --json` turns the INSTALL.md completion
// checklist into one machine-verifiable command.
//
// Red lines (ROADMAP §5): never elevates, never prompts, writes only under
// user directories, never edits the system PATH.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	diskscanner "github.com/a742987/disk-scanner"
	"github.com/a742987/disk-scanner/internal/report"
	"github.com/a742987/disk-scanner/internal/scanner"
	"github.com/a742987/disk-scanner/internal/win"
)

// setupFlagDefs feeds --help prose and the __complete protocol. These are
// subcommand-local and deliberately NOT in flagDefs (scan parsing).
var setupFlagDefs = []flagDef{
	{"agent", true, "harness to target: auto|claude|none"},
	{"skill-dir", true, "explicit skills root (writes DIR/disk-scanner/SKILL.md)"},
	{"check", false, "verify the install: binary, envelope smoke, skill"},
	{"json", false, "with --check: JSON status on stdout"},
	{"print-bin-dir", false, "print the recommended user bin directory"},
}

// checkReport is the `setup --check --json` contract. Field order IS the
// emitted key order; consumers (agents) rely on it being stable.
// `environment` is appended after `checks` and never changes all_ok: the
// checks answer "is it installed", the environment answers "why might it
// not work here" (FR-10, absorbing the former doctor idea).
type checkReport struct {
	SchemaVersion int               `json:"schema_version"`
	Tool          string            `json:"tool"`
	Version       string            `json:"version"`
	AllOK         bool              `json:"all_ok"`
	Checks        []checkEntry      `json:"checks"`
	Environment   environmentReport `json:"environment"`
}

type checkEntry struct {
	Name   string `json:"name"`
	Status string `json:"status"` // ok | fail | skip
	Detail string `json:"detail"`
}

// environmentReport reuses the checkEntry vocabulary for its qualitative
// items while keeping the named facts (admin/console/headless/policy) as
// plain values agents can branch on without parsing prose.
type environmentReport struct {
	IsAdmin        bool       `json:"is_admin"`
	HasConsole     bool       `json:"has_console"`
	Headless       bool       `json:"headless"`
	LongPathPolicy string     `json:"long_path_policy"`
	Harness        checkEntry `json:"harness"`
	SkillsRoot     string     `json:"skills_root"`
	BinDir         string     `json:"bin_dir"`
	BinDirWritable checkEntry `json:"bin_dir_writable"`
	BinDirOnPath   checkEntry `json:"bin_dir_on_path"`
	AdminRemedy    string     `json:"admin_remedy,omitempty"`
}

const (
	checkOK   = "ok"
	checkFail = "fail"
	checkSkip = "skip"
)

func runSetup(o *Options, stdout, stderr io.Writer) int {
	if o.SetupPrintBinDir {
		fmt.Fprintln(stdout, binDir())
		return ExitOK
	}
	if o.SetupCheck {
		return setupCheck(o, stdout, stderr)
	}

	if o.SetupAgent == "none" && o.SetupSkillDir == "" {
		fmt.Fprintln(stdout, "Skill install skipped (--agent none); binary check still runs via setup --check.")
		return ExitOK
	}
	target, harness := skillTarget(o)
	if target == "" {
		fmt.Fprintln(stderr, "disk-scanner setup: no supported agent harness detected (no CLAUDE_CONFIG_DIR, no ~/.claude).")
		fmt.Fprintln(stderr, "Install the skill explicitly: disk-scanner setup --skill-dir DIR (see INSTALL.md §3).")
		return ExitPartial
	}
	action, err := writeSkillFile(target)
	if err != nil {
		fmt.Fprintf(stderr, "disk-scanner setup: %v\n", err)
		return ExitPartial
	}
	fmt.Fprintf(stdout, "Skill %s: %s (harness: %s, %d bytes, version-locked to this binary)\n",
		action, target, harness, len(diskscanner.SkillMarkdown()))
	fmt.Fprintln(stdout, "Verify anytime with: disk-scanner setup --check --json")
	return ExitOK
}

// setupCheck verifies the three INSTALL.md completion criteria: the binary
// runs, the v2 envelope path works end to end, and the skill file matches
// this binary's embedded copy byte for byte.
func setupCheck(o *Options, stdout, stderr io.Writer) int {
	checks := []checkEntry{
		checkBinary(),
		checkEnvelope(),
		checkSkill(o),
	}
	allOK := true
	for _, c := range checks {
		if c.Status == checkFail {
			allOK = false
		}
	}
	if o.SetupJSON {
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(checkReport{
			SchemaVersion: 1, Tool: toolName, Version: Version(),
			AllOK: allOK, Checks: checks, Environment: buildEnvironment(o),
		}); err != nil {
			fmt.Fprintf(stderr, "disk-scanner setup: writing check: %v\n", err)
			return ExitPartial
		}
	} else {
		for _, c := range checks {
			fmt.Fprintf(stdout, "%-4s %-9s %s\n", strings.ToUpper(c.Status), c.Name, c.Detail)
		}
		if allOK {
			fmt.Fprintln(stdout, "setup check: all good")
		} else {
			fmt.Fprintln(stderr, "setup check: FAILED — see the lines above (fix: disk-scanner setup)")
		}
	}
	if !allOK {
		return ExitPartial
	}
	return ExitOK
}

func checkBinary() checkEntry {
	detail := VersionString()
	if exe, err := os.Executable(); err == nil {
		detail += " at " + exe
	}
	return checkEntry{Name: "binary", Status: checkOK, Detail: detail}
}

// checkEnvelope runs a real micro-scan through the whole pipeline
// (scanner.Run → MakeEnvelope → encoder → decoder). This is the smoke
// test INSTALL.md's checklist used to require humans for.
func checkEnvelope() checkEntry {
	dir, err := os.MkdirTemp("", "disk-scanner-smoke-*")
	if err != nil {
		return checkEntry{Name: "envelope", Status: checkFail, Detail: fmt.Sprintf("temp dir: %v", err)}
	}
	defer func() {
		// A leaked smoke tree would pollute the very scans this tool
		// reports on; retry once because Windows AV can hold the handle.
		if err := os.RemoveAll(dir); err != nil {
			time.Sleep(50 * time.Millisecond)
			_ = os.RemoveAll(dir)
		}
	}()
	if err := os.Mkdir(filepath.Join(dir, "inner"), 0o755); err != nil {
		return checkEntry{Name: "envelope", Status: checkFail, Detail: err.Error()}
	}
	if err := os.WriteFile(filepath.Join(dir, "inner", "payload.bin"), make([]byte, 4096), 0o644); err != nil {
		return checkEntry{Name: "envelope", Status: checkFail, Detail: err.Error()}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := scanner.Run(ctx, dir, scanner.Options{Workers: 2, MinSize: 1, IncludeRoot: true})
	if err != nil || out == nil || len(out.Results) == 0 {
		return checkEntry{Name: "envelope", Status: checkFail, Detail: fmt.Sprintf("micro-scan failed: %v", err)}
	}
	env := report.MakeEnvelope(report.EnvelopeParams{
		Tool: toolName, Version: Version(), Root: out.Root,
		ThresholdBytes: 1, Workers: 2,
	}, report.StatusOK, "", out)
	var buf bytes.Buffer
	if err := report.EnvelopeWriter(&buf, env); err != nil {
		return checkEntry{Name: "envelope", Status: checkFail, Detail: fmt.Sprintf("encode: %v", err)}
	}
	var back map[string]any
	if err := json.Unmarshal(buf.Bytes(), &back); err != nil {
		return checkEntry{Name: "envelope", Status: checkFail, Detail: fmt.Sprintf("decode: %v", err)}
	}
	if back["schema_version"] != float64(2) || back["complete"] != true {
		return checkEntry{Name: "envelope", Status: checkFail, Detail: "envelope head wrong after round trip"}
	}
	return checkEntry{Name: "envelope", Status: checkOK,
		Detail: fmt.Sprintf("micro-scan of %s round-tripped through the v2 envelope", out.Root)}
}

// environmentReport answers "why might this install not work here" without
// touching the all_ok verdict. headless is the binary's own determination
// used by the elevation guard, not the raw env string (1|true|yes|on all
// count).
func buildEnvironment(o *Options) environmentReport {
	hasConsole := canElevateFunc()
	admin := isAdminFunc()
	env := environmentReport{
		IsAdmin:        admin,
		HasConsole:     hasConsole,
		Headless:       !hasConsole || headlessEnv(),
		LongPathPolicy: win.LongPathsPolicy(),
		BinDir:         binDir(),
	}
	if !admin {
		env.AdminRemedy = "Run the terminal (or the agent session) elevated for system folders; agents should pass --allow-non-admin and report Denied instead of attempting UAC."
	}

	target, harness := skillTarget(o)
	switch {
	case target == "" && o.SetupAgent == "none":
		env.Harness = checkEntry{Name: "harness", Status: checkSkip, Detail: "--agent none: skill install disabled"}
	case target == "":
		env.Harness = checkEntry{Name: "harness", Status: checkFail,
			Detail: "no harness detected (no CLAUDE_CONFIG_DIR, no ~/.claude); use: disk-scanner setup --skill-dir DIR"}
	default:
		env.SkillsRoot = filepath.Dir(filepath.Dir(target))
		env.Harness = checkEntry{Name: "harness", Status: checkOK, Detail: harness}
	}

	switch st, err := os.Stat(env.BinDir); {
	case os.IsNotExist(err):
		env.BinDirWritable = checkEntry{Name: "bin_dir_writable", Status: checkSkip,
			Detail: "directory does not exist yet; the installer creates it"}
	case err != nil:
		env.BinDirWritable = checkEntry{Name: "bin_dir_writable", Status: checkFail, Detail: err.Error()}
	case !st.IsDir():
		env.BinDirWritable = checkEntry{Name: "bin_dir_writable", Status: checkFail, Detail: "not a directory"}
	default:
		if f, err := os.CreateTemp(env.BinDir, ".disk-scanner-write-test-*"); err != nil {
			env.BinDirWritable = checkEntry{Name: "bin_dir_writable", Status: checkFail, Detail: err.Error()}
		} else {
			name := f.Name()
			_ = f.Close()
			_ = os.Remove(name)
			env.BinDirWritable = checkEntry{Name: "bin_dir_writable", Status: checkOK, Detail: env.BinDir}
		}
	}

	if onPath(env.BinDir) {
		env.BinDirOnPath = checkEntry{Name: "bin_dir_on_path", Status: checkOK, Detail: env.BinDir}
	} else {
		env.BinDirOnPath = checkEntry{Name: "bin_dir_on_path", Status: checkFail,
			Detail: env.BinDir + " is not on PATH; add it to the *user* PATH (never the system PATH)"}
	}
	return env
}

// onPath compares PATH entries, case-insensitively on Windows and after
// cleaning, without requiring the directory to exist.
func onPath(dir string) bool {
	if dir == "" {
		return false
	}
	want := filepath.Clean(dir)
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if p == "" {
			continue
		}
		got := filepath.Clean(p)
		if goos == "windows" {
			if strings.EqualFold(got, want) {
				return true
			}
		} else if got == want {
			return true
		}
	}
	return false
}

func checkSkill(o *Options) checkEntry {
	if o.SetupAgent == "none" && o.SetupSkillDir == "" {
		return checkEntry{Name: "skill", Status: checkSkip, Detail: "--agent none: skill install disabled"}
	}
	target, _ := skillTarget(o)
	if target == "" {
		return checkEntry{Name: "skill", Status: checkFail,
			Detail: "no harness detected; run: disk-scanner setup --skill-dir DIR (INSTALL.md §3)"}
	}
	data, err := os.ReadFile(target)
	switch {
	case os.IsNotExist(err):
		return checkEntry{Name: "skill", Status: checkFail,
			Detail: "not installed at " + target + "; run: disk-scanner setup"}
	case err != nil:
		return checkEntry{Name: "skill", Status: checkFail, Detail: fmt.Sprintf("%v", err)}
	case !bytes.Equal(data, diskscanner.SkillMarkdown()):
		return checkEntry{Name: "skill", Status: checkFail,
			Detail: "outdated vs this binary; upgrade with: disk-scanner setup"}
	default:
		return checkEntry{Name: "skill", Status: checkOK, Detail: target}
	}
}

// skillTarget resolves where SKILL.md lives for this invocation.
// An empty path means "no target / harness not detected".
func skillTarget(o *Options) (path, harness string) {
	if o.SetupSkillDir != "" {
		return filepath.Join(o.SetupSkillDir, "disk-scanner", "SKILL.md"), "custom"
	}
	switch o.SetupAgent {
	case "none":
		return "", ""
	case "claude":
		if root := claudeSkillsRoot(true); root != "" {
			return filepath.Join(root, "disk-scanner", "SKILL.md"), "claude"
		}
	default: // auto: install only when the harness layout is really present
		if root := claudeSkillsRoot(false); root != "" {
			return filepath.Join(root, "disk-scanner", "SKILL.md"), "claude"
		}
	}
	return "", ""
}

// claudeSkillsRoot returns <config>/skills for a Claude-Code-style layout.
// CLAUDE_CONFIG_DIR wins (harness relocation); otherwise ~/.claude. In auto
// mode a missing ~/.claude means "no harness"; with force (explicit
// --agent claude) the path is returned anyway so setup can create it.
func claudeSkillsRoot(force bool) string {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Join(d, "skills")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	if !force {
		if st, err := os.Stat(filepath.Join(home, ".claude")); err != nil || !st.IsDir() {
			return ""
		}
	}
	return filepath.Join(home, ".claude", "skills")
}

// writeSkillFile installs the embedded skill (creating the directory).
// Returns the human-readable action taken.
func writeSkillFile(target string) (string, error) {
	data := diskscanner.SkillMarkdown()
	if cur, err := os.ReadFile(target); err == nil && bytes.Equal(cur, data) {
		return "already current", nil
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(target, data, 0o644); err != nil {
		return "", err
	}
	return "installed", nil
}

// binDir is where user-level installers place the executable: the Windows
// per-app PATH directory when present (WindowsApps is pre-pathed for the
// current user), otherwise a Programs subdir; ~/.local/bin elsewhere.
// It NEVER touches machine-wide locations (no admin, no system PATH).
func binDir() string {
	if goos == "windows" {
		if la := os.Getenv("LOCALAPPDATA"); la != "" {
			wa := filepath.Join(la, "Microsoft", "WindowsApps")
			if st, err := os.Stat(wa); err == nil && st.IsDir() {
				return wa
			}
			return filepath.Join(la, "Programs", "disk-scanner")
		}
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".local", "bin")
	}
	return "."
}
