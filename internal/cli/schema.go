package cli

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/a742987/disk-scanner/internal/catalog"
	"github.com/a742987/disk-scanner/internal/report"
	"github.com/a742987/disk-scanner/internal/skillfmt"
)

// schema --json is the runtime self-description of EVERY machine-readable
// output surface (FR-06). Field tables are generated from struct tags; the
// only prose is the condition map and the command/exit-code tables, which
// live next to the code they describe.

const schemaSchemaVersion = 1

type flagInfo struct {
	Name       string `json:"name"`
	TakesValue bool   `json:"takes_value"`
	Usage      string `json:"usage"`
}

type subcommandInfo struct {
	Name    string `json:"name"`
	Usage   string `json:"usage"`
	Summary string `json:"summary"`
	Default bool   `json:"default,omitempty"`
	Hidden  bool   `json:"hidden,omitempty"`
}

type exitCodeInfo struct {
	Code    int    `json:"code"`
	Name    string `json:"name"`
	Meaning string `json:"meaning"`
}

type objectSchema struct {
	SchemaVersion     int                `json:"schema_version,omitempty"`
	Fields            []report.FieldInfo `json:"fields"`
	StatsFields       []report.FieldInfo `json:"stats_fields,omitempty"`
	RowFields         []report.FieldInfo `json:"row_fields,omitempty"`
	RowDiff           []report.FieldInfo `json:"row_diff,omitempty"`
	LargestFileFields []report.FieldInfo `json:"largest_file_fields,omitempty"`
	VolumeFields      []report.FieldInfo `json:"volume_fields,omitempty"`
	CheckFields       []report.FieldInfo `json:"check_fields,omitempty"`
	EnvironmentFields []report.FieldInfo `json:"environment_fields,omitempty"`
}

type catalogSchema struct {
	Version    string         `json:"catalog_version"`
	Categories []string       `json:"categories"`
	Rules      []catalog.Rule `json:"rules"`
}

type skillsFormatsSchema struct {
	Formats   []skillfmt.Info        `json:"formats"`
	Detection []skillfmt.HarnessInfo `json:"detection"`
}

type permissionModeInfo struct {
	Name                string `json:"name"`
	UAC                 bool   `json:"uac"`
	Admin               bool   `json:"admin"`
	RequiresInteractive bool   `json:"requires_interactive"`
	Description         string `json:"description"`
}

type schemaDoc struct {
	SchemaVersion   int                  `json:"schema_version"`
	Tool            string               `json:"tool"`
	Version         string               `json:"version"`
	Envelope        objectSchema         `json:"envelope"`
	Disks           objectSchema         `json:"disks"`
	SetupCheck      objectSchema         `json:"setup_check"`
	Schema          objectSchema         `json:"schema"`
	Flags           []flagInfo           `json:"flags"`
	SetupFlags      []flagInfo           `json:"setup_flags"`
	Subcommands     []subcommandInfo     `json:"subcommands"`
	ExitCodes       []exitCodeInfo       `json:"exit_codes"`
	AgentNotes      []string             `json:"agent_notes"`
	Catalog         catalogSchema        `json:"catalog"`
	SkillsFormats   skillsFormatsSchema  `json:"skills_formats"`
	PermissionModes []permissionModeInfo `json:"permission_modes"`
}

var disksTopConditions = map[string]string{
	"schema_version": "always 1 (independent subcommand axis)",
	"tool":           "always",
	"version":        "always",
	"volumes":        "always (may be [])",
}

var volumeConditions = map[string]string{
	"path":            "always; display form, never contains the \\\\?\\ prefix",
	"type":            "always: fixed|removable|network|other",
	"total_bytes":     "omitted when this volume's space query failed",
	"free_bytes":      "omitted when this volume's space query failed",
	"needs_elevation": "always; true when a full scan of this fixed volume needs an elevated token",
	"error":           "present when this volume could not be queried (other volumes unaffected)",
}

var checkTopConditions = map[string]string{
	"schema_version": "always 1 (independent subcommand axis)",
	"tool":           "always",
	"version":        "always",
	"all_ok":         "exit 0 iff true; skip counts as green",
	"checks":         "always: binary, envelope, skill",
	"environment":    "always; appended after checks, informational (never changes all_ok)",
}

var checkEntryConditions = map[string]string{
	"name":   "always",
	"status": "always: ok|fail|skip",
	"detail": "always",
}

var environmentConditions = map[string]string{
	"is_admin":         "always (bool); false means full-drive scans will miss system folders",
	"has_console":      "always (bool)",
	"headless":         "always (bool): no console OR DISK_SCANNER_NONINTERACTIVE in 1|true|yes|on",
	"long_path_policy": "always: enabled|disabled|unknown|n/a",
	"harness":          "always; checkEntry vocabulary (name=harness)",
	"skills_root":      "always; empty when no harness was detected",
	"bin_dir":          "always",
	"bin_dir_writable": "always; checkEntry vocabulary",
	"bin_dir_on_path":  "always; checkEntry vocabulary",
	"admin_remedy":     "present only when not elevated; one-sentence remedy to relay",
}

