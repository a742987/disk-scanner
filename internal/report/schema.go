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
	"complete":                "always; true only when the whole tree was walked",
	"status":                  "always: ok|timeout|interrupted|failed",
	"error":                   "present when status != ok",
	"elapsed_seconds":         "always",
	"stats":                   "always",
	"results":                 "always (may be [])",
	"access_errors":           "always (capped at 100)",
	"access_errors_total":     "always",
	"access_errors_truncated": "always",
	"disk_free_bytes":         "omitted when the volume query failed",
	"disk_total_bytes":        "omitted when the volume query failed",
	"catalog_version":         "always in builds with the embedded catalog",
	"agent_notes":             "omitted when empty; closed enumeration",
	"results_truncated":       "present only when --max-rows cut the list",
}

var statsConditions = map[string]string{
	"hinted_bytes": "always while the catalog is embedded; 0 means zero matches",
}

var rowConditions = map[string]string{
	"bytes":                "always",
	"human_size":           "always",
	"files":                "always",
	"inaccessible_entries": "always",
	"path":                 "always",
	"hint_key":             "envelope rows only; omitted when no rule matches",
	"category":             "envelope rows only; omitted when no rule matches",
	"advice":               "envelope rows only; omitted when no rule matches",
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
