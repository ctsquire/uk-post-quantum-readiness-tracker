package research

import (
	"maps"
	"slices"
	"strings"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

type host struct {
	Name     string
	PQ       tri.State
	Kind     assess.TerminatorKind
	Provider string
	Orgs     []string
}

func hostName(s string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(s), "."))
}

// distinctHosts counts the main website or the incoming mail servers in
// scope. The register has one website per organisation. Multiple domains
// can point to one mail server even within a single organisation.
func distinctHosts(orgs []assess.Org, protocol string) []host {
	var role result.Role
	switch protocol {
	case HTTPS:
		role = result.RoleWebsite
	case SMTP:
		role = result.RoleMail
	default:
		return nil
	}
	byName := make(map[string]host)
	for _, o := range orgs {
		for _, e := range o.Endpoints {
			if e.Role != role {
				continue
			}
			name := hostName(e.Host)
			if e.Missing || name == "" {
				// A missing record or failed MX lookup supplies no observed host.
				continue
			}
			kind, provider := attribution(e.Terminator)
			h, seen := byName[name]
			if !seen {
				h = host{Name: name, PQ: e.PQ, Kind: kind, Provider: provider}
			} else {
				// Resolve disagreements independently. A disputed provider
				// does not invalidate unanimous key exchange evidence.
				if h.PQ != e.PQ {
					h.PQ = tri.Unknown
				}
				if h.Kind != kind || h.Provider != provider {
					h.Kind, h.Provider = assess.KindUnknown, ""
				}
			}
			h.Orgs = append(h.Orgs, o.ID)
			byName[name] = h
		}
	}

	hosts := make([]host, 0, len(byName))
	for _, name := range slices.Sorted(maps.Keys(byName)) {
		h := byName[name]
		slices.Sort(h.Orgs)
		h.Orgs = slices.Compact(h.Orgs)
		hosts = append(hosts, h)
	}
	return hosts
}

// An unknown terminator can still carry the network owner's name. Neither
// that clue nor a documented operator is an inferred service provider.
func attribution(t assess.Terminator) (assess.TerminatorKind, string) {
	switch t.Kind {
	case assess.KindCDN, assess.KindHostedPlatform, assess.KindMailProvider:
		if name := strings.TrimSpace(t.Provider); name != "" {
			return t.Kind, name
		}
	case assess.KindOwn:
		return t.Kind, ""
	case assess.KindUnknown:
	}
	return assess.KindUnknown, ""
}
