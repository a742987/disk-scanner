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

// Seams overridden in tests.
var (
	isAdminFunc     = win.IsAdmin
	elevateFunc     = win.Elevate
	fixedDrivesFunc = win.FixedDrives
	goos            = runtime.GOOS
)

// Run is the command entry point: args exclude the program name.
func Run(args []string, stdout, stderr io.Writer) int {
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
	}
	return runScan(args, opts, stdout, stderr)
}

func runScan(rawArgs []string, o *Options, stdout, stderr io.Writer) int {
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

	if code, handled := privilegeGate(rawArgs, o, stdout, stderr); handled {
		return code
	}

	batch := len(roots) > 1 || o.OutDir != ""
	if batch && (o.CSV != "" || o.JSON != "" || o.AccessLog != "") {
		fmt.Fprintln(stderr, "disk-scanner: --csv/--json/--access-log are single-root outputs; batch mode writes all reports under --out-dir")
		return ExitUsage
	}
	if !batch {
		// Legacy pre-flight: output directories must already exist.
		for _, ft := range [][2]string{
			{"--csv", o.CSV}, {"--json", o.JSON}, {"--access-log", o.AccessLog},
		} {
			flag, target := ft[0], ft[1]
			if target == "" {
				continue
			}
			dir := filepath.Dir(target)
			if st, err := os.Stat(dir); err != nil || !st.IsDir() {
				fmt.Fprintf(stderr, "disk-scanner: output directory does not exist for %s: %s\n", flag, target)
				return ExitUsage
			}
		}
	}

	if batch {
		return runBatch(roots, o, workers, stdout, stderr)
	}
	return runSingle(roots[0], o, workers, stdout, stderr)
}

// privilegeGate mirrors the legacy admin enforcement, plus the opt-in
// self-elevation that scan_all_drives.ps1 performed via -EncodedCommand.
func privilegeGate(rawArgs []string, o *Options, stdout, stderr io.Writer) (int, bool) {
	if isAdminFunc() || o.AllowNonAdmin {
		return 0, false
	}
	if o.Elevate {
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
	fmt.Fprintln(stderr, "Reopen the shell as Administrator, add --elevate, or pass --allow-non-admin to proceed anyway.")
	return ExitAdmin, true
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

func runSingle(root string, o *Options, workers int, stdout, stderr io.Writer) int {
	var pmu sync.Mutex
	sc := scanner.Options{
		MinSize:     o.MinSize,
		Workers:     workers,
		IncludeRoot: o.IncludeRoot,
	}
	if o.Verbose {
		sc.OnProgress = progressPrinter(stderr, &pmu, "")
	}
	out, err := scanner.Run(context.Background(), root, sc)
	if err != nil {
		fmt.Fprintf(stderr, "disk-scanner: %v\n", err)
		return ExitNoRootDir
	}
	report.Table(stdout, out, report.TableParams{
		Root: out.Root, MinSize: o.MinSize, Workers: workers, Top: o.Top,
	})
	if o.CSV != "" {
		if err := report.CSVFile(o.CSV, out.Results); err != nil {
			fmt.Fprintf(stderr, "disk-scanner: writing CSV: %v\n", err)
			return ExitPartial
		}
		fmt.Fprintf(stdout, "CSV written to: %s\n", o.CSV)
	}
	if o.JSON != "" {
		if err := report.JSONFile(o.JSON, out.Results); err != nil {
			fmt.Fprintf(stderr, "disk-scanner: writing JSON: %v\n", err)
			return ExitPartial
		}
		fmt.Fprintf(stdout, "JSON written to: %s\n", o.JSON)
	}
	if o.AccessLog != "" {
		if err := report.AccessLogFile(o.AccessLog, out.AccessErrors); err != nil {
			fmt.Fprintf(stderr, "disk-scanner: writing access log: %v\n", err)
			return ExitPartial
		}
		fmt.Fprintf(stdout, "Access log written to: %s\n", o.AccessLog)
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

func runBatch(roots []string, o *Options, workers int, stdout, stderr io.Writer) int {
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
	ctx := context.Background()
	results := make(chan rootResult, len(scannable))
	for i, root := range scannable {
		go func(root, label string) {
			started := time.Now()
			sc := scanner.Options{
				MinSize: o.MinSize, Workers: workers, IncludeRoot: o.IncludeRoot,
			}
			if o.Verbose {
				sc.OnProgress = progressPrinter(stderr, &pmu, label+": ")
			}
			out, err := scanner.Run(ctx, root, sc)
			secs := math.Round(time.Since(started).Seconds()*10) / 10
			results <- rootResult{root: root, label: label, outcome: out, err: err, seconds: secs}
		}(root, rts[i])
	}

	summary := make([]report.SummaryRow, 0, len(scannable))
	failed := 0
	for range scannable {
		r := <-results
		fmt.Fprintf(stdout, "===== Output from %s =====\n", r.root)
		csvPath := filepath.Join(absOut, "large_folders_"+r.label+".csv")
		accessPath := filepath.Join(absOut, "large_folders_"+r.label+"_access_errors.txt")
		runLogPath := filepath.Join(absOut, "large_folders_"+r.label+"_run.log")

		code := 0
		var logb bytes.Buffer
		if r.err != nil {
			code = ExitNoRootDir
			if errors.Is(r.err, context.Canceled) || errors.Is(r.err, context.DeadlineExceeded) {
				code = ExitPartial
			}
			fmt.Fprintf(&logb, "Scan failed for %s: %v\n", r.root, r.err)
			failed++
		} else {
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
	}

	sort.Slice(summary, func(i, j int) bool { return summary[i].Drive < summary[j].Drive })
	summaryPath := filepath.Join(absOut, "scan_summary.csv")
	if err := report.SummaryFile(summaryPath, summary); err != nil {
		fmt.Fprintf(stderr, "disk-scanner: writing summary: %v\n", err)
		return ExitPartial
	}
	fmt.Fprintln(stdout, "All done.")
	fmt.Fprintf(stdout, "Summary: %s\n", summaryPath)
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
