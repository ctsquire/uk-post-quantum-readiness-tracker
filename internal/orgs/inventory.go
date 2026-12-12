package orgs

import (
	_ "embed"
	"encoding/json"
	"slices"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// The daily preparation script reads the same policy from the register checkout.
// Keep it outside the sector files so older scanners can still validate them.
//
//go:embed reference_only.json
var policyJSON []byte

var referenceOnly map[string]map[result.Role][]string

func init() {
	if err := json.Unmarshal(policyJSON, &referenceOnly); err != nil {
		panic(err)
	}
}

// Reference is a published address outside the measurement inventory.
type Reference struct {
	Role    result.Role `json:"role"`
	Address string      `json:"address"`
	Source  string      `json:"source"`
}

// Inventory separates the entries to scan and assess from those kept for
// reference. Match the role too: one name can serve both web and mail.
func (o Organisation) Inventory() (Organisation, []Reference) {
	rules := referenceOnly[o.ID]
	if len(rules) == 0 {
		return o, nil
	}
	inventory := o
	inventory.Endpoints, inventory.MailDomains = nil, nil
	var refs []Reference
	for _, e := range o.Endpoints {
		if slices.Contains(rules[e.Role], e.Host) {
			refs = append(refs, Reference{Role: e.Role, Address: e.Host, Source: e.Source})
		} else {
			inventory.Endpoints = append(inventory.Endpoints, e)
		}
	}
	for _, d := range o.MailDomains {
		if slices.Contains(rules[result.RoleMail], d.Domain) {
			refs = append(refs, Reference{Role: result.RoleMail, Address: d.Domain, Source: d.Source})
		} else {
			inventory.MailDomains = append(inventory.MailDomains, d)
		}
	}
	return inventory, refs
}
