package dashboard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// The website cell says "shared platform" only for a host that really is
// shared between listed organisations, and "run by X" for a host that only
// has a named operator (issue #12 review, finding 2).
func TestWebsitePlatformLabel(t *testing.T) {
	site := func(host string, ids ...string) result.Record {
		return result.Record{Host: host, Role: result.RoleWebsite, OrgIDs: ids,
			Network: &result.Network{ASN: 64500, Name: "EXAMPLE"},
			HTTP:    &result.HTTP{Status: 200, Headers: map[string]string{}},
			Probes: []result.Probe{
				{Name: result.ProbeBaseline, Outcome: result.OutcomeAccepted, Version: "TLS 1.3"},
				{Name: result.ProbePQOnly, Outcome: result.OutcomeAccepted},
				{Name: result.ProbeTLS10, Outcome: result.OutcomeRejected},
				{Name: result.ProbeTLS11, Outcome: result.OutcomeRejected},
			}}
	}
	shared := orgs.Endpoint{Host: "www.platform.test", Role: result.RoleWebsite, Shared: true}
	list := []orgs.Organisation{
		{ID: "a", Name: "Alpha", Sector: orgs.SectorCentralGov, Endpoints: []orgs.Endpoint{shared}},
		{ID: "b", Name: "Beta", Sector: orgs.SectorCentralGov, Endpoints: []orgs.Endpoint{shared}},
		{ID: "c", Name: "Gamma", Sector: orgs.SectorBanks, Endpoints: []orgs.Endpoint{{Host: "www.gamma.test", Role: result.RoleWebsite,
			Operator: "Site Host Ltd", OperatorSource: "https://sitehost.test/clients"}}},
		{ID: "d", Name: "Delta", Sector: orgs.SectorBanks, Endpoints: []orgs.Endpoint{{Host: "www.delta.test", Role: result.RoleWebsite}}},
	}
	recs := []result.Record{site("www.platform.test", "a", "b"), site("www.gamma.test", "c"), site("www.delta.test", "d")}
	s := assess.Summarise(list, result.Run{RunID: "2026-12-07T030000Z", Vantage: "test"}, recs)
	dir := t.TempDir()
	if err := Build(dir, []assess.RunSummary{s}, Options{RepoURL: "https://github.com/x/y"}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(b)
	if n := strings.Count(html, `Yes <span class="small">(shared platform)</span></td>`); n != 2 {
		t.Errorf("want the shared label on 2 website cells (Alpha, Beta), got %d", n)
	}
	if n := strings.Count(html, `Yes <span class="small">(run by Site Host Ltd)</span></td>`); n != 1 {
		t.Errorf("want the operator label on Gamma's website cell once, got %d", n)
	}
	if got := funcs["webPQ"].(func(assess.EdgeStats) int)(s.Edge); got != 3 {
		t.Errorf("webPQ = %d, want 3 (all three websites accept post-quantum); edge %+v", got, s.Edge)
	}
}
