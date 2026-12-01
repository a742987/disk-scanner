package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// bomStr is the UTF-8 BOM as code points; the Go compiler rejects the raw
// character in source, so never inline it.
var bomStr = string([]byte{0xEF, 0xBB, 0xBF})

// stubAdmin pins the elevation seam for the duration of a test.
func stubAdmin(t *testing.T, admin bool) {
	t.Helper()
	prev := isAdminFunc
	isAdminFunc = func() bool { return admin }
	t.Cleanup(func() { isAdminFunc = prev })
}

func TestParseInterspersed(t *testing.T) {
	act, o, err := Parse([]string{
		`C:\`, "--min-size", "5GB", `D:\`, "--top", "0", "--verbose", "--csv", "out.csv",
	})
	if err != nil || act != actionScan {
		t.Fatalf("Parse error %v action %v", err, act)
	}
	if len(o.Roots) != 2 || o.Roots[0] != `C:\` || o.Roots[1] != `D:\` {
		t.Errorf("roots = %v", o.Roots)
	}
	if o.MinSize != 5<<30 {
		t.Errorf("min-size = %d", o.MinSize)
	}
	if o.Top != 0 || !o.Verbose || o.CSV != "out.csv" {
		t.Errorf("top/verbose/csv = %v/%v/%v", o.Top, o.Verbose, o.CSV)
	}
	if o.Workers != 0 {
		t.Errorf("workers should stay auto (0), got %d", o.Workers)
	}
}

func TestParseForms(t *testing.T) {
	_, o, err := Parse([]string{"--workers=16", "--include-root", "-elevate", "--", "-weird-root"})
	if err != nil {
		t.Fatal(err)
	}
	if o.Workers != 16 || !o.IncludeRoot || !o.Elevate {
		t.Errorf("opts = %+v", o)
	}
	if len(o.Roots) != 1 || o.Roots[0] != "-weird-root" {
		t.Errorf("-- terminator roots = %v", o.Roots)
	}
}

func TestParseErrors(t *testing.T) {
	for _, args := range [][]string{
		{"--nope"},
		{"--min-size", "5gigs"},
		{"--workers", "0"},
		{"--workers"},
		{"--top", "x"},
		{"--verbose=yes"},
	} {
		if _, _, err := Parse(args); err == nil {
			t.Errorf("Parse(%v): want error", args)
		}
	}
}

func TestParseActions(t *testing.T) {
	if act, _, _ := Parse([]string{"--help"}); act != actionHelp {
		t.Error("--help")
	}
	if act, _, _ := Parse([]string{"--version"}); act != actionVersion {
		t.Error("--version")
	}
	act, o, err := Parse([]string{"completion", "fish", "--auto-install"})
	if err != nil || act != actionCompletion || o.CompletionShell != "fish" || !o.AutoInstall {
		t.Errorf("completion parse: %v %+v %v", act, o, err)
	}
	act, o, err = Parse([]string{"__complete", "--line", "disk-scanner --m"})
	if err != nil || act != actionComplete || !strings.HasSuffix(o.CompleteLine, "--m") {
		t.Errorf("__complete parse: %v %+v %v", act, o, err)
	}
}

func TestDefaultRoot(t *testing.T) {
	stubAdmin(t, true)
	_, o, err := Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	roots, err := resolveRoots(o)
	if err != nil {
		t.Fatal(err)
	}
	want := "/"
	if goos == "windows" {
		want = `C:\`
	}
	if len(roots) != 1 || roots[0] != want {
		t.Errorf("default roots = %v, want [%s]", roots, want)
	}
}

func makeTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "pack", "inner"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "pack", "big.bin"), make([]byte, 5000), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "pack", "inner", "small.bin"), make([]byte, 10), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestRunSingleWithOutputs(t *testing.T) {
	stubAdmin(t, true)
	tree := makeTree(t)
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := Run([]string{tree, "--min-size", "1KB", "--workers", "2",
		"--csv", filepath.Join(out, "r.csv"), "--json", filepath.Join(out, "r.json")}, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Large folders under") {
		t.Errorf("stdout missing table head:\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "CSV written to:") {
		t.Errorf("stdout missing csv notice:\n%s", stdout.String())
	}
	csvRaw, err := os.ReadFile(filepath.Join(out, "r.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(csvRaw), bomStr) {
		t.Error("csv BOM missing")
	}
	if !strings.Contains(string(csvRaw), "5010") { // pack total, legacy schema values
		t.Errorf("csv content:\n%s", csvRaw)
	}
}

func TestRunUsageGuards(t *testing.T) {
	stubAdmin(t, true)
	tree := makeTree(t)
	var stdout, stderr bytes.Buffer

	if code := Run([]string{"--min-size", "bad"}, &stdout, &stderr); code != ExitUsage {
		t.Errorf("bad size exit = %d, want 2", code)
	}
	if code := Run([]string{tree, "--csv", filepath.Join(tree, "missing", "x.csv")}, &stdout, &stderr); code != ExitUsage {
		t.Errorf("missing out dir exit = %d, want 2", code)
	}
	if code := Run([]string{tree, tree + "2", "--csv", "x.csv"}, &stdout, &stderr); code != ExitUsage {
		t.Errorf("batch+csv exit = %d, want 2", code)
	}
}

func TestRunBatchLayout(t *testing.T) {
	stubAdmin(t, true)
	treeA := makeTree(t)
	treeB := makeTree(t)
	outDir := filepath.Join(t.TempDir(), "results")
	var stdout, stderr bytes.Buffer
	code := Run([]string{treeA, treeB, "--min-size", "1KB", "--workers", "2", "--out-dir", outDir}, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("batch exit = %d, stderr %s", code, stderr.String())
	}
	for _, want := range []string{"scan_summary.csv"} {
		if _, err := os.Stat(filepath.Join(outDir, want)); err != nil {
			t.Errorf("missing %s: %v", want, err)
		}
	}
	files, _ := os.ReadDir(outDir)
	var csvCount, logCount, accCount int
	for _, f := range files {
		switch {
		case strings.HasPrefix(f.Name(), "large_folders_") && strings.HasSuffix(f.Name(), ".csv"):
			csvCount++
		case strings.HasSuffix(f.Name(), "_run.log"):
			logCount++
			raw, _ := os.ReadFile(filepath.Join(outDir, f.Name()))
			if strings.HasPrefix(string(raw), bomStr) {
				t.Errorf("%s: run.log must be plain UTF-8 (no BOM)", f.Name())
			}
			if !strings.Contains(string(raw), "Large folders under") {
				t.Errorf("%s: run.log missing table", f.Name())
			}
		case strings.HasSuffix(f.Name(), "_access_errors.txt"):
			accCount++
		}
	}
	if csvCount != 2 || logCount != 2 || accCount != 2 {
		t.Errorf("artifact counts csv/log/acc = %d/%d/%d, want 2/2/2", csvCount, logCount, accCount)
	}
	summaryRaw, err := os.ReadFile(filepath.Join(outDir, "scan_summary.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(summaryRaw), "Drive,ExitCode,Seconds,Csv,AccessLog,RunLog") {
		t.Errorf("summary header wrong:\n%s", summaryRaw)
	}
	if !strings.Contains(stdout.String(), "===== Output from") {
		t.Error("batch console missing per-root headers")
	}
}

func TestRunMissingRoots(t *testing.T) {
	stubAdmin(t, true)
	var stdout, stderr bytes.Buffer
	gone := filepath.Join(t.TempDir(), "gone")
	if code := Run([]string{gone, "--workers", "1"}, &stdout, &stderr); code != ExitNoRootDir {
		t.Errorf("single missing exit = %d, want 4", code)
	}

	tree := makeTree(t)
	outDir := filepath.Join(t.TempDir(), "b")
	if code := Run([]string{tree, gone, "--out-dir", outDir}, &stdout, &stderr); code != ExitOK {
		t.Errorf("batch with one missing exit = %d, want 0 (missing drives are skipped like the legacy launcher)", code)
	}
	if !strings.Contains(stderr.String(), "Skip missing drive") {
		t.Errorf("missing-drive warning absent: %s", stderr.String())
	}
}

func TestPrivilegeGate(t *testing.T) {
	stubAdmin(t, false)
	tree := makeTree(t)
	var stdout, stderr bytes.Buffer

	if code := Run([]string{tree}, &stdout, &stderr); code != ExitAdmin {
		t.Errorf("non-admin exit = %d, want 3", code)
	}
	if code := Run([]string{tree, "--allow-non-admin"}, &stdout, &stderr); code != ExitOK {
		t.Errorf("--allow-non-admin exit = %d, want 0", code)
	}

	// --elevate must relaunch with the FULL original argv (legacy PRD
	// invariant: parameters must survive elevation).
	var gotExe string
	var gotArgs []string
	prevElevate := elevateFunc
	elevateFunc = func(exe string, args []string) error {
		gotExe, gotArgs = exe, args
		return nil
	}
	t.Cleanup(func() { elevateFunc = prevElevate })
	rawArgs := []string{tree, "--elevate", "--min-size", "2GB", "--top", "7"}
	if code := Run(rawArgs, &stdout, &stderr); code != ExitOK {
		t.Fatalf("elevate exit = %d", code)
	}
	if gotExe == "" || len(gotArgs) != len(rawArgs) {
		t.Fatalf("elevation passthrough broken: exe=%q args=%v", gotExe, gotArgs)
	}
	for i := range rawArgs {
		if gotArgs[i] != rawArgs[i] {
			t.Fatalf("arg %d: got %q want %q", i, gotArgs[i], rawArgs[i])
		}
	}

	prevElevate = elevateFunc
	elevateFunc = func(string, []string) error { return errors.New("declined at the UAC prompt") }
	t.Cleanup(func() { elevateFunc = prevElevate })
	if code := Run([]string{tree, "--elevate"}, &stdout, &stderr); code != ExitAdmin {
		t.Errorf("declined elevation exit = %d, want 3", code)
	}
}

func TestCompletionScripts(t *testing.T) {
	var stdout, stderr bytes.Buffer
	for shell, marker := range map[string]string{
		"powershell": "Register-ArgumentCompleter",
		"bash":       "complete -o default -F",
		"zsh":        "compdef _disk_scanner",
		"fish":       "complete -c disk-scanner",
	} {
		stdout.Reset()
		if code := Run([]string{"completion", shell}, &stdout, &stderr); code != ExitOK {
			t.Errorf("%s: exit %d", shell, code)
		}
		if !strings.Contains(stdout.String(), marker) {
			t.Errorf("%s script missing marker %q", shell, marker)
		}
	}
	if code := Run([]string{"completion", "elvish"}, &stdout, &stderr); code != ExitUsage {
		t.Error("unsupported shell should exit 2")
	}
}

func TestAutoInstallIdempotent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	var stdout, stderr bytes.Buffer
	for i := 0; i < 3; i++ {
		if code := Run([]string{"completion", "bash", "--auto-install"}, &stdout, &stderr); code != ExitOK {
			t.Fatalf("install %d: exit %d stderr %s", i, code, stderr.String())
		}
	}
	raw, err := os.ReadFile(filepath.Join(home, ".bashrc"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(raw), markerBegin); n != 1 {
		t.Errorf("marker blocks = %d after 3 installs, want 1", n)
	}
	if !strings.Contains(string(raw), "complete -o default -F") {
		t.Error("script body missing from rc")
	}

	// powershell creates the profile path
	stdout.Reset()
	if code := Run([]string{"completion", "powershell", "--auto-install"}, &stdout, &stderr); code != ExitOK {
		t.Fatalf("ps install: %s", stderr.String())
	}
	if _, err := os.Stat(filepath.Join(home, "Documents", "WindowsPowerShell", "Microsoft.PowerShell_profile.ps1")); err != nil {
		t.Errorf("powershell profile: %v", err)
	}
}

func TestCompleteProtocol(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "zeta"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	stubAdmin(t, true)

	var stdout, stderr bytes.Buffer
	Run([]string{"__complete", "--line", "disk-scanner --min"}, &stdout, &stderr)
	if !strings.Contains(stdout.String(), "--min-size\t") {
		t.Errorf("flag completion missing: %q", stdout.String())
	}

	stdout.Reset()
	Run([]string{"__complete", "--line", "disk-scanner ", "--word", "ze"}, &stdout, &stderr)
	got := strings.ToLower(stdout.String())
	if !strings.Contains(got, "zeta") {
		t.Errorf("directory completion missing: %q", stdout.String())
	}

	stdout.Reset()
	Run([]string{"__complete", "--line", "disk-scanner completion ba"}, &stdout, &stderr)
	if !strings.Contains(stdout.String(), "bash\t") {
		t.Errorf("shell completion missing: %q", stdout.String())
	}
}

func TestHelpAndVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--help"}, &stdout, &stderr); code != ExitOK {
		t.Fatal(code)
	}
	for _, want := range []string{"Usage:", "Exit codes:", "--min-size", "Examples:"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("help missing %q", want)
		}
	}
	stdout.Reset()
	if code := Run([]string{"--version"}, &stdout, &stderr); code != ExitOK {
		t.Fatal(code)
	}
	if !strings.HasPrefix(stdout.String(), "disk-scanner ") {
		t.Errorf("version: %q", stdout.String())
	}
}
