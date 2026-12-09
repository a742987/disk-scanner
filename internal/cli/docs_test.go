package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/a742987/disk-scanner/internal/catalog"
	"github.com/a742987/disk-scanner/internal/report"
)

var readmeFiles = []string{
	"README.md", "README.zh-CN.md", "README.zh-TW.md", "README.ja.md", "README.ko.md",
	"README.de.md", "README.fr.md", "README.es.md", "README.ru.md", "README.pt-BR.md",
}

func readRepoFile(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(raw)
}

// TestDocsContract turns the x10 maintenance rule into CI: every scan flag
// and the machine control plane must appear in every translated README, and
// every registered envelope field must appear in INSTALL §5.
func TestDocsContract(t *testing.T) {
	if len(flagDefs) > 20 {
		t.Errorf("flagDefs = %d, hard cap is 20", len(flagDefs))
	}
	for _, f := range flagDefs {
		// help/version are parser specials, not scan options advertised in
		// translated README tables.
		if f.name == "help" || f.name == "version" {
			continue
		}
		needle := "--" + f.name
		for _, name := range readmeFiles {
			if !strings.Contains(readRepoFile(t, name), needle) {
				t.Errorf("%s does not document %s", name, needle)
			}
		}
	}
	for _, name := range readmeFiles {
		doc := readRepoFile(t, name)
		for _, needle := range []string{
			"install.sh", "install.ps1", "Trusted source",
			"disks --json", "schema --json", "skills emit",
		} {
			if !strings.Contains(doc, needle) {
				t.Errorf("%s missing %q", name, needle)
			}
		}
	}

	install := readRepoFile(t, "INSTALL.md")
	doc := buildSchemaDoc()
	for _, table := range [][]report.FieldInfo{
		report.EnvelopeFields(), report.StatsFields(), report.RowDiffFields(),
		doc.Disks.Fields, doc.Disks.VolumeFields,
		doc.SetupCheck.Fields, doc.SetupCheck.CheckFields, doc.SetupCheck.EnvironmentFields,
	} {
		for _, f := range table {
			if !strings.Contains(install, "`"+f.Name+"`") && !strings.Contains(install, `"`+f.Name+`"`) {
				t.Errorf("INSTALL.md does not mention envelope field %q", f.Name)
			}
		}
	}
	for _, note := range report.AgentNoteValues() {
		if !strings.Contains(install, note) {
			t.Errorf("INSTALL.md does not mention agent note %q", note)
		}
	}
	for _, key := range []string{
		"is_admin", "has_console", "headless", "long_path_policy",
		"harness", "skills_root", "bin_dir", "bin_dir_writable", "bin_dir_on_path",
		"admin_remedy",
	} {
		if !strings.Contains(install, `"`+key+`"`) {
			t.Errorf("INSTALL.md environment example missing %q", key)
		}
	}
	for _, anchor := range []string{"no-net", "weak-net", "av-smartscreen", "wsl", "container", "no-curl-or-ps"} {
		if !strings.Contains(install, anchor) {
			t.Errorf("INSTALL.md environment matrix missing %q", anchor)
		}
	}

	skill := readRepoFile(t, filepath.Join("skills", "disk-scanner", "SKILL.md"))
	for _, needle := range []string{
		"--max-rows 800", "results_truncated", "agent_notes", "cloud_root_present",
		"**lower** `--min-size`", "**raise** `--min-size`",
		"SMART", "TRIM", "BitLocker", "recovery", "reinstall",
		"never assert", "net change", "consent",
	} {
		if !strings.Contains(skill, needle) {
			t.Errorf("SKILL.md missing %q", needle)
		}
	}
	if len(skill) > 8192 {
		t.Errorf("SKILL.md = %d bytes, over the 8192 B embed quota", len(skill))
	}
	if catalog.RawSize() > 65536 {
		t.Errorf("catalog = %d bytes, over the 65536 B quota", catalog.RawSize())
	}
	if len(skill)+catalog.RawSize() > 98304 {
		t.Errorf("embed total = %d bytes, over 98304 B", len(skill)+catalog.RawSize())
	}
}

// TestSubcommandBudget freezes the grammar surface (§4.3).
func TestSubcommandBudget(t *testing.T) {
	visible := 0
	for _, sc := range subcommandTable() {
		if !sc.Hidden {
			visible++
		}
	}
	if visible > 6 {
		t.Errorf("visible subcommands = %d, cap is 6 in v2.x", visible)
	}
	if len(setupFlagDefs) != 5 {
		t.Errorf("setupFlagDefs = %d, expected 5", len(setupFlagDefs))
	}
	scan := map[string]bool{}
	for _, f := range flagDefs {
		scan[f.name] = true
	}
	// setup has its own --json; the contract is that its exclusive flags
	// never leak into the scan parser.
	for _, name := range []string{"agent", "skill-dir", "check", "print-bin-dir"} {
		if scan[name] {
			t.Errorf("setup-only flag %q leaked into flagDefs", name)
		}
	}
}
