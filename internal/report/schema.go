package report

import (
	"reflect"
	"strings"
)

// FieldInfo is one registered machine-contract field. `schema --json` emits
// these tables; they are generated from struct tags so they cannot drift
// from the encoder. Condition is prose for agents ("always", "present only
// when ..."), derived from omitempty unless a specific table overrides it.
type FieldInfo struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	Order     int    `json:"order"`
	Condition string `json:"condition"`
}

var envelopeConditions = map[string]string{
	"schema_version":          "always 2 (additive evolution never bumps it)",
	"tool":                    "always",
	"version":                 "always (build stamp; dev for local builds)",
	"root":                    "always",
	"threshold_bytes":         "always",
	"workers":                 "always",
	"complete":                "true only when the whole tree was walked; timeout/interrupt keep finalized folders only",
	"status":                  "ok|timeout|interrupted|failed",
	"error":                   "present when status != ok",
	"elapsed_seconds":         "wall clock, one decimal",
	"stats":                   "dirs_seen/dirs_scanned/files_seen/inaccessible/hinted_bytes; files counts hard links per entry",
	"results":                 "always (may be []); bytes desc, path asc tie-break; envelope rows add the interpretation tail",
	"access_errors":           "capped at 100; access_errors_total holds the true count",
	"access_errors_total":     "true count, even when the inline list is capped",
	"access_errors_truncated": "true when the inline list was capped",
	"disk_free_bytes":         "lpFreeBytesAvailableToCaller / f_bavail*f_frsize; omitted when the query fails",
	"disk_total_bytes":        "lpTotalNumberOfBytes / f_blocks*f_frsize; omitted when the query fails",
	"catalog_version":         "always in builds with the embedded catalog",
	"agent_notes":             "omitted when empty; closed enum: results_empty|coverage_gap_elevation|threshold_above_free_space|cloud_root_present; informational only",
	"results_truncated":       "present only when --max-rows cut the list; complete keeps its meaning",
	"reclaimable":             "omitted when no commonly-removed rows exist; category -> estimated bytes (outermost hit wins; an estimate, not a deletion promise)",
	"largest_files":           "omitted unless --files-top N > 0; bytes desc, path asc tie-break; same traversal, hard links per entry",
}

var statsConditions = map[string]string{
	"dirs_seen":    "directories discovered (root included)",
	"dirs_scanned": "directories whose own entries were read",
	"files_seen":   "regular files counted; hard links per entry",
	"inaccessible": "entries that could not be examined",
	"hinted_bytes": "always while the catalog is embedded; outermost catalog hit bytes; 0 = zero matches",
}

var largestFileConditions = map[string]string{
	"bytes": "file size in bytes",
	"path":  "display path; no extended-length prefix",
}

// LargestFileFields returns the largest_files[] element table.
func LargestFileFields() []FieldInfo {
	return FieldsOf(largestFileRow{}, largestFileConditions)
}

var rowConditions = map[string]string{
	"bytes":                "folder total in bytes",
	"human_size":           "1024-based legacy rendering",
	"files":                "regular files in the subtree; hard links per entry",
	"inaccessible_entries": "entries inside the subtree that could not be examined",
	"path":                 "display path; no extended-length prefix",
	"hint_key":             "envelope rows only; omitted when no rule matches",
	"category":             "envelope rows only; omitted when no rule matches",
	"advice":               "envelope rows only: commonly-removed|investigate|leave-alone",
}

// EnvelopeFields returns the top-level v2 envelope table in key order.
func EnvelopeFields() []FieldInfo {
	return fieldsOf(reflect.TypeOf(Envelope{}), envelopeConditions)
}

// StatsFields returns the stats object table in key order.
func StatsFields() []FieldInfo {
	return fieldsOf(reflect.TypeOf(envelopeStats{}), statsConditions)
}

// EnvelopeRowFields returns the envelope results[] row table (legacy fields
// plus the interpretation tail).
func EnvelopeRowFields() []FieldInfo {
	return fieldsOf(reflect.TypeOf(envelopeRow{}), rowConditions)
}

// LegacyRowFields returns the frozen legacy JSON/CSV row table.
func LegacyRowFields() []FieldInfo {
	return fieldsOf(reflect.TypeOf(jsonRow{}), rowConditions)
}

// RowDiffFields returns the difference table: envelope row fields that are
// NOT part of the legacy row schema.
func RowDiffFields() []FieldInfo {
	legacy := map[string]bool{}
	for _, f := range LegacyRowFields() {
		legacy[f.Name] = true
	}
	var out []FieldInfo
	for _, f := range EnvelopeRowFields() {
		if !legacy[f.Name] {
			out = append(out, f)
		}
	}
	return out
}

// AgentNoteValues returns the closed agent_notes enumeration in emission
// order.
func AgentNoteValues() []string {
	return []string{
		NoteResultsEmpty,
		NoteCoverageGapElevation,
		NoteThresholdAboveFreeSpace,
		NoteCloudRootPresent,
	}
}

// FieldsOf exposes the same tag-driven table for other contract structs
// (disks, setup --check). Conditions override the omitempty heuristic.
func FieldsOf(v any, conditions map[string]string) []FieldInfo {
	return fieldsOf(reflect.TypeOf(v), conditions)
}

// fieldsOf flattens anonymous structs (embedded legacy rows) and reads the
// json tags that actually drive encoding.
func fieldsOf(t reflect.Type, conditions map[string]string) []FieldInfo {
	var out []FieldInfo
	var walk func(reflect.Type)
	walk = func(t reflect.Type) {
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if f.Anonymous && f.Type.Kind() == reflect.Struct {
				walk(f.Type)
				continue
			}
			tag := f.Tag.Get("json")
			name := strings.Split(tag, ",")[0]
			if name == "-" {
				continue
			}
			if name == "" {
				name = f.Name
			}
			cond, ok := conditions[name]
			if !ok {
				if strings.Contains(tag, ",omitempty") {
					cond = "omitted when empty"
				} else {
					cond = "always"
				}
			}
			out = append(out, FieldInfo{
				Name:      name,
				Type:      jsonType(f.Type),
				Order:     len(out) + 1,
				Condition: cond,
			})
		}
	}
	walk(t)
	return out
}

func jsonType(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Ptr:
		return jsonType(t.Elem()) // optional presence is in Condition
	case reflect.Slice, reflect.Array:
		return "array<" + jsonType(t.Elem()) + ">"
	case reflect.Struct:
		return "object"
	case reflect.Map:
		return "object<" + jsonType(t.Key()) + "," + jsonType(t.Elem()) + ">"
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "bool"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return "int64"
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "uint64"
	case reflect.Float32, reflect.Float64:
		return "float64"
	default:
		return t.Kind().String()
	}
}
