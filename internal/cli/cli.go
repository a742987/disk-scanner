// Package cli implements the disk-scanner command line: an interspersed
// flag+positional parser, single- and batch-mode orchestration, elevation,
// and shell completion (docs/PRD.md §6).
package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/a742987/disk-scanner/internal/scanner"
	"github.com/a742987/disk-scanner/internal/sizex"
	"github.com/a742987/disk-scanner/internal/skillfmt"
)

// Exit codes (PRD §6.2). Legacy Python collapsed everything into 2; the
// rewrite distinguishes privilege and path failures.
const (
	ExitOK        = 0
	ExitPartial   = 1
	ExitUsage     = 2
	ExitAdmin     = 3
	ExitNoRootDir = 4
)

type actionKind int

const (
	actionScan actionKind = iota
	actionHelp
	actionVersion
	actionCompletion
	actionComplete
	actionSetup
	actionDisks
	actionSchema
	actionSkills
)

// Options is the parsed command line.
type Options struct {
	Roots         []string
	MinSize       int64
	Workers       int
	Top           int
	MaxRows       int           // 0 = unlimited (envelope rows only)
	FilesTop      int           // 0 = off; N largest files in the envelope
	Timeout       time.Duration // 0 = no deadline
	CSV           string
	JSON          string
	AccessLog     string
	Report        string // v2 envelope path, or "-" for stdout
	OutDir        string // "" (single mode), "auto", or explicit dir
	AllDrives     bool
	IncludeRoot   bool
	AllowNonAdmin bool
	Elevate       bool
	Mode          string // "", normal, elevated (agent-facing permission profile)
	Verbose       bool

	CompletionShell string // actionCompletion
	AutoInstall     bool   // actionCompletion
	CompleteLine    string // actionComplete
	CompleteWord    string // actionComplete

	SetupAgent       string // actionSetup: auto|claude|none
	SetupSkillDir    string // actionSetup: explicit skills root
	SetupCheck       bool   // actionSetup
	SetupJSON        bool   // actionSetup
	SetupPrintBinDir bool   // actionSetup

	DisksJSON  bool // actionDisks
	SchemaJSON bool // actionSchema

	SkillsFormat string // actionSkills: emit --format
}

type flagDef struct {
	name  string
	value bool // takes a value
	usage string
}

var flagDefs = []flagDef{
	{"min-size", true, "minimum folder size to report (default 1GB; e.g. 500MB, 2GB, 1.5TB)"},
	{"workers", true, "scanner threads per root (default auto = min(32, cpus*4))"},
	{"top", true, "rows in the console table, 0 = none (default 100)"},
	{"max-rows", true, "cap machine-envelope results at N rows, 0 = unlimited (smallest rows dropped first)"},
	{"files-top", true, "include the N largest files in the envelope, 0 = off (same traversal, O(N) memory)"},
	{"timeout", true, "stop scanning after a duration like 90s or 10m (partial results kept)"},
	{"csv", true, "write CSV report ('-' = stdout; single root, without --out-dir)"},
	{"json", true, "write JSON report ('-' = stdout; single root, without --out-dir)"},
	{"report", true, "write v2 machine-readable JSON envelope ('-' = stdout; see INSTALL.md)"},
	{"access-log", true, "write per-entry access errors ('-' = stdout; single root, without --out-dir)"},
	{"out-dir", true, "batch mode: scan_results_<timestamp>/ when auto (implied by multiple ROOTs)"},
	{"all-drives", false, "scan every local fixed drive"},
	{"mode", true, "permission mode: normal (no UAC) or elevated (UAC prompt; waits and relays --report -)"},
	{"include-root", false, "report the scanned root itself"},
	{"allow-non-admin", false, "run without administrator rights (system folders will be missing)"},
	{"elevate", false, "request UAC elevation and relaunch with the same arguments (Windows)"},
	{"verbose", false, "periodic progress lines on stderr"},
	{"help", false, "print this usage"},
	{"version", false, "print version"},
}

func lookupFlag(name string) (*flagDef, bool) {
	for i := range flagDefs {
		if flagDefs[i].name == name {
			return &flagDefs[i], true
		}
	}
	return nil, false
}

