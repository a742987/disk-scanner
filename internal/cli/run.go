package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/a742987/disk-scanner/internal/pathx"
	"github.com/a742987/disk-scanner/internal/report"
	"github.com/a742987/disk-scanner/internal/scanner"
	"github.com/a742987/disk-scanner/internal/sizex"
	"github.com/a742987/disk-scanner/internal/win"
)

// toolName identifies the scanner inside machine-readable output.
const toolName = "disk-scanner"

// Seams overridden in tests.
var (
	isAdminFunc     = win.IsAdmin
	elevateFunc     = win.Elevate
	elevateWaitFunc = win.ElevateWait
	canElevateFunc  = win.CanElevate
	fixedDrivesFunc = win.FixedDrives
	volumesFunc     = win.Volumes
	diskSpaceFunc   = win.DiskSpace
	goos            = runtime.GOOS
)

// Run is the command entry point: args exclude the program name.
func Run(args []string, stdout, stderr io.Writer) int {
	return RunWithContext(context.Background(), args, stdout, stderr)
}

// RunWithContext threads cancellation (SIGINT via main, per-scan
// --timeout) through to the scanner; on cancellation machine outputs
// (v2 envelope, batch scan_report.json) still receive the partial,
// finalized results with complete=false.
func RunWithContext(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	act, opts, err := Parse(args)
	if err != nil {
		fmt.Fprintf(stderr, "disk-scanner: %v\n", err)
		fmt.Fprintln(stderr, "usage: disk-scanner [ROOT...] [OPTIONS]   (see --help)")
		return ExitUsage
	}
	switch act {
	case actionHelp:
		var b strings.Builder
		usage(&b)
		fmt.Fprint(stdout, b.String())
		return ExitOK
	case actionVersion:
		fmt.Fprintln(stdout, VersionString())
		return ExitOK
	case actionCompletion:
		return runCompletion(opts, stdout, stderr)
	case actionComplete:
		return runComplete(opts, stdout)
	case actionSetup:
		return runSetup(opts, stdout, stderr)
	case actionDisks:
		return runDisks(opts, stdout, stderr)
	case actionSchema:
		return runSchema(opts, stdout, stderr)
	case actionSkills:
		return runSkills(opts, stdout, stderr)
	}
	return runScan(ctx, args, opts, stdout, stderr)
}

func runScan(ctx context.Context, rawArgs []string, o *Options, stdout, stderr io.Writer) int {
	workers := resolveWorkers(o)
	if o.Top < 0 {
		o.Top = 0
	}

	roots, err := resolveRoots(o)
	if err != nil {
		fmt.Fprintf(stderr, "disk-scanner: %v\n", err)
		return ExitUsage
	}
	if len(roots) == 0 {
		fmt.Fprintln(stderr, "disk-scanner: no available roots to scan.")
		return ExitNoRootDir
	}

	batch := len(roots) > 1 || o.OutDir != ""
	if batch && (o.CSV != "" || o.JSON != "" || o.AccessLog != "" || o.Report != "") {
		fmt.Fprintln(stderr, "disk-scanner: --csv/--json/--access-log/--report are single-root outputs; batch mode writes all reports (incl. scan_report.json) under --out-dir")
		return ExitUsage
	}
	if !batch {
		// At most one data sink may stream to stdout, and a streaming
		// sink suppresses the console table so pipes get payload only.
		dashCount := 0
		for _, t := range []string{o.CSV, o.JSON, o.AccessLog, o.Report} {
			if t == "-" {
				dashCount++
			}
		}
		if dashCount > 1 {
			fmt.Fprintln(stderr, "disk-scanner: only one of --csv/--json/--access-log/--report may be '-' (stdout)")
			return ExitUsage
		}
		// Legacy pre-flight: output directories must already exist.
		// "-" streams to stdout and needs no directory.
		for _, ft := range [][2]string{
			{"--csv", o.CSV}, {"--json", o.JSON}, {"--access-log", o.AccessLog}, {"--report", o.Report},
		} {
			flag, target := ft[0], ft[1]
			if target == "" || target == "-" {
				continue
			}
			dir := filepath.Dir(target)
			if st, err := os.Stat(dir); err != nil || !st.IsDir() {
				fmt.Fprintf(stderr, "disk-scanner: output directory does not exist for %s: %s\n", flag, target)
				return ExitUsage
			}
		}
	}

	// The UAC prompt must never be raised for a command line that would
	// fail validation afterwards.
	if code, handled := privilegeGate(rawArgs, o, stdout, stderr); handled {
		return code
	}

	if batch {
		return runBatch(ctx, roots, o, workers, stdout, stderr)
	}
	return runSingle(ctx, roots[0], o, workers, stdout, stderr)
}