func buildSchemaDoc() schemaDoc {
	return schemaDoc{
		SchemaVersion: schemaSchemaVersion,
		Tool:          toolName,
		Version:       Version(),
		Envelope: objectSchema{
			SchemaVersion:     2,
			Fields:            report.EnvelopeFields(),
			StatsFields:       report.StatsFields(),
			RowFields:         report.EnvelopeRowFields(),
			RowDiff:           report.RowDiffFields(),
			LargestFileFields: report.LargestFileFields(),
		},
		Disks: objectSchema{
			SchemaVersion: disksSchemaVersion,
			Fields:        report.FieldsOf(disksReport{}, disksTopConditions),
			VolumeFields:  report.FieldsOf(volumeRow{}, volumeConditions),
		},
		SetupCheck: objectSchema{
			SchemaVersion:     1,
			Fields:            report.FieldsOf(checkReport{}, checkTopConditions),
			CheckFields:       report.FieldsOf(checkEntry{}, checkEntryConditions),
			EnvironmentFields: report.FieldsOf(environmentReport{}, environmentConditions),
		},
		Schema: objectSchema{
			SchemaVersion: schemaSchemaVersion,
			Fields:        report.FieldsOf(schemaDoc{}, nil),
		},
		Flags:       flagInfos(flagDefs),
		SetupFlags:  flagInfos(setupFlagDefs),
		Subcommands: subcommandTable(),
		ExitCodes:   exitCodeTable(),
		AgentNotes:  report.AgentNoteValues(),
		Catalog: catalogSchema{
			Version:    catalog.Version(),
			Categories: catalog.Categories(),
			Rules:      catalog.Rules(),
		},
		SkillsFormats: skillsFormatsSchema{
			Formats:   skillfmt.Infos(),
			Detection: skillfmt.Harnesses(),
		},
		PermissionModes: []permissionModeInfo{
			{
				Name:                "normal",
				UAC:                 false,
				Admin:               false,
				RequiresInteractive: false,
				Description:         "does not request elevation; uses the current token (an already-elevated session stays elevated); system folders may appear as Denied",
			},
			{
				Name:                "elevated",
				UAC:                 true,
				Admin:               true,
				RequiresInteractive: true,
				Description:         "UAC prompt; waits for the elevated child and relays --report -; exit 3 if UAC is unavailable or declined",
			},
		},
	}
}

func flagInfos(defs []flagDef) []flagInfo {
	out := make([]flagInfo, 0, len(defs))
	for _, d := range defs {
		out = append(out, flagInfo{Name: d.name, TakesValue: d.value, Usage: d.usage})
	}
	return out
}

func subcommandTable() []subcommandInfo {
	return []subcommandInfo{
		{Name: "scan", Usage: "disk-scanner [ROOT...] [OPTIONS]", Summary: "default action: scan roots and write reports", Default: true},
		{Name: "completion", Usage: "disk-scanner completion powershell|bash|zsh|fish [--auto-install]", Summary: "shell completion"},
		{Name: "setup", Usage: "disk-scanner setup [--agent auto|claude|none] [--skill-dir DIR] [--check [--json]] [--print-bin-dir]", Summary: "install/verify the embedded skill pack"},
		{Name: "disks", Usage: "disk-scanner disks [--json]", Summary: "scan-free volume inventory with per-volume timeout"},
		{Name: "schema", Usage: "disk-scanner schema --json", Summary: "runtime self-description of all machine surfaces"},
		{Name: "skills", Usage: "disk-scanner skills emit --format claude|codex|cursor|agents-md|plain", Summary: "render the embedded skill for a harness format"},
		{Name: "__complete", Usage: "disk-scanner __complete --line LINE [--word WORD]", Summary: "hidden completion protocol", Hidden: true},
	}
}

func exitCodeTable() []exitCodeInfo {
	return []exitCodeInfo{
		{Code: ExitOK, Name: "OK", Meaning: "success, full scan"},
		{Code: ExitPartial, Name: "Partial", Meaning: "partial results / some batch roots failed"},
		{Code: ExitUsage, Name: "Usage", Meaning: "bad command line, flag misuse, missing output directory"},
		{Code: ExitAdmin, Name: "Admin", Meaning: "elevation required or UAC unreachable"},
		{Code: ExitNoRootDir, Name: "NoRootDir", Meaning: "root missing/not a directory, or all batch roots failed"},
	}
}

func runSchema(_ *Options, stdout, stderr io.Writer) int {
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(buildSchemaDoc()); err != nil {
		fmt.Fprintf(stderr, "disk-scanner schema: %v\n", err)
		return ExitPartial
	}
	return ExitOK
}
