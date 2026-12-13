package research

import (
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

var hybridGroups = [...]struct{ probe, group string }{
	{result.ProbePQOnly, "X25519MLKEM768"},
	{result.ProbePQP256, "SecP256r1MLKEM768"},
	{result.ProbePQP384, "SecP384r1MLKEM1024"},
}

type exchanges struct {
	baseline string
	targeted [len(hybridGroups)]tri.State
}

func readExchanges(r *result.Record) exchanges {
	var x exchanges
	base := r.ProbeByName(result.ProbeBaseline)
	ok := base != nil && base.Outcome == result.OutcomeAccepted
	if ok {
		x.baseline = base.KeyExchange
	}
	for i, g := range hybridGroups {
		p := r.ProbeByName(g.probe)
		// Older successful single-group offers lack an explicit group.
		// A contradictory group cannot establish targeted acceptance.
		if p != nil && p.KeyExchange != "" && p.KeyExchange != g.group {
			continue
		}
		x.targeted[i], _ = assess.HybridProbe(p, ok)
	}
	return x
}

// hostExchanges restricts the raw probes to the assessed inventory. A retired
// mail domain can share a server with a current one. Matching just the server
// name would let the retired record affect the result.
func hostExchanges(protocol string, records []result.Record, orgs []assess.Org) map[string]exchanges {
	role := result.RoleWebsite
	if protocol == SMTP {
		role = result.RoleMail
	}
	type link struct{ org, host, domain string }
	listed := make(map[link]bool)
	for _, o := range orgs {
		for _, e := range o.Endpoints {
			if e.Role == role && !e.Missing {
				listed[link{o.ID, e.Host, e.MailFor}] = true
			}
		}
	}
	out := make(map[string]exchanges)
	for i := range records {
		r := &records[i]
		if r.Role != role {
			continue
		}
		for _, id := range r.OrgIDs {
			if !listed[link{id, r.Host, r.MailFor}] {
				continue
			}
			name := hostName(r.Host)
			x := readExchanges(r)
			// Require agreement per field across repeated observations.
			if prev, seen := out[name]; seen {
				if x.baseline != prev.baseline {
					x.baseline = ""
				}
				for j, state := range x.targeted {
					if state != prev.targeted[j] {
						x.targeted[j] = tri.Unknown
					}
				}
			}
			out[name] = x
			break
		}
	}
	return out
}

func algorithms(s *Service, hosts []host, records []result.Record, orgs []assess.Org) {
	s.Algorithms = make([]Algorithm, len(hybridGroups))
	for i, g := range hybridGroups {
		s.Algorithms[i].Group = g.group
	}
	observations := hostExchanges(s.Protocol, records, orgs)
	for _, h := range hosts {
		x := observations[h.Name]
		hybrid := false
		for i, g := range hybridGroups {
			s.Algorithms[i].Targeted.add(x.targeted[i])
			if g.group == x.baseline {
				s.Algorithms[i].Negotiated++
				hybrid = true
			}
		}
		if x.baseline == "" {
			s.BaselineUnknown++
		} else if !hybrid {
			s.BaselineOther++
		}
	}
}
