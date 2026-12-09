// Package catalog ships the known-folder interpretation data: a versioned,
// embedded JSON rule set that labels scanned folders (hint_key / category /
// advice) without ever acting on them.
//
// Matching is a bounded glob over path SEGMENTS: literal characters plus '*'
// matching within one segment, applied to the trailing segments of the
// display path (the '\\?\' prefix already stripped). This keeps rules
// independent of drive letters and mount prefixes: a rule written as
// `Users/*/AppData/Local/pip/Cache` matches any folder ending in those
// segments. Case-insensitive on Windows, case-sensitive elsewhere. Data
// rules contain no regular expressions on purpose — the catalog must stay
// reviewable as data.
package catalog

import (
	_ "embed"
	"encoding/json"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// Advice is the closed safety vocabulary. Conservative first: new rules
// start at investigate; promoting to commonly-removed requires a fixture
// test and an owner review.
const (
	AdviceCommonlyRemoved = "commonly-removed"
	AdviceInvestigate     = "investigate"
	AdviceLeaveAlone      = "leave-alone"
)

// Rule is one catalog entry. HintKey is the only identifier; it is never
// renamed or deleted (auditability). Since records when the rule entered.
type Rule struct {
	HintKey  string `json:"hint_key"`
	Pattern  string `json:"pattern"`
	Category string `json:"category"`
	Advice   string `json:"advice"`
	Note     string `json:"note"`
	Since    string `json:"since"`
}

type file struct {
	CatalogVersion string `json:"catalog_version"`
	Rules          []Rule `json:"rules"`
}

type compiledRule struct {
	Rule
	segments []string
}

type catalog struct {
	version string
	rules   []compiledRule
	raw     []Rule
}

//go:embed catalog.json
var catalogJSON []byte

var (
	loadOnce sync.Once
	loaded   *catalog
)

func load() *catalog {
	loadOnce.Do(func() {
		var f file
		if err := json.Unmarshal(catalogJSON, &f); err != nil {
			// The payload is compiled in and gated by tests; a malformed
			// catalog is a build accident, not a runtime condition.
			panic("catalog: invalid embedded catalog.json: " + err.Error())
		}
		c := &catalog{version: f.CatalogVersion, raw: f.Rules}
		c.rules = make([]compiledRule, len(f.Rules))
		for i, r := range f.Rules {
			c.rules[i] = compiledRule{Rule: r, segments: splitPath(r.Pattern)}
		}
		loaded = c
	})
	return loaded
}

// Version returns the catalog_version embedded in the binary.
func Version() string { return load().version }

// Rules returns the full rule set in catalog order (a copy).
func Rules() []Rule {
	c := load()
	out := make([]Rule, len(c.raw))
	copy(out, c.raw)
	return out
}

// Categories returns the sorted set of categories present in the catalog.
func Categories() []string {
	seen := map[string]bool{}
	for _, r := range load().raw {
		seen[r.Category] = true
	}
	out := make([]string, 0, len(seen))
	for c := range seen {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// RawSize reports the embedded catalog's byte size (embed quota checks).
func RawSize() int { return len(catalogJSON) }

// Match returns the first rule whose pattern is a segment-suffix of path.
func Match(path string) (Rule, bool) {
	c := load()
	xseg := splitPath(path)
	ci := runtime.GOOS == "windows"
	for i := range c.rules {
		if matchSuffix(c.rules[i].segments, xseg, ci) {
			return c.rules[i].Rule, true
		}
	}
	return Rule{}, false
}

// Row is the minimal data HintedBytes needs; report passes scanner results.
type Row struct {
	Path  string
	Bytes int64
}

// HintedBytes implements the coverage numerator from the PRD: the bytes of
// rows that match a rule, with the OUTERMOST hit winning — a nested match
// under an already-counted hinted folder is not added again. The calculation
// is order-independent (it compares complete ancestor segment runs), so it
// stays correct whether the caller passes scanner-sorted rows or a fixture.
func HintedBytes(rows []Row) int64 {
	c := load()
	ci := runtime.GOOS == "windows"
	type matchedRow struct {
		segments []string
		bytes    int64
	}
	var matched []matchedRow
	hinted := map[string]bool{}
	for _, row := range rows {
		segs := splitPath(row.Path)
		hit := false
		for i := range c.rules {
			if matchSuffix(c.rules[i].segments, segs, ci) {
				hit = true
				break
			}
		}
		if !hit {
			continue
		}
		matched = append(matched, matchedRow{segments: segs, bytes: row.Bytes})
		hinted[segmentKey(segs, ci)] = true
	}
	var total int64
	for _, m := range matched {
		outermost := true
		for k := 1; k < len(m.segments); k++ {
			if hinted[segmentKey(m.segments[:k], ci)] {
				outermost = false
				break
			}
		}
		if outermost {
			total += m.bytes
		}
	}
	return total
}

// Reclaimable aggregates bytes by category for advice=commonly-removed rows.
// Like HintedBytes, the OUTERMOST commonly-removed match wins: deleting a
// cache tree and its nested cache twice is not additive. Rows whose advice
// is investigate/leave-alone never contribute, and they do not suppress a
// deletable child either. The returned map is nil when nothing qualifies.
func Reclaimable(rows []Row) map[string]int64 {
	c := load()
	ci := runtime.GOOS == "windows"
	type matchedRow struct {
		segments []string
		category string
		bytes    int64
	}
	var matched []matchedRow
	hinted := map[string]bool{}
	for _, row := range rows {
		segs := splitPath(row.Path)
		var rule Rule
		hit := false
		for i := range c.rules {
			if matchSuffix(c.rules[i].segments, segs, ci) {
				rule = c.rules[i].Rule
				hit = true
				break
			}
		}
		if !hit || rule.Advice != AdviceCommonlyRemoved {
			continue
		}
		matched = append(matched, matchedRow{segments: segs, category: rule.Category, bytes: row.Bytes})
		hinted[segmentKey(segs, ci)] = true
	}
	if len(matched) == 0 {
		return nil
	}
	out := map[string]int64{}
	for _, m := range matched {
		outermost := true
		for k := 1; k < len(m.segments); k++ {
			if hinted[segmentKey(m.segments[:k], ci)] {
				outermost = false
				break
			}
		}
		if outermost {
			out[m.category] += m.bytes
		}
	}
	return out
}

func segmentKey(segs []string, ci bool) string {
	if !ci {
		return strings.Join(segs, "/")
	}
	lower := make([]string, len(segs))
	for i, s := range segs {
		lower[i] = strings.ToLower(s)
	}
	return strings.Join(lower, "/")
}

// splitPath splits a display path on both separators and drops empty
// segments (POSIX leading '/', Windows trailing '\').
func splitPath(p string) []string {
	return strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' })
}

// matchSuffix reports whether pattern segments match the tail of path
// segments, in order.
func matchSuffix(pattern, path []string, ci bool) bool {
	if len(pattern) == 0 || len(pattern) > len(path) {
		return false
	}
	path = path[len(path)-len(pattern):]
	for i := range pattern {
		if !matchSegment(pattern[i], path[i], ci) {
			return false
		}
	}
	return true
}

func equalSegment(a, b string, ci bool) bool {
	if ci {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// matchSegment is a classic wildcard match limited to one path segment.
func matchSegment(pattern, s string, ci bool) bool {
	pr, sr := []rune(pattern), []rune(s)
	var star int = -1
	var mark int
	i, j := 0, 0
	for j < len(sr) {
		if i < len(pr) && pr[i] == '*' {
			star = i
			mark = j
			i++
			continue
		}
		if i < len(pr) && equalRune(pr[i], sr[j], ci) {
			i++
			j++
			continue
		}
		if star >= 0 {
			i = star + 1
			mark++
			j = mark
			continue
		}
		return false
	}
	for i < len(pr) && pr[i] == '*' {
		i++
	}
	return i == len(pr)
}

func equalRune(a, b rune, ci bool) bool {
	if a == b {
		return true
	}
	if !ci {
		return false
	}
	return strings.EqualFold(string(a), string(b))
}
