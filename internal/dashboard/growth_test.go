package dashboard

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
)

// Two organisations join after the first scan and arrive at level 2. The one
// present throughout never changes, so nothing here is an improvement.
func growthRuns() []assess.RunSummary {
	one, two := 1, 2
	const banks, health = "banks-and-building-societies", "nhs-trusts"
	return []assess.RunSummary{
		{RunID: "2026-01-01T030000Z", Date: "2026-01-01", Counts: map[string][6]int{banks: {0, 1, 0, 0, 0, 2}}, Orgs: []assess.Org{
			{ID: "always", Sector: banks, Level: &one},
			{ID: "unclear", Sector: banks},
			{ID: "later-bank", Sector: banks, NoAddressRecords: true},
			{ID: "later-trust", Sector: health, NoAddressRecords: true},
		}},
		{RunID: "2026-01-02T030000Z", Date: "2026-01-02", Counts: map[string][6]int{banks: {0, 1, 1, 0, 0, 1}}, Orgs: []assess.Org{
			{ID: "always", Sector: banks, Level: &one},
			{ID: "unclear", Sector: banks},
			{ID: "later-bank", Sector: banks, Level: &two},
			{ID: "later-trust", Sector: health, Level: &two, AtLeast: true},
		}},
	}
}

func TestScanGrowthSeparatesNewEntriesFromProgress(t *testing.T) {
	runs := growthRuns()
	if g := scanGrowth(runs, ""); g == nil || *g != (growth{Since: "2026-01-01", Until: "2026-01-02", Listed: 4, First: 2, Latest: 4, Fixed: 2, NoLevelOld: 1, NoLevelNow: 1}) {
		t.Fatalf("national growth %+v", g)
	}
	if g := scanGrowth(runs, "nhs-trusts"); g == nil || *g != (growth{Since: "2026-01-01", Until: "2026-01-02", Listed: 1, Latest: 1}) || !strings.Contains(g.Text(), "None appears in every scan") {
		t.Fatalf("sector without a fixed group %+v", g)
	}
	// A real change within the fixed group is still reported.
	two := 2
	runs[1].Orgs[0].Level = &two
	if g := scanGrowth(runs, ""); g.ReadyOld != 0 || g.ReadyNow != 1 {
		t.Fatalf("fixed group change %+v", g)
	}
	// A level can appear because evidence improved, so the fall is shown too.
	evidence := growthRuns()
	evidence[1].Orgs[1].Level = &two
	if g := scanGrowth(evidence, ""); g.ReadyNow != 1 || g.NoLevelOld != 1 || g.NoLevelNow != 0 ||
		!strings.Contains(g.Text(), "The number without enough evidence for a level was 1, then 0. Better evidence alone can change these figures.") {
		t.Fatalf("evidence change %+v", g)
	}
	// An organisation missing only from a middle scan leaves the fixed group.
	middle := growthRuns()[1]
	middle.Orgs[0].NoAddressRecords, middle.Orgs[0].Level = true, nil
	if g := scanGrowth([]assess.RunSummary{runs[1], middle, runs[1]}, ""); g == nil || *g != (growth{Since: "2026-01-02", Until: "2026-01-02", Listed: 4, First: 4, Latest: 4, Fixed: 3, ReadyOld: 2, ReadyNow: 2, NoLevelOld: 1, NoLevelNow: 1}) {
		t.Fatalf("gap in a middle scan %+v", g)
	}
	for _, complete := range [][]assess.RunSummary{nil, runs[:1], runs[1:], {runs[1], runs[1]}} {
		if g := scanGrowth(complete, ""); g != nil {
			t.Fatalf("unexpected note for %d scans: %+v", len(complete), g)
		}
	}
}

func TestPagesDoNotPresentGrowthAsReadiness(t *testing.T) {
	dir := t.TempDir()
	if err := Build(dir, growthRuns(), Options{}); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	var idx publicIndex
	if err := json.Unmarshal([]byte(read("data/index.json")), &idx); err != nil {
		t.Fatal(err)
	}
	// Only "unclear" was scanned without a level. The published total is unchanged.
	if r := idx.Runs[0]; r.Unknown != 3 || r.NotScanned != 2 || r.Scanned() != 2 || r.NoLevel() != 1 || r.Exact+r.Minimum+r.Unknown != r.Organisations {
		t.Fatalf("first run %+v", r)
	}
	if r := idx.Runs[1]; r.NotScanned != 0 || r.Unknown != 1 {
		t.Fatalf("latest run %+v", r)
	}
	home := read("index.html")
	for _, want := range []string{
		"The 1 January 2026 scan covered 2 of the 4 organisations listed now. The 2 January 2026 scan covered 4.",
		"Of the 2 in every scan, 0 were at level 2 or higher on 1 January 2026 and 0 on 2 January 2026.",
		"<td>0 of 2 scanned</td><td>1</td><td>2</td>",
	} {
		if !strings.Contains(home, want) {
			t.Errorf("home page lacks %q", want)
		}
	}
	bank := read("sector/banks-and-building-societies.html")
	if !strings.Contains(bank, "Of the 2 in every scan") || !strings.Contains(bank, `<td class="num">3</td><td class="num">2</td></tr>`) {
		t.Error("bank page hides how many organisations were scanned")
	}
	// No website visit was collected, which differs from a missing visit.
	council := read("sector/local-government.html")
	if strings.Count(council, `<td colspan="4">Visits not collected</td>`) != 2 {
		t.Error("council page presents uncollected visits as missing")
	}
	steady := t.TempDir()
	if err := Build(steady, growthRuns()[1:], Options{}); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(steady, "index.html")); err != nil || strings.Contains(string(b), "data-growth") {
		t.Errorf("unneeded note, %v", err)
	}
}
