package dashboard

import (
	"fmt"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
)

// growth separates changes in who was scanned from changes among the
// organisations present in every scan. Past scans are assessed against today's
// list, so an organisation the scan did not cover has no level.
type growth struct {
	Since, Until           string // dates of the first and latest scan
	Listed                 int    // organisations listed now
	First, Latest          int    // organisations with records in the first and latest scan
	Fixed                  int    // organisations with records in every scan
	ReadyOld, ReadyNow     int    // of those, at level 2 or higher in the first and latest scan
	NoLevelOld, NoLevelNow int    // of those, without enough evidence for a level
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
	first, latest := runs[0], runs[len(runs)-1]
	g := &growth{Since: first.Date, Until: latest.Date, Listed: listed, First: covered[0], Latest: covered[len(runs)-1]}
	for _, n := range seen {
		if n == len(runs) {
			g.Fixed++
		}
	}
	fixed := func(run assess.RunSummary) (ready, noLevel int) {
		for _, o := range run.Orgs {
			switch {
			case sector != "" && o.Sector != sector, seen[o.ID] != len(runs):
			case o.Level == nil:
				noLevel++
			case *o.Level >= 2:
				ready++
			}
		}
		return ready, noLevel
	}
	g.ReadyOld, g.NoLevelOld = fixed(first)
	g.ReadyNow, g.NoLevelNow = fixed(latest)
	return g
}

// Text gives the like-for-like figures shown beside each chart. It names both
// dates because a chart may leave out older scans.
func (g growth) Text() string {
	since, until := longDate(g.Since), longDate(g.Until)
	s := fmt.Sprintf("The %s scan covered %d of the %d organisations listed now. The %s scan covered %d. "+
		"Totals can change when organisations join the list or a scan misses them.", since, g.First, g.Listed, until, g.Latest)
	if g.Fixed == 0 {
		return s + " None appears in every scan, so there is no like-for-like comparison."
	}
	s += fmt.Sprintf(" Of the %d in every scan, %d were at level 2 or higher on %s and %d on %s.",
		g.Fixed, g.ReadyOld, since, g.ReadyNow, until)
	if g.NoLevelOld+g.NoLevelNow == 0 {
		return s
	}
	return s + fmt.Sprintf(" The number without enough evidence for a level was %d, then %d. "+
		"Better evidence alone can change these figures.", g.NoLevelOld, g.NoLevelNow)
}

func longDate(date string) string {
	t, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return date
	}
	return t.Format("2 January 2006")
}
