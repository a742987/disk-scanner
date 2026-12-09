package cli

import (
	"fmt"
	"io"

	diskscanner "github.com/a742987/disk-scanner"
	"github.com/a742987/disk-scanner/internal/skillfmt"
)

// skills emit renders the embedded SKILL.md into one harness format (FR-16).
// It writes plain text to stdout; there is no second downloadable source.
func runSkills(o *Options, stdout, stderr io.Writer) int {
	out, err := skillfmt.Render(diskscanner.SkillMarkdown(), o.SkillsFormat)
	if err != nil {
		fmt.Fprintf(stderr, "disk-scanner skills: %v\n", err)
		return ExitPartial
	}
	if _, err := stdout.Write(out); err != nil {
		fmt.Fprintf(stderr, "disk-scanner skills: writing output: %v\n", err)
		return ExitPartial
	}
	return ExitOK
}
