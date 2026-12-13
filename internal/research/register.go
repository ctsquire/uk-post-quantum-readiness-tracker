package research

import (
	"cmp"
	"slices"
	"strings"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
)

// summariseRegister counts each organisation once, even with several mail
// domains. Only the inventory decides scope. Review dates and service names
// describe the supplementary evidence and have no bearing on past runs.
func summariseRegister(list []orgs.Organisation, evidence []orgs.MailEvidence) RegisterSummary {
	byID := make(map[string]orgs.MailEvidence, len(evidence))
	for _, e := range evidence {
		byID[e.OrgID] = e
	}

	s := RegisterSummary{Total: len(list), Services: []ServiceUse{}}
	type serviceKey struct{ category, name string }
	services := make(map[serviceKey]ServiceUse)
	for _, o := range list {
		inventory, _ := o.Inventory()
		e, reviewed := byID[o.ID]
		switch {
		case len(inventory.MailDomains) > 0:
			s.InScope++
			continue
		case len(o.MailDomains) > 0:
			// All published domains were removed by the reference policy.
			s.ReferenceOnly++
			continue
		case !reviewed:
			s.Missing++
			continue
		}

		if s.OldestReview == "" || e.Reviewed < s.OldestReview {
			s.OldestReview = e.Reviewed
		}
		s.NewestReview = max(s.NewestReview, e.Reviewed)
		if e.Confidence != "documented" {
			s.Unverified++
			continue
		}
		s.Documented++
		if e.Service == "" {
			continue
		}
		key := serviceKey{e.Category, strings.ToLower(e.Service)}
		use := services[key]
		if use.Service == "" || e.Service < use.Service {
			use.Service = e.Service
		}
		use.Category = e.Category
		use.Organisations++
		services[key] = use
	}
	for _, use := range services {
		s.Services = append(s.Services, use)
	}
	slices.SortFunc(s.Services, func(a, b ServiceUse) int {
		return cmp.Or(cmp.Compare(a.Category, b.Category), cmp.Compare(a.Service, b.Service))
	})
	return s
}