// privilegeGate mirrors the legacy admin enforcement, plus the opt-in
// self-elevation that scan_all_drives.ps1 performed via -EncodedCommand.
func privilegeGate(rawArgs []string, o *Options, stdout, stderr io.Writer) (int, bool) {
	if isAdminFunc() || o.AllowNonAdmin || o.Mode == "normal" {
		return 0, false
	}
	if o.Mode == "elevated" {
		return elevatedScan(rawArgs, o, stdout, stderr)
	}
	if o.Elevate {
		if !canElevateFunc() || headlessEnv() {
			// A UAC prompt cannot reach a human here (no console/desktop
			// session, or the harness declared itself non-interactive).
			// ShellExecute would strand an invisible child process whose
			// output nobody can collect — fail fast with guidance instead.
			fmt.Fprintln(stderr, "disk-scanner: --elevate needs an interactive desktop session for the UAC prompt; this one cannot show it.")
			fmt.Fprintln(stderr, "Run from an already-elevated host, or pass --allow-non-admin and treat the Denied column as unread.")
			return ExitAdmin, true
		}
		exe, err := os.Executable()
		if err != nil {
			fmt.Fprintf(stderr, "disk-scanner: cannot locate own executable for elevation: %v\n", err)
			return ExitAdmin, true
		}
		if err := elevateFunc(exe, rawArgs); err != nil {
			fmt.Fprintf(stderr, "disk-scanner: %v\n", err)
			return ExitAdmin, true
		}
		fmt.Fprintln(stdout, "Requesting elevation; relaunching with the same arguments.")
		return ExitOK, true
	}
	fmt.Fprintln(stderr, "This tool must run from an elevated Administrator terminal for full-drive scans.")
	fmt.Fprintln(stderr, "Reopen the shell as Administrator, use --mode elevated (UAC prompt), or use --mode normal to proceed without system folders.")
	return ExitAdmin, true
}