// usage renders the --help text (PRD §6.3: sections, examples, exit codes).
func usage(b *strings.Builder) {
	fmt.Fprint(b, `disk-scanner - find the largest folders on a disk (multi-threaded, read-only)

Usage:
  disk-scanner [ROOT...] [OPTIONS]
  disk-scanner completion powershell|bash|zsh|fish [--auto-install]
  disk-scanner setup [--agent auto|claude|none] [--skill-dir DIR] [--check [--json]]
  disk-scanner disks [--json]
  disk-scanner schema --json
  disk-scanner skills emit --format claude|codex|cursor|agents-md|plain

ROOT is a directory to scan; repeat for batch mode (default: C:\ on
Windows, / elsewhere; --all-drives overrides).

Options:
`)
	for _, f := range flagDefs {
		if f.value {
			fmt.Fprintf(b, "  --%-15s %s\n", f.name+" VALUE", f.usage)
		} else {
			fmt.Fprintf(b, "  --%-20s %s\n", f.name, f.usage)
		}
	}
	fmt.Fprint(b, `
Examples:
  disk-scanner C:\ --min-size 5GB --top 50
  disk-scanner C:\ D:\ --out-dir auto --verbose
  disk-scanner --all-drives --elevate
  disk-scanner C:\ --report - --timeout 5m --allow-non-admin
      # v2 envelope on stdout (table auto-suppressed for '-' streams) —
      # AI agents: read INSTALL.md before first use

Shell completion:
  disk-scanner completion powershell --auto-install
  disk-scanner completion bash > ~/.bash_completion.d/disk-scanner

Agent setup (AI agents: full contract in INSTALL.md):
  disk-scanner setup                    install the embedded SKILL.md into
                                        the detected harness (~/.claude or
                                        CLAUDE_CONFIG_DIR); --skill-dir DIR
                                        targets any other skills root,
                                        --agent none skips the skill
  disk-scanner setup --check --json     machine-readable install checklist
                                        (binary / envelope / skill) plus the
                                        environment report (why it may fail)
  disk-scanner setup --print-bin-dir    user dir release installers use

Machine control plane:
  disk-scanner disks [--json]           volume inventory (no scan; per-volume
                                        space under an independent timeout)
  disk-scanner schema --json            runtime self-description of every
                                        machine-readable output surface
  disk-scanner skills emit --format F   render the embedded SKILL.md for
                                        claude|codex|cursor|agents-md|plain
                                        (other harnesses: --skill-dir)

Exit codes:
  0 success          1 batch mode: some roots failed
  2 usage error      3 elevation required (see --elevate / --allow-non-admin)
  4 root not found / all roots failed
`)
}

// Parse turns raw args (without program name) into an action and Options.
// Flags may be interspersed with positional ROOTs.
func Parse(args []string) (actionKind, *Options, error) {
	opts := &Options{
		MinSize:    int64(1) << 30, // legacy default: 1GB
		Workers:    0,              // 0 => resolve "auto"
		Top:        100,
		SetupAgent: "auto",
	}
	var positional []string

	i := 0
	for i < len(args) {
		a := args[i]
		if a == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			name := strings.TrimLeft(a, "-")
			value := ""
			hasValue := false
			if k := strings.IndexByte(name, '='); k >= 0 {
				name, value, hasValue = name[:k], name[k+1:], true
			}
			switch name {
			case "h", "help":
				return actionHelp, opts, nil
			case "V", "version":
				return actionVersion, opts, nil
			}
			def, ok := lookupFlag(name)
			if !ok {
				return actionScan, opts, fmt.Errorf("unknown option %q (see --help)", a)
			}
			if !def.value {
				if hasValue {
					return actionScan, opts, fmt.Errorf("option --%s does not take a value", name)
				}
				if err := setSwitch(opts, name); err != nil {
					return actionScan, opts, err
				}
				i++
				continue
			}
			if !hasValue {
				if i+1 >= len(args) {
					return actionScan, opts, fmt.Errorf("option --%s requires a value", name)
				}
				i++
				value = args[i]
			}
			if err := setValue(opts, name, value); err != nil {
				return actionScan, opts, err
			}
			i++
			continue
		}
		// Subcommand detection must precede generic flag parsing:
		// __complete has its own tiny grammar (--line/--word), and so
		// does setup (--agent/--check/...).
		if len(positional) == 0 {
			switch a {
			case "completion":
				return parseCompletion(opts, args[i+1:])
			case "__complete":
				return parseComplete(opts, args[i+1:])
			case "setup":
				return parseSetup(opts, args[i+1:])
			case "disks":
				return parseDisks(opts, args[i+1:])
			case "schema":
				return parseSchema(opts, args[i+1:])
			case "skills":
				return parseSkills(opts, args[i+1:])
			}
		}
		positional = append(positional, a)
		i++
	}

	if len(positional) > 0 {
		switch positional[0] {
		case "completion":
			return parseCompletion(opts, positional[1:])
		case "__complete":
			return parseComplete(opts, positional[1:])
		case "setup":
			return parseSetup(opts, positional[1:])
		case "disks":
			return parseDisks(opts, positional[1:])
		case "schema":
			return parseSchema(opts, positional[1:])
		case "skills":
			return parseSkills(opts, positional[1:])
		}
		opts.Roots = append(opts.Roots, positional...)
	}
	if opts.Mode != "" && (opts.AllowNonAdmin || opts.Elevate) {
		return actionScan, opts, errors.New("--mode cannot be combined with --allow-non-admin or --elevate")
	}
	return actionScan, opts, nil
}

