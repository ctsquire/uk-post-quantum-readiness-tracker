package research

import (
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

// changes compares adjacent runs only. A link is an organisation ID and
// observed hostname within one protocol. Entering or leaving the observations
// can reflect coverage alone, even when the register stays the same.
func changes(prev, curr []assess.Org) []Change {
	var out []Change
	for _, protocol := range []string{HTTPS, SMTP} {
		c := Change{Protocol: protocol}
		before := make(map[string]host)
		for _, h := range distinctHosts(prev, protocol) {
			before[h.Name] = h
			c.Left += len(h.Orgs)
		}
		for _, h := range distinctHosts(curr, protocol) {
			old := before[h.Name]
			common := commonOrgs(old.Orgs, h.Orgs)
			c.Left -= common
			c.Entered += len(h.Orgs) - common
			if common == 0 {
				continue
			}
			if old.PQ == tri.Unknown || h.PQ == tri.Unknown {
				c.Inconclusive += common
				continue
			}

			// Count the links affected by one shared service separately
			// from the number of distinct hosts that changed.
			c.Matched += common
			if old.Provider != "" && h.Provider != "" && old.Provider != h.Provider {
				c.ProviderSwitches += common
			}
			switch {
			case old.PQ == tri.No && h.PQ == tri.Yes:
				c.Gains += common
				c.GainHosts++
			case old.PQ == tri.Yes && h.PQ == tri.No:
				c.Losses += common
				c.LossHosts++
			case h.PQ == tri.Yes:
				c.StableYes += common
			default:
				c.StableNo += common
			}
		}
		out = append(out, c)
	}
	return out
}

// distinctHosts returns sorted, unique organisation IDs for each host.
func commonOrgs(a, b []string) int {
	n := 0
	for len(a) > 0 && len(b) > 0 {
		switch {
		case a[0] < b[0]:
			a = a[1:]
		case a[0] > b[0]:
			b = b[1:]
		default:
			n++
			a, b = a[1:], b[1:]
		}
	}
	return n
}