// elevatedScan is the agent-facing mode 2: start the current executable via
// UAC, wait for the elevated child, and relay a temporary --report file when
// the caller asked for --report -. The parent never runs the scan itself.
func elevatedScan(rawArgs []string, o *Options, stdout, stderr io.Writer) (int, bool) {
	if !canElevateFunc() || headlessEnv() {
		fmt.Fprintln(stderr, "disk-scanner: --mode elevated needs an interactive desktop session for the UAC prompt; this one cannot show it.")
		fmt.Fprintln(stderr, "Use --mode normal and treat the Denied column as unread, or ask the user to run this command themselves.")
		return ExitAdmin, true
	}
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintf(stderr, "disk-scanner: cannot locate own executable for elevation: %v\n", err)
		return ExitAdmin, true
	}
	childArgs := rawArgs
	relay := false
	tmp := ""
	if o.Report == "-" {
		f, err := os.CreateTemp("", "disk-scanner-elevated-*.json")
		if err != nil {
			fmt.Fprintf(stderr, "disk-scanner: cannot create the elevated report relay: %v\n", err)
			return ExitPartial, true
		}
		tmp = f.Name()
		_ = f.Close()
		childArgs, relay = replaceDashReport(rawArgs, tmp)
		if !relay {
			_ = os.Remove(tmp)
			fmt.Fprintln(stderr, "disk-scanner: --mode elevated could not locate --report - in the original arguments")
			return ExitUsage, true
		}
	} else if o.CSV == "-" || o.JSON == "-" || o.AccessLog == "-" {
		// The elevated child's stdout is a separate console; only a report
		// file can be relayed reliably.
		fmt.Fprintln(stderr, "disk-scanner: --mode elevated can relay only --report -; use a file path for other streams")
		return ExitUsage, true
	}
	code, err := elevateWaitFunc(exe, childArgs)
	if err != nil {
		if tmp != "" {
			_ = os.Remove(tmp)
		}
		fmt.Fprintf(stderr, "disk-scanner: %v\n", err)
		return ExitAdmin, true
	}
	if relay {
		data, readErr := os.ReadFile(tmp)
		_ = os.Remove(tmp)
		if readErr == nil && len(data) > 0 {
			if _, err := stdout.Write(data); err != nil {
				fmt.Fprintf(stderr, "disk-scanner: relaying elevated report: %v\n", err)
				return ExitPartial, true
			}
			if data[len(data)-1] != '\n' {
				fmt.Fprintln(stdout)
			}
		} else if code == ExitOK {
			fmt.Fprintln(stderr, "disk-scanner: elevated scan completed but produced no report")
			return ExitPartial, true
		}
	} else if code != ExitOK {
		fmt.Fprintf(stderr, "disk-scanner: elevated scan exited with code %d\n", code)
	}
	if code < ExitOK || code > ExitNoRootDir {
		code = ExitPartial
	}
	return code, true
}

// replaceDashReport swaps `--report -` for a concrete file in the argv handed
// to the elevated child, preserving every other argument byte-for-byte.
func replaceDashReport(args []string, path string) ([]string, bool) {
	out := append([]string(nil), args...)
	for i := 0; i < len(out); i++ {
		if out[i] == "--report" && i+1 < len(out) && out[i+1] == "-" {
			out[i+1] = path
			return out, true
		}
		if strings.HasPrefix(out[i], "--report=") && strings.TrimPrefix(out[i], "--report=") == "-" {
			out[i] = "--report=" + path
			return out, true
		}
	}
	return args, false
}