// parseDisks implements `disk-scanner disks [--json]`: a scan-free volume
// inventory. Its grammar is isolated from flagDefs (R-08 pattern).
func parseDisks(o *Options, rest []string) (actionKind, *Options, error) {
	for _, a := range rest {
		switch a {
		case "--json":
			o.DisksJSON = true
		default:
			return actionDisks, o, fmt.Errorf("unknown option %q for disks (usage: disk-scanner disks [--json])", a)
		}
	}
	return actionDisks, o, nil
}

// parseSchema implements `disk-scanner schema --json`. The command exists
// only for machines; there is no human rendering to drift out of sync.
func parseSchema(o *Options, rest []string) (actionKind, *Options, error) {
	for _, a := range rest {
		switch a {
		case "--json":
			o.SchemaJSON = true
		default:
			return actionSchema, o, fmt.Errorf("unknown option %q for schema (usage: disk-scanner schema --json)", a)
		}
	}
	if !o.SchemaJSON {
		return actionSchema, o, errors.New("schema writes JSON only: use disk-scanner schema --json")
	}
	return actionSchema, o, nil
}

// parseSkills implements `disk-scanner skills emit --format F` (FR-16).
func parseSkills(o *Options, rest []string) (actionKind, *Options, error) {
	const usage = "usage: disk-scanner skills emit --format claude|codex|cursor|agents-md|plain"
	if len(rest) == 0 || rest[0] != "emit" {
		return actionSkills, o, errors.New(usage)
	}
	for i := 1; i < len(rest); i++ {
		a := rest[i]
		switch {
		case a == "--format":
			if i+1 >= len(rest) {
				return actionSkills, o, errors.New("--format requires a value")
			}
			i++
			o.SkillsFormat = strings.ToLower(rest[i])
		case strings.HasPrefix(a, "--format="):
			o.SkillsFormat = strings.ToLower(strings.TrimPrefix(a, "--format="))
		default:
			return actionSkills, o, fmt.Errorf("unexpected argument %q for skills (%s)", a, usage)
		}
	}
	if o.SkillsFormat == "" {
		return actionSkills, o, errors.New(usage)
	}
	if !skillfmt.Valid(o.SkillsFormat) {
		return actionSkills, o, fmt.Errorf("invalid --format %q: want one of: %s", o.SkillsFormat, strings.Join(skillfmt.Names(), ", "))
	}
	return actionSkills, o, nil
}

