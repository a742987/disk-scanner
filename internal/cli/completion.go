package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/a742987/disk-scanner/internal/skillfmt"
)

// Completion design (PRD §6.3): tiny per-shell glue scripts delegate all
// candidate logic to the hidden "__complete" protocol implemented by the
// binary itself — no cobra, no extra dependency.

const scriptPowerShell = `# disk-scanner argument completion (generated; re-run "disk-scanner completion powershell --auto-install" to update)
Register-ArgumentCompleter -Native -CommandName disk-scanner -ScriptBlock {
    param($WordToComplete, $CommandAst, $CursorPosition)
    $out = & disk-scanner __complete --line $CommandAst.ToString() 2>$null
    if (-not $out) { return }
    foreach ($entry in @($out) -split "` + "`r`n" + `") {
        if (-not $entry) { continue }
        $parts = $entry -split "` + "`t" + `", 2
        $tip = if ($parts.Count -gt 1) { $parts[1] } else { "" }
        [System.Management.Automation.CompletionResult]::new($parts[0], $parts[0], 'ParameterValue', $tip)
    }
}
`

const scriptBash = `# disk-scanner argument completion (bash)
_disk_scanner_completions() {
    local line="${COMP_LINE:0:${COMP_POINT:-${#COMP_LINE}}}"
    local cur="${COMP_WORDS[COMP_CWORD]}"
    local out
    out="$(disk-scanner __complete --line "$line" 2>/dev/null | cut -f1 | tr '\n' ' ')"
    COMPREPLY=($(compgen -W "$out" -- "$cur"))
}
complete -o default -F _disk_scanner_completions disk-scanner
`

const scriptZsh = `# disk-scanner argument completion (zsh)
_disk_scanner() {
    local -a out vals
    local line="${(j: :)words[1,CURRENT-1]}"
    local cur="${words[CURRENT]}"
    out=("${(@f)$(disk-scanner __complete --line "$line" --word "$cur" 2>/dev/null)}")
    for entry in $out; do
        [[ -n "$entry" ]] && vals+=("${entry%%$'\t'*}")
    done
    (( ${#vals[@]} )) && compadd -- $vals
    return 0
}
compdef _disk_scanner disk-scanner
`

const scriptFish = `# disk-scanner argument completion (fish)
function __disk_scanner_complete
    set -l line (commandline | string join " ")
    disk-scanner __complete --line "$line" 2>/dev/null | string replace -r '\t.*$' ''
end
complete -c disk-scanner -f -a '(__disk_scanner_complete)'
`

var completionScripts = map[string]string{
	"powershell": scriptPowerShell,
	"bash":       scriptBash,
	"zsh":        scriptZsh,
	"fish":       scriptFish,
}

func supportedShells() []string { return []string{"powershell", "bash", "zsh", "fish"} }

const (
	markerBegin = "# >>> disk-scanner completion >>>"
	markerEnd   = "# <<< disk-scanner completion <<<"
)

func runCompletion(o *Options, stdout, stderr io.Writer) int {
	script, ok := completionScripts[o.CompletionShell]
	if !ok {
		fmt.Fprintf(stderr, "disk-scanner: unsupported shell %q; want one of: %s\n",
			o.CompletionShell, strings.Join(supportedShells(), ", "))
		return ExitUsage
	}
	if !o.AutoInstall {
		fmt.Fprint(stdout, script)
		return ExitOK
	}
	return installCompletion(o.CompletionShell, script, stdout, stderr)
}

func installCompletion(shell, script string, stdout, stderr io.Writer) int {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		fmt.Fprintln(stderr, "disk-scanner: cannot determine the user home directory")
		return ExitUsage
	}

	var target string
	switch shell {
	case "fish":
		target = filepath.Join(home, ".config", "fish", "completions", "disk-scanner.fish")
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			fmt.Fprintf(stderr, "disk-scanner: %v\n", err)
			return ExitUsage
		}
		if err := os.WriteFile(target, []byte(script), 0o644); err != nil {
			fmt.Fprintf(stderr, "disk-scanner: %v\n", err)
			return ExitUsage
		}
		fmt.Fprintf(stdout, "Completion installed: %s\n", target)
		return ExitOK
	case "powershell":
		// Windows PowerShell 5.1 profile (CurrentUserAllHosts equivalent path).
		target = filepath.Join(home, "Documents", "WindowsPowerShell", "Microsoft.PowerShell_profile.ps1")
	case "bash":
		target = filepath.Join(home, ".bashrc")
	case "zsh":
		target = filepath.Join(home, ".zshrc")
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		fmt.Fprintf(stderr, "disk-scanner: %v\n", err)
		return ExitUsage
	}
	existing := ""
	if data, err := os.ReadFile(target); err == nil {
		existing = string(data)
	} else if !os.IsNotExist(err) {
		fmt.Fprintf(stderr, "disk-scanner: %v\n", err)
		return ExitUsage
	}
	updated := replaceOrAppendBlock(existing, script)
	if err := os.WriteFile(target, []byte(updated), 0o644); err != nil {
		fmt.Fprintf(stderr, "disk-scanner: %v\n", err)
		return ExitUsage
	}
	fmt.Fprintf(stdout, "Completion installed: %s\n", target)
	if existing != updated {
		fmt.Fprintln(stdout, "Restart the shell (or re-source the file) to activate.")
	}
	return ExitOK
}

