package research

import "github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"

// dependencies includes all observed names, even when support is unknown.
// An organisation using several shared hosts contributes once per protocol.
func dependencies(list []assess.Org) []Dependency {
	rows := []Dependency{{Protocol: HTTPS, ControlledHosts: new(int)}, {Protocol: SMTP}}
	for i := range rows {
		row := &rows[i]
		shared := make(map[string]bool)
		for _, h := range distinctHosts(list, row.Protocol) {
			row.Hosts.add(h.PQ)
			row.LargestHost = max(row.LargestHost, len(h.Orgs))
			if len(h.Orgs) > 1 {
				row.SharedHosts++
				for _, id := range h.Orgs {
					shared[id] = true
				}
			} else if row.Protocol == HTTPS && h.Kind == assess.KindOwn {
				// Only web endpoints have a register field for TLS control.
				*row.ControlledHosts++
			}
		}
		row.SharedOrganisations = len(shared)
	}
	return rows
}
