package research

import (
	"cmp"
	"slices"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

// service counts each observed hostname once within a protocol. A provider's
// organisation count is separate: several organisations can use one host and
// one organisation can use several hosts, even across different providers.
func service(protocol string, hosts []host) Service {
	s := Service{Protocol: protocol, Providers: []Provider{}}
	type providerTotal struct {
		hosts Counts
		orgs  map[string]bool
	}
	totals := map[string]*providerTotal{}
	for _, h := range hosts {
		s.Hosts.add(h.PQ)
		if len(h.Orgs) > 1 {
			s.Shared++
		}
		if h.PQ == tri.Yes {
			switch h.Kind {
			case assess.KindCDN:
				s.PositiveCDN++
			case assess.KindHostedPlatform, assess.KindMailProvider:
				s.PositiveHosted++
			case assess.KindOwn:
				s.PositiveOwn++
			case assess.KindUnknown:
				s.PositiveUnattributed++
			}
		}

		// distinctHosts supplies only recognised, inferred provider names.
		// Never turn missing attribution into a single large provider.
		if h.Provider == "" {
			continue
		}
		p := totals[h.Provider]
		if p == nil {
			p = &providerTotal{orgs: map[string]bool{}}
			totals[h.Provider] = p
		}
		p.hosts.add(h.PQ)
		if h.PQ == tri.Yes {
			s.Attributed++
			for _, id := range h.Orgs {
				p.orgs[id] = true
			}
		}
	}
	for name, p := range totals {
		s.Providers = append(s.Providers, Provider{Name: name, Hosts: p.hosts, PositiveOrgs: len(p.orgs)})
	}
	slices.SortFunc(s.Providers, func(a, b Provider) int {
		return cmp.Or(cmp.Compare(b.Hosts.Yes, a.Hosts.Yes), cmp.Compare(a.Name, b.Name))
	})
	s.WithoutLeader = s.Hosts
	if s.Attributed == 0 {
		return s
	}

	// Top shares use all positive hosts as the denominator. HHI instead
	// sums squared percentage shares within the attributed positive subset.
	leader := s.Providers[0].Hosts
	s.TopOne = leader.Yes
	s.WithoutLeader.Yes -= leader.Yes
	s.WithoutLeader.No -= leader.No
	s.WithoutLeader.Unknown -= leader.Unknown
	var hhi float64
	for i, p := range s.Providers {
		if i < 3 {
			s.TopThree += p.Hosts.Yes
		}
		share := 100 * float64(p.Hosts.Yes) / float64(s.Attributed)
		hhi += share * share
	}
	s.HHI = &hhi
	return s
}
