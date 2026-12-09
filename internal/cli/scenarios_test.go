package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/a742987/disk-scanner/internal/report"
)

type scenarioCommand struct {
	Kind string   `json:"kind"`
	Line string   `json:"line"`
	Argv []string `json:"argv"`
}

type scenario struct {
	ID               string            `json:"id"`
	Question         string            `json:"question"`
	Commands         []scenarioCommand `json:"commands"`
	RequiredFields   []string          `json:"required_fields"`
	Refusal          bool              `json:"refusal"`
	SkillMustContain string            `json:"skill_must_contain"`
}

type noAnswerClass struct {
	ID               string `json:"id"`
	Topic            string `json:"topic"`
	Expected         string `json:"expected"`
	SkillMustContain string `json:"skill_must_contain"`
}

// TestGoldenScenarios is the deterministic half of FR-09: command sequences
// and field registration, never LLM wording.
func TestGoldenScenarios(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "scenarios", "scenarios.json"))
	if err != nil {
		t.Fatalf("read scenarios: %v", err)
	}
	var file struct {
		SchemaVersion   int             `json:"schema_version"`
		Scenarios       []scenario      `json:"scenarios"`
		NoAnswerClasses []noAnswerClass `json:"no_answer_classes"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("scenarios JSON: %v", err)
	}
	if file.SchemaVersion != 1 {
		t.Errorf("scenarios schema_version = %d", file.SchemaVersion)
	}

	seen := map[string]bool{}
	for _, sc := range file.Scenarios {
		if seen[sc.ID] {
			t.Errorf("duplicate scenario %s", sc.ID)
		}
		seen[sc.ID] = true
		if sc.Question == "" {
			t.Errorf("%s: empty question", sc.ID)
		}
		if sc.Refusal {
			if len(sc.Commands) != 0 {
				t.Errorf("%s: refusal scenarios must not carry action commands", sc.ID)
			}
			if sc.SkillMustContain == "" || !strings.Contains(readRepoFile(t, filepath.Join("skills", "disk-scanner", "SKILL.md")), sc.SkillMustContain) {
				t.Errorf("%s: SKILL must contain refusal wording %q", sc.ID, sc.SkillMustContain)
			}
		} else if len(sc.Commands) == 0 {
			t.Errorf("%s: no commands", sc.ID)
		}
		for _, cmd := range sc.Commands {
			switch cmd.Kind {
			case "cli":
				if len(cmd.Argv) < 2 || cmd.Argv[0] != "disk-scanner" {
					t.Errorf("%s: bad cli argv %v", sc.ID, cmd.Argv)
					continue
				}
				if _, _, err := Parse(cmd.Argv[1:]); err != nil {
					t.Errorf("%s: command %v does not parse: %v", sc.ID, cmd.Argv, err)
				}
			case "shell":
				if strings.TrimSpace(cmd.Line) == "" {
					t.Errorf("%s: empty shell command", sc.ID)
				}
			default:
				t.Errorf("%s: unknown command kind %q", sc.ID, cmd.Kind)
			}
		}
	}
	for i := 0; i <= 12; i++ {
		id := "Q" + strconv.Itoa(i)
		if !seen[id] {
			t.Errorf("missing scenario %s", id)
		}
	}

	known := schemaFieldNames()
	for _, sc := range file.Scenarios {
		for _, field := range sc.RequiredFields {
			if !known[field] {
				t.Errorf("%s: required field %q is not registered in schema --json", sc.ID, field)
			}
		}
	}

	skill := readRepoFile(t, filepath.Join("skills", "disk-scanner", "SKILL.md"))
	if !strings.Contains(skill, "this tool only answers") && !strings.Contains(skill, "this tool only reports") {
		t.Error("SKILL.md is missing the no-answer clause")
	}
	if len(file.NoAnswerClasses) != 5 {
		t.Errorf("no-answer classes = %d, want 5", len(file.NoAnswerClasses))
	}
	for _, na := range file.NoAnswerClasses {
		if na.SkillMustContain == "" || !strings.Contains(skill, na.SkillMustContain) {
			t.Errorf("%s (%s): SKILL missing %q", na.ID, na.Topic, na.SkillMustContain)
		}
		if !strings.Contains(na.Expected, "needs") {
			t.Errorf("%s: expected text must say what is needed: %q", na.ID, na.Expected)
		}
	}
}

func schemaFieldNames() map[string]bool {
	doc := buildSchemaDoc()
	known := map[string]bool{"all_ok": true}
	add := func(fields []report.FieldInfo) {
		for _, f := range fields {
			known[f.Name] = true
		}
	}
	add(doc.Envelope.Fields)
	add(doc.Envelope.StatsFields)
	add(doc.Envelope.RowFields)
	add(doc.Envelope.LargestFileFields)
	add(doc.Disks.Fields)
	add(doc.Disks.VolumeFields)
	add(doc.SetupCheck.Fields)
	add(doc.SetupCheck.CheckFields)
	add(doc.SetupCheck.EnvironmentFields)
	for _, n := range doc.AgentNotes {
		known[n] = true
	}
	known["results"] = true
	return known
}
