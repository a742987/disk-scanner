package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func witness(pattern string) string {
	segs := strings.Split(pattern, "/")
	for i := range segs {
		segs[i] = strings.ReplaceAll(segs[i], "*", "x")
	}
	return `/fixture/` + strings.Join(segs, "/")
}

func TestCatalogShape(t *testing.T) {
	rules := Rules()
	if len(rules) < 80 {
		t.Fatalf("catalog has %d rules, want >= 80 (FR-04)", len(rules))
	}
	if RawSize() > 65536 {
		t.Errorf("catalog raw size %d > 65536 (embed quota)", RawSize())
	}
	keys := map[string]bool{}
	for _, r := range rules {
		if r.HintKey == "" || r.Pattern == "" || r.Category == "" || r.Note == "" || r.Since == "" {
			t.Errorf("incomplete rule: %+v", r)
		}
		if keys[r.HintKey] {
			t.Errorf("duplicate hint_key %q", r.HintKey)
		}
		keys[r.HintKey] = true
		switch r.Advice {
		case AdviceCommonlyRemoved, AdviceInvestigate, AdviceLeaveAlone:
		default:
			t.Errorf("%s: invalid advice %q", r.HintKey, r.Advice)
		}
		if b, err := json.Marshal(r); err != nil || len(b) > 800 {
			t.Errorf("%s: serialized %d bytes (limit 800), err=%v", r.HintKey, len(b), err)
		}
	}
	if Version() == "" {
		t.Error("empty catalog_version")
	}
	if len(Categories()) < 10 {
		t.Errorf("categories = %v, want the first-batch spread", Categories())
	}
}

// Every rule must carry its own fixture assertion: a witness path built from
// the pattern (wildcards filled) must resolve to that rule under first-match.
func TestEveryRuleHasFixtureWitness(t *testing.T) {
	for _, r := range Rules() {
		path := witness(r.Pattern)
		got, ok := Match(path)
		if !ok {
			t.Errorf("%s: witness %q does not match", r.HintKey, path)
			continue
		}
		if got.HintKey != r.HintKey {
			t.Errorf("witness %q resolved to %s, want %s", path, got.HintKey, r.HintKey)
		}
	}
}

func TestMatchSuffixAndCase(t *testing.T) {
	if _, ok := Match(`C:\Users\me\AppData\Local\pip\Cache`); !ok {
		t.Error("windows path suffix should match")
	}
	if _, ok := Match(`/home/me/.cache/pip`); !ok {
		t.Error("posix path suffix should match")
	}
	if _, ok := Match(`C:\Users\me\AppData\Local\pip\CacheExtra`); ok {
		t.Error("partial segment must not match")
	}
	if !matchSegment("CanonicalGroupLimited*", "CanonicalGroupLimited_1", true) {
		t.Error("in-segment wildcard failed")
	}
	if !matchSuffix(splitPath("a/*/c"), splitPath("a/b/c"), true) {
		t.Error("single-segment wildcard failed")
	}
	if matchSuffix(splitPath("a/*/c"), splitPath("a/b/x/c"), true) {
		t.Error("wildcard must not consume a separator")
	}
	if equalSegment("CACHE", "cache", false) {
		t.Error("POSIX matching must stay case-sensitive")
	}
	if !equalSegment("CACHE", "cache", true) {
		t.Error("Windows matching must be case-insensitive")
	}
}

func TestReclaimableOutermostAndAdvice(t *testing.T) {
	rows := []Row{
		{Path: `C:\Windows\Temp`, Bytes: 100}, // temp, commonly-removed (outermost)
		{Path: `C:\Windows\Temp\Users\me\AppData\Local\Google\Chrome\User Data\Default\Cache`, Bytes: 60}, // nested, suppressed
		{Path: `C:\Users\me\AppData\Local\pip\Cache`, Bytes: 80},                                          // package-cache
		{Path: `C:\Users\me\Downloads`, Bytes: 40},                                                        // investigate
		{Path: `C:\Windows\WinSxS`, Bytes: 200},                                                           // leave-alone
	}
	got := Reclaimable(rows)
	want := map[string]int64{"temp": 100, "package-cache": 80}
	if len(got) != len(want) {
		t.Fatalf("reclaimable = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("reclaimable[%s] = %d, want %d", k, got[k], v)
		}
	}
	if Reclaimable([]Row{{Path: `C:\Users\me\Downloads`, Bytes: 1}}) != nil {
		t.Error("investigate-only rows must yield no reclaimable map")
	}
}

func TestHintedBytesOutermostWins(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "catalog", "fixture_results.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Rows []Row `json:"rows"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	var total, hinted int64
	for _, r := range fixture.Rows {
		total += r.Bytes
	}
	hinted = HintedBytes(fixture.Rows)
	if hinted != 220 {
		t.Errorf("hinted_bytes = %d, want 220 (nested chrome hit must not double count)", hinted)
	}
	reversed := append([]Row(nil), fixture.Rows...)
	for i, j := 0, len(reversed)-1; i < j; i, j = i+1, j-1 {
		reversed[i], reversed[j] = reversed[j], reversed[i]
	}
	if got := HintedBytes(reversed); got != 220 {
		t.Errorf("hinted_bytes must be order-independent, got %d", got)
	}
	if coverage := float64(hinted) / float64(total); coverage < 0.60 {
		t.Errorf("fixture coverage = %.2f, want >= 0.60", coverage)
	}
}
