package dashboard

import (
	"fmt"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
)

// growth separates new register entries from changes among the organisations
// present in every scan. Past scans are assessed against today's list, so an
// organisation added later has no level in an earlier scan.
type growth struct {
	First, Latest     int // organisations with records in the first and latest scan
	Fixed             int // organisations with records in every scan
	FixedOld, FixedAt int // of those, at level 2 or higher in the first and latest scan
}

// scanGrowth returns nil when every scan covered every listed organisation.
// An empty sector covers the whole assessment register.
func scanGrowth(runs []assess.RunSummary, sector string) *growth {
	seen := map[string]int{}
	covered := make([]int, len(runs))
	listed := 0
	for i, run := range runs {
		listed = 0
		for _, o := range run.Orgs {
			if sector != "" && o.Sector != sector {
				continue
			}
			listed++
			if !o.NoAddressRecords {
				covered[i]++
				seen[o.ID]++
			}
		}
	}
	complete := true
	for _, n := range covered {
		complete = complete && n == listed
	}
	if complete || len(runs) < 2 {
		return nil
	}
	g := &growth{First: covered[0], Latest: covered[len(runs)-1]}
	for _, n := range seen {
		if n == len(runs) {
			g.Fixed++
		}
	}
	ready := func(run assess.RunSummary) (n int) {
		for _, o := range run.Orgs {
			if (sector == "" || o.Sector == sector) && seen[o.ID] == len(runs) && o.Level != nil && *o.Level >= 2 {
				n++
			}
		}
		return n
	}
	g.FixedOld, g.FixedAt = ready(runs[0]), ready(runs[len(runs)-1])
	return g
}

// Text explains the comparison in the units shown beside each chart.
func (g growth) Text() string {
	s := fmt.Sprintf("The first scan covered %d of the organisations listed now and the latest covered %d. "+
		"A change in the totals can come from adding organisations.", g.First, g.Latest)
	if g.Fixed == 0 {
		return s + " None appears in every scan, so there is no like-for-like comparison."
	}
	return s + fmt.Sprintf(" Among the %d in every scan, the number at level 2 or higher was %d in the first and %d in the latest.",
		g.Fixed, g.FixedOld, g.FixedAt)
}
