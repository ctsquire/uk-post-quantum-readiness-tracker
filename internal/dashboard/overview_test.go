package dashboard

import (
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
)

func TestOverviewBands(t *testing.T) {
	const id = "banks-and-building-societies"
	counts := [6]int{1, 2, 3, 4, 5, 1}
	p := page{
		Index: publicIndex{Runs: []indexRow{{Organisations: 16}}},
		Latest: &assess.RunSummary{
			Counts:        map[string][6]int{"all": counts, id: counts},
			AtLeastCounts: map[string][5]int{"all": {0, 1, 2, 1, 0}},
		},
	}
	parts := p.Breakdown()
	for i, want := range []int{12, 2, 1, 1} {
		if parts[i].Count != want || parts[i].Percent != 100*float64(want)/16 {
			t.Errorf("incorrect band %d: %+v", i, parts[i])
		}
	}
	rows := p.Performance()
	if len(rows) != 1 || rows[0].ID != id || rows[0].Ready != 12 || rows[0].Total != 16 || rows[0].Share != "75.0" {
		t.Fatalf("incorrect sector totals: %+v", rows)
	}
	p.Latest.Counts = nil
	p.Index.Runs[0].Organisations = 0
	if len(p.Performance()) != 0 {
		t.Fatal("reported an unmeasured sector")
	}
	for _, part := range p.Breakdown() {
		if part.Length != 0 || part.Percent != 0 {
			t.Errorf("empty scan has a nonzero slice: %+v", part)
		}
	}
}
