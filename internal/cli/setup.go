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
	"github.com/a742987/disk-scanner/internal/skillfmt"
	"github.com/a742987/disk-scanner/internal/win"
)

// setupFlagDefs feeds --help prose and the __complete protocol. These are
// subcommand-local and deliberately NOT in flagDefs (scan parsing).
var setupFlagDefs = []flagDef{
	{"agent", true, "harness to target: auto|claude|codex|cursor|none"},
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
	installs := skillInstalls(o)
	if len(installs) == 0 {
		fmt.Fprintln(stderr, "disk-scanner setup: no supported agent harness detected (Claude/Codex/Cursor user-level layouts).")
		fmt.Fprintln(stderr, "Install the skill explicitly: disk-scanner setup --skill-dir DIR (see INSTALL.md §3).")
		return ExitPartial
	}
	for _, in := range installs {
		action, size, err := installSkill(in)
		if err != nil {
			fmt.Fprintf(stderr, "disk-scanner setup: %s: %v\n", in.Harness, err)
			return ExitPartial
		}
		fmt.Fprintf(stdout, "Skill %s: %s (harness: %s, format: %s, %d bytes, version-locked to this binary)\n",
			action, in.Path, in.Harness, in.Format, size)
	}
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
		env.AdminRemedy = "Use --mode normal and report Denied for unattended scans, or --mode elevated only when the user is present and can approve the UAC prompt."
	}

	installs := skillInstalls(o)
	switch {
	case len(installs) == 0 && o.SetupAgent == "none" && o.SetupSkillDir == "":
		env.Harness = checkEntry{Name: "harness", Status: checkSkip, Detail: "--agent none: skill install disabled"}
	case len(installs) == 0:
		env.Harness = checkEntry{Name: "harness", Status: checkFail,
			Detail: "no harness detected (Claude/Codex/Cursor user-level layouts); use: disk-scanner setup --skill-dir DIR"}
	default:
		names := make([]string, len(installs))
		roots := make([]string, len(installs))
		for i, in := range installs {
			names[i], roots[i] = in.Harness, in.Root
		}
		env.Harness = checkEntry{Name: "harness", Status: checkOK, Detail: strings.Join(names, ", ")}
		env.SkillsRoot = strings.Join(roots, ", ")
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
	installs := skillInstalls(o)
	if len(installs) == 0 {
		return checkEntry{Name: "skill", Status: checkFail,
			Detail: "no harness detected (Claude/Codex/Cursor user-level layouts); run: disk-scanner setup --skill-dir DIR (INSTALL.md §3)"}
	}
	failed := false
	details := make([]string, 0, len(installs))
	for _, in := range installs {
		want, err := skillfmt.Render(diskscanner.SkillMarkdown(), in.Format)
		if err != nil {
			failed = true
			details = append(details, fmt.Sprintf("%s: %v", in.Harness, err))
			continue
		}
		cur, err := os.ReadFile(in.Path)
		switch {
		case os.IsNotExist(err):
			failed = true
			details = append(details, fmt.Sprintf("%s: not installed at %s; run: disk-scanner setup", in.Harness, in.Path))
		case err != nil:
			failed = true
			details = append(details, fmt.Sprintf("%s: %v", in.Harness, err))
		case !bytes.Equal(cur, want):
			failed = true
			details = append(details, fmt.Sprintf("%s: outdated at %s; run: disk-scanner setup", in.Harness, in.Path))
		default:
			details = append(details, fmt.Sprintf("%s: %s", in.Harness, in.Path))
		}
	}
	status := checkOK
	if failed {
		status = checkFail
	}
	return checkEntry{Name: "skill", Status: status, Detail: strings.Join(details, "; ")}
}

// skillInstall is one resolved destination. Root is the harness skills/rules
// directory exposed in the environment report; Path is the actual file.
type skillInstall struct {
	Harness string
	Path    string
	Root    string
	Format  string
}

type harnessSpec struct {
	Name   string
	Env    string
	Home   string
	Sub    string
	Format string
}

func harnessSpecs() []harnessSpec {
	return []harnessSpec{
		{"claude", "CLAUDE_CONFIG_DIR", ".claude", "skills", skillfmt.FormatClaude},
		{"codex", "CODEX_HOME", ".codex", "skills", skillfmt.FormatCodex},
		{"cursor", "CURSOR_HOME", ".cursor", "rules", skillfmt.FormatCursor},
	}
}

// root resolves the harness config root. env wins; otherwise ~/<Home>.
// force=false is auto mode: the directory must already exist. force=true is
// an explicit --agent choice: setup may create it (still under the user dir).
func (s harnessSpec) root(force bool) string {
	if d := os.Getenv(s.Env); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	base := filepath.Join(home, s.Home)
	if !force {
		if st, err := os.Stat(base); err != nil || !st.IsDir() {
			return ""
		}
	}
	return base
}

func (s harnessSpec) target(root string) string {
	if s.Name == "cursor" {
		return filepath.Join(root, s.Sub, "disk-scanner.mdc")
	}
	return filepath.Join(root, s.Sub, "disk-scanner", "SKILL.md")
}

func (s harnessSpec) skillsRoot(root string) string { return filepath.Join(root, s.Sub) }

// skillInstalls resolves all destinations for this invocation. auto installs
// into every detected user-level harness; explicit --agent creates its root;
// --skill-dir is a custom Claude-format layout.
func skillInstalls(o *Options) []skillInstall {
	if o.SetupSkillDir != "" {
		return []skillInstall{{
			Harness: "custom",
			Path:    filepath.Join(o.SetupSkillDir, "disk-scanner", "SKILL.md"),
			Root:    o.SetupSkillDir,
			Format:  skillfmt.FormatClaude,
		}}
	}
	if o.SetupAgent == "none" {
		return nil
	}
	if o.SetupAgent == "auto" {
		var out []skillInstall
		for _, s := range harnessSpecs() {
			if root := s.root(false); root != "" {
				out = append(out, skillInstall{s.Name, s.target(root), s.skillsRoot(root), s.Format})
			}
		}
		return out
	}
	for _, s := range harnessSpecs() {
		if s.Name == o.SetupAgent {
			root := s.root(true)
			if root == "" {
				return nil
			}
			return []skillInstall{{s.Name, s.target(root), s.skillsRoot(root), s.Format}}
		}
	}
	return nil
}

// installSkill renders and writes one target (creating its directory).
func installSkill(t skillInstall) (action string, size int, err error) {
	data, err := skillfmt.Render(diskscanner.SkillMarkdown(), t.Format)
	if err != nil {
		return "", 0, err
	}
	if cur, err := os.ReadFile(t.Path); err == nil && bytes.Equal(cur, data) {
		return "already current", len(data), nil
	}
	if err := os.MkdirAll(filepath.Dir(t.Path), 0o755); err != nil {
		return "", 0, err
	}
	if err := os.WriteFile(t.Path, data, 0o644); err != nil {
		return "", 0, err
	}
	return "installed", len(data), nil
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
