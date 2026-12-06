package dashboard

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

func TestWebsiteCellAttribution(t *testing.T) {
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
	shared := orgs.Endpoint{Host: "www.platform.test", Role: result.RoleWebsite, Shared: true,
		Operator: "Platform Service", OperatorSource: "https://platform.test/about"}
	list := []orgs.Organisation{
		{ID: "a", Name: "Alpha", Sector: orgs.SectorCentralGov, Endpoints: []orgs.Endpoint{shared}},
		{ID: "b", Name: "Beta", Sector: orgs.SectorCentralGov, Endpoints: []orgs.Endpoint{shared}},
		{ID: "c", Name: "Gamma", Sector: orgs.SectorBanks, Endpoints: []orgs.Endpoint{{Host: "www.gamma.test", Role: result.RoleWebsite,
			Operator: "Site Host Ltd", OperatorSource: "https://sitehost.test/clients"}}},
		{ID: "d", Name: "Delta", Sector: orgs.SectorBanks, Endpoints: []orgs.Endpoint{{Host: "www.delta.test", Role: result.RoleWebsite}}},
		{ID: "e", Name: "Epsilon", Sector: orgs.SectorBanks, Endpoints: []orgs.Endpoint{{Host: "www.epsilon.test", Role: result.RoleWebsite,
			OwnOperatorSource: "https://epsilon.test/tls"}}},
	}
	platform := site(shared.Host, "a", "b")
	platform.Network.ASN = 54113 // Fastly
	recs := []result.Record{platform, site("www.gamma.test", "c"), site("www.delta.test", "d"), site("www.epsilon.test", "e")}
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
	tags := regexp.MustCompile(`<[^>]+>`)
	for id, want := range map[string]string{
		"a": "Yes via Fastly (shared platform)",
		"b": "Yes via Fastly (shared platform)",
		"c": "Yes (run by Site Host Ltd)",
		"d": "Yes (Operator unverified)",
		"e": "Yes (Documented organisational control)",
	} {
		_, afterLink, found := strings.Cut(html, `href="org/`+id+`.html"`)
		row, _, _ := strings.Cut(afterLink, "</tr>")
		_, afterRowHeader, hasRowHeader := strings.Cut(row, "</th>")
		cells := strings.Split(afterRowHeader, "</td>") // level, website, login, ...
		if !found || !hasRowHeader || len(cells) < 3 {
			t.Fatalf("missing comparison row or website cell for %s", id)
		}
		if got := strings.Join(strings.Fields(tags.ReplaceAllString(cells[1], "")), " "); got != want {
			t.Errorf("%s website cell = %q, want %q", id, got, want)
		}
	}
	if got := funcs["webPQ"].(func(assess.EdgeStats) int)(s.Edge); got != 4 {
		t.Errorf("webPQ = %d, want 4 (all four websites accept post-quantum); edge %+v", got, s.Edge)
	}
}
