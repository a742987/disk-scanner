package diskscanner

import (
	"bytes"
	"testing"
)

// The embedded skill is the machine contract `setup` installs; a build
// that ships an empty or drifted file would silently break agent onboarding.
func TestEmbeddedSkillMarkdown(t *testing.T) {
	md := SkillMarkdown()
	if len(md) < 1024 {
		t.Fatalf("embedded SKILL.md suspiciously small: %d bytes", len(md))
	}
	if !bytes.HasPrefix(md, []byte("---\nname: disk-scanner\n")) {
		t.Errorf("embedded SKILL.md lost its frontmatter head: %q", md[:min(len(md), 40)])
	}
	if !bytes.Contains(md, []byte("## 2. Run the canonical agent command")) {
		t.Error("embedded SKILL.md missing the canonical-command section")
	}
}