// parseSetup implements `disk-scanner setup [...]` — the agent-facing
// installer/verifier for the embedded skill pack (docs/ROADMAP.md P1).
// Its flags are subcommand-local: they deliberately do NOT join flagDefs
// so they never leak into scan parsing or the scan completion table.
func parseSetup(o *Options, rest []string) (actionKind, *Options, error) {
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case "--agent":
			if i+1 >= len(rest) {
				return actionSetup, o, errors.New(`--agent requires a value (auto|claude|none)`)
			}
			i++
			o.SetupAgent = strings.ToLower(rest[i])
		case "--skill-dir":
			if i+1 >= len(rest) {
				return actionSetup, o, errors.New("--skill-dir requires a directory")
			}
			i++
			o.SetupSkillDir = rest[i]
		case "--check":
			o.SetupCheck = true
		case "--json":
			o.SetupJSON = true
		case "--print-bin-dir":
			o.SetupPrintBinDir = true
		default:
			if strings.HasPrefix(rest[i], "-") {
				return actionSetup, o, fmt.Errorf("unknown option %q for setup", rest[i])
			}
			return actionSetup, o, fmt.Errorf("unexpected argument %q for setup", rest[i])
		}
	}
	switch o.SetupAgent {
	case "auto", "claude", "codex", "cursor", "none":
	default:
		return actionSetup, o, fmt.Errorf("invalid --agent %q: want auto, claude, codex, cursor or none", o.SetupAgent)
	}
	if o.SetupJSON && !o.SetupCheck {
		return actionSetup, o, errors.New("--json is only valid together with --check")
	}
	return actionSetup, o, nil
}

func setSwitch(o *Options, name string) error {
	switch name {
	case "all-drives":
		o.AllDrives = true
	case "include-root":
		o.IncludeRoot = true
	case "allow-non-admin":
		o.AllowNonAdmin = true
	case "elevate":
		o.Elevate = true
	case "verbose":
		o.Verbose = true
	}
	return nil
}

func setValue(o *Options, name, value string) error {
	switch name {
	case "min-size":
		n, err := sizex.Parse(value)
		if err != nil {
			return err
		}
		o.MinSize = n
	case "workers":
		if value == "auto" {
			o.Workers = 0
			return nil
		}
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 {
			return fmt.Errorf("invalid --workers %q: want auto or an integer >= 1", value)
		}
		o.Workers = n
	case "top":
		n, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("invalid --top %q: want an integer", value)
		}
		o.Top = n
	case "max-rows":
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 {
			return fmt.Errorf("invalid --max-rows %q: want an integer >= 0", value)
		}
		o.MaxRows = n
	case "files-top":
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 {
			return fmt.Errorf("invalid --files-top %q: want an integer >= 0", value)
		}
		o.FilesTop = n
	case "timeout":
		d, err := time.ParseDuration(value)
		if err != nil || d <= 0 {
			return fmt.Errorf("invalid --timeout %q: want a positive duration like 90s or 10m", value)
		}
		o.Timeout = d
	case "csv":
		o.CSV = value
	case "json":
		o.JSON = value
	case "report":
		o.Report = value
	case "access-log":
		o.AccessLog = value
	case "out-dir":
		o.OutDir = value
	case "mode":
		switch strings.ToLower(value) {
		case "normal", "elevated":
			o.Mode = strings.ToLower(value)
		default:
			return fmt.Errorf("invalid --mode %q: want normal or elevated", value)
		}
	}
	return nil
}

func parseCompletion(o *Options, rest []string) (actionKind, *Options, error) {
	for _, a := range rest {
		switch {
		case a == "--auto-install":
			o.AutoInstall = true
		case strings.HasPrefix(a, "-"):
			return actionCompletion, o, fmt.Errorf("unknown option %q for completion", a)
		case o.CompletionShell == "":
			o.CompletionShell = strings.ToLower(a)
		default:
			return actionCompletion, o, errors.New("completion accepts exactly one shell name")
		}
	}
	if o.CompletionShell == "" {
		return actionCompletion, o, errors.New("usage: disk-scanner completion powershell|bash|zsh|fish [--auto-install]")
	}
	return actionCompletion, o, nil
}

func parseComplete(o *Options, rest []string) (actionKind, *Options, error) {
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case "--line":
			if i+1 >= len(rest) {
				return actionComplete, o, errors.New("--line requires a value")
			}
			i++
			o.CompleteLine = rest[i]
		case "--word":
			if i+1 >= len(rest) {
				return actionComplete, o, errors.New("--word requires a value")
			}
			i++
			o.CompleteWord = rest[i]
		}
	}
	return actionComplete, o, nil
}

// resolveWorkers applies the legacy auto default.
func resolveWorkers(o *Options) int {
	if o.Workers < 1 {
		return scanner.DefaultWorkers()
	}
	return o.Workers
}