// replaceOrAppendBlock keeps --auto-install idempotent: the marker region is
// replaced in place, everything outside the markers is never touched.
func replaceOrAppendBlock(content, script string) string {
	block := markerBegin + "\n" + script + markerEnd + "\n"
	if begin := strings.Index(content, markerBegin); begin >= 0 {
		if end := strings.Index(content[begin:], markerEnd); end >= 0 {
			after := content[begin+end:]
			if nl := strings.Index(after, "\n"); nl >= 0 {
				after = after[nl+1:]
			} else {
				after = ""
			}
			return content[:begin] + block + after
		}
	}
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return content + "\n" + block
}

// runComplete answers the hidden __complete protocol with "value\tdesc"
// lines. It must never fail loudly: completion scripts rely on exit 0.
func runComplete(o *Options, stdout io.Writer) int {
	line := o.CompleteLine
	if o.CompleteWord != "" {
		if line != "" && !strings.HasSuffix(line, " ") {
			line += " "
		}
		line += o.CompleteWord
	}
	provideCompletions(line, stdout)
	return ExitOK
}

func provideCompletions(line string, w io.Writer) {
	tokens := tokenizeLine(line)
	if len(tokens) > 0 {
		tokens = tokens[1:] // strip program name
	}

	lastIsPartial := strings.HasSuffix(line, " ")
	var last string
	if !lastIsPartial && len(tokens) > 0 {
		last = tokens[len(tokens)-1]
		tokens = tokens[:len(tokens)-1]
	}

	// After the completion subcommand itself: shells.
	if len(tokens) > 0 && tokens[0] == "completion" {
		emit(w, []string{"powershell", "bash", "zsh", "fish"}, "shell", last)
		return
	}

	// Inside the setup subcommand: its own tiny flag set.
	if len(tokens) > 0 && tokens[0] == "setup" {
		if strings.HasPrefix(last, "-") {
			want := strings.ToLower(strings.TrimLeft(last, "-"))
			for _, f := range setupFlagDefs {
				if strings.HasPrefix(f.name, want) {
					fmt.Fprintf(w, "--%s\t%s\n", f.name, f.usage)
				}
			}
			return
		}
		if len(tokens) >= 2 && tokens[len(tokens)-1] == "--agent" {
			emit(w, []string{"auto", "claude", "codex", "cursor", "none"}, "agent harness", last)
		}
		return
	}

	// skills emit --format ...
	if len(tokens) > 0 && tokens[0] == "skills" {
		if len(tokens) == 1 {
			emit(w, []string{"emit"}, "subcommand", last)
			return
		}
		if tokens[1] == "emit" {
			if len(tokens) >= 2 && tokens[len(tokens)-1] == "--format" {
				emit(w, skillfmt.Names(), "skill format", last)
				return
			}
			if strings.HasPrefix(last, "-") || last == "" {
				emit(w, []string{"--format"}, "output format", last)
			}
		}
		return
	}

	// disks / schema accept exactly one switch.
	if len(tokens) > 0 && (tokens[0] == "disks" || tokens[0] == "schema") {
		if strings.HasPrefix(last, "-") || last == "" {
			emit(w, []string{"--json"}, "machine-readable JSON", last)
		}
		return
	}

	// Completing a flag's value?
	if len(tokens) > 0 {
		prev := tokens[len(tokens)-1]
		if def, ok := lookupFlag(strings.TrimLeft(prev, "-")); ok && def.value && !strings.Contains(prev, "=") {
			switch def.name {
			case "csv", "json", "access-log", "report":
				emitPaths(w, last, false)
			case "out-dir":
				emitPaths(w, last, true)
			case "workers":
				emit(w, []string{"auto", "4", "8", "16", "32"}, "worker threads", last)
			case "max-rows":
				emit(w, []string{"100", "500", "800", "2000"}, "envelope row cap", last)
			case "files-top":
				emit(w, []string{"10", "20", "50", "100"}, "largest files in the envelope", last)
			case "mode":
				emit(w, []string{"normal", "elevated"}, "permission mode", last)
			case "timeout":
				emit(w, []string{"30s", "60s", "5m", "30m", "1h"}, "duration", last)
			}
			return
		}
	}

	// A token starting with "-": flag names.
	if strings.HasPrefix(last, "-") {
		used := map[string]bool{}
		for _, t := range tokens {
			if strings.HasPrefix(t, "-") {
				used[strings.ToLower(strings.TrimLeft(strings.SplitN(t, "=", 2)[0], "-"))] = true
			}
		}
		want := strings.ToLower(strings.TrimLeft(last, "-"))
		for _, f := range flagDefs {
			if !used[f.name] && strings.HasPrefix(f.name, want) {
				fmt.Fprintf(w, "--%s\t%s\n", f.name, f.usage)
			}
		}
		if len(tokens) == 0 {
			for _, sc := range []struct{ name, desc string }{
				{"completion", "generate shell completion script"},
				{"setup", "install/verify the embedded agent skill pack"},
				{"disks", "scan-free volume inventory"},
				{"schema", "runtime self-description (--json)"},
				{"skills", "emit the embedded skill for a harness format"},
			} {
				if strings.HasPrefix(sc.name, want) {
					fmt.Fprintf(w, "%s\t%s\n", sc.name, sc.desc)
				}
			}
		}
		return
	}

	// Positional ROOT: drive roots (Windows), then directory candidates.
	if last == "" || (goos == "windows" && len(last) <= 2) {
		if drives, err := fixedDrivesFunc(); err == nil {
			for _, d := range drives {
				if strings.HasPrefix(strings.ToLower(d), strings.ToLower(last)) {
					fmt.Fprintf(w, "%s\tfixed drive\n", d)
				}
			}
		}
	}
	switch {
	case last == "":
		emitPaths(w, "./", true)
	case strings.ContainsAny(last, `/\`):
		emitPaths(w, last, true)
	default:
		emitPaths(w, "./"+last, true) // bare partial against the cwd
	}
}

func emit(w io.Writer, options []string, desc, prefix string) {
	for _, c := range options {
		if strings.HasPrefix(strings.ToLower(c), strings.ToLower(prefix)) {
			fmt.Fprintf(w, "%s\t%s\n", c, desc)
		}
	}
}

// emitPaths lists directories under the token's parent matching its base.
func emitPaths(w io.Writer, token string, dirsOnly bool) {
	parent, base := splitForCompletion(token)
	entries, err := os.ReadDir(parent)
	if err != nil {
		return
	}
	count := 0
	for _, e := range entries {
		if !e.IsDir() && dirsOnly {
			continue
		}
		if !strings.HasPrefix(strings.ToLower(e.Name()), strings.ToLower(base)) {
			continue
		}
		full := filepath.Join(parent, e.Name())
		if e.IsDir() {
			full += string(filepath.Separator)
		}
		fmt.Fprintf(w, "%s\tdirectory\n", full)
		if count++; count >= 200 {
			return
		}
	}
}

func splitForCompletion(token string) (dir, base string) {
	if token == "" {
		return ".", ""
	}
	trimmed := token
	sepIdx := strings.LastIndexAny(trimmed, `/\`)
	if sepIdx < 0 {
		return ".", trimmed
	}
	dir = trimmed[:sepIdx+1]
	base = trimmed[sepIdx+1:]
	if dir == `\\` || dir == "" {
		dir = trimmed // keep UNC server guessing sane
		base = ""
	}
	return dir, base
}

// tokenizeLine splits a command line respecting double quotes.
func tokenizeLine(line string) []string {
	var tokens []string
	var cur strings.Builder
	inQuote := false
	started := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case c == '"':
			inQuote = !inQuote
			started = true
		case (c == ' ' || c == '\t') && !inQuote:
			if started {
				tokens = append(tokens, cur.String())
				cur.Reset()
				started = false
			}
		default:
			cur.WriteByte(c)
			started = true
		}
	}
	if started {
		tokens = append(tokens, cur.String())
	}
	return tokens
}
