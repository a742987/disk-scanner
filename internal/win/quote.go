package win

import (
	"os"
	"path/filepath"
	"strings"
)

// parentDir avoids importing filepath on non-Windows stubs inconsistently.
func parentDir(p string) string {
	if d := filepath.Dir(p); d != "" {
		return d
	}
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return wd
}

// CommandLine renders args as a single Windows command line using the
// MSVC argv quoting rules (the inverse of CommandLineToArgvW). Backslashes
// only matter immediately before a quote; everything else is passed raw.
//
// Ported requirement: parameter passthrough must survive elevation exactly
// (legacy PRD invariant: custom -Drives/-MinSize/... must not be dropped).
func CommandLine(args []string) string {
	var b strings.Builder
	for i, a := range args {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(quoteArg(a))
	}
	return b.String()
}

func quoteArg(s string) string {
	if s == "" {
		return `""`
	}
	if !strings.ContainsAny(s, " \t\"") {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' {
			// Count the run; double it only when it would escape the
			// closing quote or an embedded quote.
			j := i
			for j < len(s) && s[j] == '\\' {
				j++
			}
			run := j - i
			switch {
			case j == len(s): // trailing run before the closing quote
				b.WriteString(strings.Repeat(`\`, run*2))
				i = j - 1
			case s[j] == '"': // run + literal quote: \" must survive
				b.WriteString(strings.Repeat(`\`, run*2+1))
				b.WriteByte('"')
				i = j // quote consumed
			default: // run is inert
				b.WriteString(s[i:j])
				i = j - 1
			}
			continue
		}
		if c == '"' {
			b.WriteString(`\"`)
			continue
		}
		b.WriteByte(c)
	}
	b.WriteByte('"')
	return b.String()
}
