package assess

import (
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

// A customer-facing host can move between legal providers. Evidence must
// remain attached to the identity actually named in the stored run.
func TestBankTransferDoesNotReattributeOldRecords(t *testing.T) {
	const oldID, newID = "co-operative-bank", "coventry-building-society"
	const mainHost = "www.coventrybuildingsociety.co.uk"
	const brandHost = "bank.co-operativebank.co.uk"
	const smileHost = "bank.smile.co.uk"
	o := orgs.Organisation{
		ID: newID, Name: "Coventry Building Society", Sector: orgs.SectorBanks,
		Endpoints: []orgs.Endpoint{
			{Host: mainHost, Role: result.RoleWebsite},
			{Host: brandHost, Role: result.RoleLogin},
			{Host: smileHost, Role: result.RoleLogin},
		},
	}
	old := []result.Record{
		web(mainHost, result.RoleWebsite, acc, acc, acc, rej, rej, "unknown"),
		web(brandHost, result.RoleLogin, acc, acc, acc, rej, rej, "unknown"),
		web(smileHost, result.RoleLogin, acc, acc, acc, rej, rej, "unknown"),
	}
	old[0].OrgIDs = []string{newID}
	old[1].OrgIDs = []string{oldID}
	old[2].OrgIDs = []string{oldID}
	pre := ForOrg(o, old)
	if pre.Coverage.WebsitePQ != tri.Yes || pre.Coverage.LoginPQ != tri.Unknown {
		t.Fatalf("old provider observations wrongly attributed to Coventry: %+v", pre.Coverage)
	}
	for _, e := range pre.Endpoints[1:] {
		if !e.Missing || e.PQ != tri.Unknown {
			t.Errorf("transferred host must have missing new-provider evidence: %+v", e)
		}
	}
	// A post-transfer run explicitly observing the hosts under Coventry may
	// support the login assessment, but not control of the TLS operator.
	newRun := append([]result.Record(nil), old...)
	newRun[1].OrgIDs = []string{newID}
	newRun[2].OrgIDs = []string{newID}
	post := ForOrg(o, newRun)
	if post.Coverage.LoginPQ != tri.Yes {
		t.Fatalf("new provider observations were not recognised: %+v", post.Coverage)
	}
	for _, e := range post.Endpoints[1:] {
		if e.Missing || e.Terminator.Kind != KindUnknown {
			t.Errorf("unexpected missing observation or ownership assertion: %+v", e)
		}
	}
}
