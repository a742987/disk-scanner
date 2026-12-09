package skillfmt

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	diskscanner "github.com/a742987/disk-scanner"
)

var goldens = map[string]string{
	FormatClaude:   "claude.md",
	FormatCodex:    "codex.md",
	FormatCursor:   "cursor.mdc",
	FormatAgentsMD: "agents-md.md",
	FormatPlain:    "plain.txt",
}

func TestGoldenFormats(t *testing.T) {
	src := diskscanner.SkillMarkdown()
	for format, name := range goldens {
		got, err := Render(src, format)
		if err != nil {
			t.Errorf("%s: %v", format, err)
			continue
		}
		want, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatalf("%s golden: %v (regenerate with: disk-scanner skills emit --format %s > internal/skillfmt/testdata/%s)", format, err, format, name)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: output differs from testdata/%s; regenerate the goldens", format, name)
		}
	}
}

// TestAllFormatsChange proves every format is derived from the one embedded
// source: an appended byte must change all five outputs, otherwise a
// per-format hand edit could hide drift (FR-16).
func TestAllFormatsChange(t *testing.T) {
	src := diskscanner.SkillMarkdown()
	alt := append(append([]byte(nil), src...), []byte("\n<!-- drift probe -->\n")...)
	for _, format := range Names() {
		a, err := Render(src, format)
		if err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		b, err := Render(alt, format)
		if err != nil {
			t.Fatalf("%s alt: %v", format, err)
		}
		if bytes.Equal(a, b) {
			t.Errorf("%s did not change when the source changed", format)
		}
	}
}

func TestInfos(t *testing.T) {
	infos := Infos()
	if len(infos) != 5 {
		t.Fatalf("formats = %d, want 5", len(infos))
	}
	if strings.Join(Names(), ",") != "claude,codex,cursor,agents-md,plain" {
		t.Errorf("names = %v", Names())
	}
	for _, info := range infos {
		if info.Kind == "" || (info.Name != FormatPlain && info.Target == "") {
			t.Errorf("incomplete format info: %+v", info)
		}
	}
	harnesses := Harnesses()
	if len(harnesses) != 3 {
		t.Fatalf("harnesses = %d, want 3", len(harnesses))
	}
	for _, h := range harnesses {
		if h.Env == "" || h.Home == "" || !Valid(h.Format) {
			t.Errorf("incomplete harness: %+v", h)
		}
	}
}

func TestFrontmatterParsed(t *testing.T) {
	fm, err := parseFrontmatter(diskscanner.SkillMarkdown())
	if err != nil {
		t.Fatal(err)
	}
	if fm.name != "disk-scanner" || fm.description == "" {
		t.Errorf("frontmatter = %+v", fm)
	}
	if !bytes.Contains(fm.body, []byte("# disk-scanner")) {
		t.Error("body missing heading")
	}
}

func TestRenderUnknown(t *testing.T) {
	if _, err := Render(diskscanner.SkillMarkdown(), "nope"); err == nil {
		t.Error("unknown format must error")
	}
}