// headlessEnv lets an automation harness (agent runner, CI, SSH) declare
// "no human in front of this session" even when Windows reports a console.
func headlessEnv() bool {
	switch strings.ToLower(os.Getenv("DISK_SCANNER_NONINTERACTIVE")) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func resolveRoots(o *Options) ([]string, error) {
	var roots []string
	seen := map[string]bool{}
	add := func(r string) {
		key := r
		if goos == "windows" {
			key = strings.ToLower(key)
		}
		if !seen[key] {
			seen[key] = true
			roots = append(roots, r)
		}
	}
	for _, r := range o.Roots {
		add(r)
	}
	if o.AllDrives {
		drives, err := fixedDrivesFunc()
		if err != nil {
			return nil, err
		}
		for _, d := range drives {
			add(d)
		}
	}
	if len(o.Roots) == 0 && !o.AllDrives {
		if goos == "windows" {
			add(`C:\`)
		} else {
			add("/")
		}
	}
	return roots, nil
}

// scanCtx derives a per-root scan context: outer cancellation (signals)
// plus the optional --timeout deadline.
func scanCtx(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if d > 0 {
		return context.WithTimeout(ctx, d)
	}
	return context.WithCancel(ctx)
}

// scanStatus maps a scanner.Run error to the v2 envelope vocabulary and
// reports whether partial results are available alongside the error.
func scanStatus(err error) (status, errText string) {
	switch {
	case err == nil:
		return report.StatusOK, ""
	case errors.Is(err, context.DeadlineExceeded):
		return report.StatusTimeout, err.Error()
	case errors.Is(err, context.Canceled):
		return report.StatusInterrupted, err.Error()
	default:
		return report.StatusFailed, err.Error()
	}
}

func runSingle(ctx context.Context, root string, o *Options, workers int, stdout, stderr io.Writer) int {
	var pmu sync.Mutex
	sc := scanner.Options{
		MinSize:     o.MinSize,
		Workers:     workers,
		IncludeRoot: o.IncludeRoot,
		FilesTop:    o.FilesTop,
	}
	if o.Verbose {
		sc.OnProgress = progressPrinter(stderr, &pmu, "")
	}
	sctx, cancel := scanCtx(ctx, o.Timeout)
	defer cancel()
	out, scanErr := scanner.Run(sctx, root, sc)
	status, errText := scanStatus(scanErr)
	if scanErr != nil && (status == report.StatusFailed || out == nil) {
		fmt.Fprintf(stderr, "disk-scanner: %v\n", scanErr)
		return ExitNoRootDir
	}
	if scanErr != nil {
		fmt.Fprintf(stderr, "disk-scanner: scan incomplete (%s); artifacts below cover only the folders whose aggregation had finalized\n", status)
	}
	// A stdout data sink claims the stream: no human table on top of it.
	streamOut := o.CSV == "-" || o.JSON == "-" || o.AccessLog == "-" || o.Report == "-"
	if !streamOut {
		report.Table(stdout, out, report.TableParams{
			Root: out.Root, MinSize: o.MinSize, Workers: workers, Top: o.Top,
		})
	}

	// writeSink unifies the file-or-"-"-to-stdout pattern; the "written
	// to" echo is legacy-console parity and intentionally skipped for
	// streams so pipes receive payload only.
	writeSink := func(label, target string, toFile func(string) error, toStream func(io.Writer) error) int {
		if target == "" {
			return ExitOK
		}
		if target == "-" {
			if err := toStream(stdout); err != nil {
				fmt.Fprintf(stderr, "disk-scanner: writing %s: %v\n", label, err)
				return ExitPartial
			}
			return ExitOK
		}
		if err := toFile(target); err != nil {
			fmt.Fprintf(stderr, "disk-scanner: writing %s: %v\n", label, err)
			return ExitPartial
		}
		fmt.Fprintf(stdout, "%s written to: %s\n", label, target)
		return ExitOK
	}

	if code := writeSink("CSV", o.CSV,
		func(p string) error { return report.CSVFile(p, out.Results) },
		func(w io.Writer) error { return report.CSVWriter(w, out.Results) }); code != ExitOK {
		return code
	}
	if code := writeSink("JSON", o.JSON,
		func(p string) error { return report.JSONFile(p, out.Results) },
		func(w io.Writer) error { return report.JSONWriter(w, out.Results) }); code != ExitOK {
		return code
	}
	if code := writeSink("Access log", o.AccessLog,
		func(p string) error { return report.AccessLogFile(p, out.AccessErrors) },
		func(w io.Writer) error { return report.AccessLogWriter(w, out.AccessErrors) }); code != ExitOK {
		return code
	}
	env := envelopeFor(out, root, o, workers, status, errText)
	if code := writeSink("Report", o.Report,
		func(p string) error { return report.EnvelopeFile(p, env) },
		func(w io.Writer) error { return report.EnvelopeWriter(w, env) }); code != ExitOK {
		return code
	}
	if scanErr != nil {
		return ExitPartial
	}
	return ExitOK
}

type rootResult struct {
	root    string
	label   string
	outcome *scanner.Outcome
	err     error
	seconds float64
}

func runBatch(ctx context.Context, roots []string, o *Options, workers int, stdout, stderr io.Writer) int {
	outDir := o.OutDir
	if outDir == "" || outDir == "auto" {
		outDir = "scan_results_" + time.Now().Format("20060102_150405")
	}
	absOut, err := filepath.Abs(outDir)
	if err != nil {
		absOut = outDir
	}
	if err := os.MkdirAll(absOut, 0o755); err != nil {
		fmt.Fprintf(stderr, "disk-scanner: cannot create output directory %s: %v\n", absOut, err)
		return ExitUsage
	}

	// Legacy launcher pre-filter: missing drives are skipped with a warning.
	var scannable []string
	labels := map[string]int{}
	rts := make([]string, 0, len(roots))
	for _, r := range roots {
		if st, err := os.Stat(pathx.Normalize(r)); err != nil || !st.IsDir() {
			fmt.Fprintf(stderr, "Skip missing drive: %s\n", r)
			continue
		}
		base := rootLabel(r)
		labels[base]++
		if n := labels[base]; n > 1 {
			base = fmt.Sprintf("%s_%d", base, n)
		}
		rts = append(rts, base)
		scannable = append(scannable, r)
	}
	if len(scannable) == 0 {
		fmt.Fprintln(stderr, "No available drives to scan.")
		return ExitNoRootDir
	}

	fmt.Fprintf(stdout, "Results: %s\n", absOut)
	fmt.Fprintf(stdout, "Min size: %s | Workers: %d | Top: %d\n", sizex.Human(o.MinSize), workers, o.Top)
	fmt.Fprintln(stdout, "Mode: concurrent scan")
	fmt.Fprintln(stdout)

	var pmu sync.Mutex
	results := make(chan rootResult, len(scannable))
	for i, root := range scannable {
		go func(root, label string) {
			started := time.Now()
			sctx, cancel := scanCtx(ctx, o.Timeout)
			defer cancel()
			sc := scanner.Options{
				MinSize: o.MinSize, Workers: workers, IncludeRoot: o.IncludeRoot,
				FilesTop: o.FilesTop,
			}
			if o.Verbose {
				sc.OnProgress = progressPrinter(stderr, &pmu, label+": ")
			}
			out, err := scanner.Run(sctx, root, sc)
			secs := math.Round(time.Since(started).Seconds()*10) / 10
			results <- rootResult{root: root, label: label, outcome: out, err: err, seconds: secs}
		}(root, rts[i])
	}

	summary := make([]report.SummaryRow, 0, len(scannable))
	envs := make([]report.Envelope, 0, len(scannable))
	failed := 0
	for range scannable {
		r := <-results
		fmt.Fprintf(stdout, "===== Output from %s =====\n", r.root)
		csvPath := filepath.Join(absOut, "large_folders_"+r.label+".csv")
		accessPath := filepath.Join(absOut, "large_folders_"+r.label+"_access_errors.txt")
		runLogPath := filepath.Join(absOut, "large_folders_"+r.label+"_run.log")

		status, errText := scanStatus(r.err)
		partial := r.err != nil && status != report.StatusFailed
		code := 0
		var logb bytes.Buffer
		if r.err != nil {
			if partial {
				code = ExitPartial
			} else {
				code = ExitNoRootDir
			}
			failed++
		}
		if r.outcome != nil {
			if partial {
				fmt.Fprintf(&logb, "Scan incomplete (%s): table covers only finalized folders; %v\n\n", status, r.err)
			}
			report.Table(&logb, r.outcome, report.TableParams{
				Root: r.outcome.Root, MinSize: o.MinSize, Workers: workers, Top: o.Top,
			})
			if err := report.CSVFile(csvPath, r.outcome.Results); err != nil {
				fmt.Fprintf(stderr, "disk-scanner: writing %s: %v\n", csvPath, err)
				code = ExitPartial
				failed++
			}
			if err := report.AccessLogFile(accessPath, r.outcome.AccessErrors); err != nil {
				fmt.Fprintf(stderr, "disk-scanner: writing %s: %v\n", accessPath, err)
			}
		} else {
			fmt.Fprintf(&logb, "Scan failed for %s: %v\n", r.root, r.err)
		}
		if err := os.WriteFile(runLogPath, logb.Bytes(), 0o644); err != nil {
			fmt.Fprintf(stderr, "disk-scanner: writing %s: %v\n", runLogPath, err)
		}
		_, _ = io.Copy(stdout, bytes.NewReader(logb.Bytes()))
		fmt.Fprintln(stdout)
		if code != 0 {
			fmt.Fprintf(stdout, "Scan failed for %s, exit code %d\n\n", r.root, code)
		} else {
			fmt.Fprintf(stdout, "Finished %s in %.1fs\n\n", r.root, r.seconds)
		}
		summary = append(summary, report.SummaryRow{
			Drive: r.root, ExitCode: code, Seconds: r.seconds,
			Csv: csvPath, AccessLog: accessPath, RunLog: runLogPath,
		})
		envs = append(envs, envelopeFor(r.outcome, r.root, o, workers, status, errText))
	}

	sort.Slice(summary, func(i, j int) bool { return summary[i].Drive < summary[j].Drive })
	summaryPath := filepath.Join(absOut, "scan_summary.csv")
	if err := report.SummaryFile(summaryPath, summary); err != nil {
		fmt.Fprintf(stderr, "disk-scanner: writing summary: %v\n", err)
		return ExitPartial
	}
	sort.Slice(envs, func(i, j int) bool { return envs[i].Root < envs[j].Root })
	reportPath := filepath.Join(absOut, "scan_report.json")
	if err := report.ScanReportFile(reportPath, envs); err != nil {
		fmt.Fprintf(stderr, "disk-scanner: writing machine report: %v\n", err)
		return ExitPartial
	}
	fmt.Fprintln(stdout, "All done.")
	fmt.Fprintf(stdout, "Summary: %s\n", summaryPath)
	fmt.Fprintf(stdout, "Machine report: %s\n", reportPath)
	fmt.Fprintf(stdout, "Result directory: %s\n", absOut)

	switch {
	case failed == 0:
		return ExitOK
	case failed == len(scannable):
		return ExitNoRootDir
	default:
		return ExitPartial
	}
}

// envelopeFor assembles the per-root v2 envelope, sampling the volume once
// per root. A failed volume query omits the disk keys rather than inventing
// zeros (FR-01).
func envelopeFor(out *scanner.Outcome, root string, o *Options, workers int, status, errText string) report.Envelope {
	p := report.EnvelopeParams{
		Tool: toolName, Version: Version(), Root: root,
		ThresholdBytes: o.MinSize, Workers: workers,
		IsAdmin: isAdminFunc(), MaxRows: o.MaxRows,
	}
	if free, total, err := diskSpaceFunc(pathx.Normalize(root)); err == nil {
		p.DiskFreeBytes, p.DiskTotalBytes, p.DiskSpaceKnown = free, total, true
	}
	return report.MakeEnvelope(p, status, errText, out)
}

var nonLabelRunes = regexp.MustCompile(`[^a-z0-9]+`)

// rootLabel derives the per-root artifact name suffix: a bare drive letter
// for drive roots (legacy parity), a sanitized slug for subfolder roots.
func rootLabel(root string) string {
	disp := pathx.Display(pathx.Normalize(root))
	if goos == "windows" && len(disp) >= 2 && len(disp) <= 3 && disp[1] == ':' {
		return strings.ToLower(disp[:1])
	}
	slug := nonLabelRunes.ReplaceAllString(strings.ToLower(disp), "_")
	slug = strings.Trim(slug, "_")
	if len(slug) > 24 {
		slug = slug[:24]
		slug = strings.Trim(slug, "_")
	}
	if slug == "" {
		slug = "root"
	}
	return slug
}

// progressPrinter emits the legacy verbose line, serialized via mu.
func progressPrinter(w io.Writer, mu *sync.Mutex, prefix string) func(scanner.Stats) {
	return func(s scanner.Stats) {
		mu.Lock()
		defer mu.Unlock()
		fmt.Fprintf(w, "%sscanned=%s dirs, files=%s, queued/seen=%s\n",
			prefix, report.Commas(s.DirsScanned), report.Commas(s.FilesSeen), report.Commas(s.DirsSeen))
	}
}
