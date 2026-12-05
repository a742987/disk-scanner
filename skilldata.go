// Package diskscanner is the repository-root companion whose only job is
// to embed the AI-facing skill pack into the binary. `disk-scanner setup`
// then installs exactly the SKILL.md that shipped with this build, so the
// agent contract and the executable can never drift apart
// (docs/ROADMAP.md P1). Do not move the file: go:embed cannot reach above
// the package directory, so the embed must live at the module root.
package diskscanner

import (
	_ "embed"
)

//go:embed skills/disk-scanner/SKILL.md
var skillMarkdown []byte

// SkillMarkdown returns the embedded SKILL.md bytes. The result is shared
// and must be treated as read-only.
func SkillMarkdown() []byte { return skillMarkdown }
