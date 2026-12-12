package dashboard

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

func TestEndpointCoverageMatchesExports(t *testing.T) {
	shared := orgs.Endpoint{Host: "shared.test", Role: result.RoleWebsite, Shared: true}
	list := []orgs.Organisation{
		{ID: "alpha", Name: "Alpha", Sector: orgs.SectorCentralGov,
			Endpoints:   []orgs.Endpoint{shared, {Host: "login.alpha.test", Role: result.RoleLogin}, {Host: "other.alpha.test", Role: result.RoleLogin}},
			MailDomains: []orgs.Domain{{Domain: "alpha.test"}}},
		{ID: "beta", Name: "Beta", Sector: orgs.SectorCentralGov,
			Endpoints:   []orgs.Endpoint{shared, {Host: "api.beta.test", Role: result.RoleAPI}},
			MailDomains: []orgs.Domain{{Domain: "beta.test"}}},
		{ID: "gamma", Name: "Gamma", Sector: orgs.SectorBanks,
			Endpoints: []orgs.Endpoint{{Host: "www.gamma.test", Role: result.RoleWebsite}, {Host: "api.gamma.test", Role: result.RoleAPI}}},
	}
	accepted := []result.Probe{{Name: result.ProbePQOnly, Outcome: result.OutcomeAccepted}}
	rejected := []result.Probe{
		{Name: result.ProbePQOnly, Outcome: result.OutcomeRejected},
		{Name: result.ProbePQP256, Outcome: result.OutcomeRejected},
		{Name: result.ProbePQP384, Outcome: result.OutcomeRejected},
	}
	timeout := []result.Probe{{Name: result.ProbePQOnly, Outcome: result.OutcomeError}}
	records := []result.Record{
		{Host: shared.Host, Role: shared.Role, OrgIDs: []string{"alpha", "beta"}, Probes: accepted},
		{Host: "login.alpha.test", Role: result.RoleLogin, OrgIDs: []string{"alpha"}, Probes: accepted},
		{Host: "other.alpha.test", Role: result.RoleLogin, OrgIDs: []string{"alpha"}, Probes: timeout},
		{Host: "old-api.alpha.test", Role: result.RoleAPI, OrgIDs: []string{"alpha"}, Probes: accepted},
		{Host: "api.beta.test", Role: result.RoleAPI, OrgIDs: []string{"beta"}, Probes: timeout},
		{Host: "old-api.beta.test", Role: result.RoleAPI, OrgIDs: []string{"beta"}, Probes: accepted},
		{Host: "mx.test", Role: result.RoleMail, MailFor: "old-alpha.test", OrgIDs: []string{"alpha"}, Probes: rejected},
		{Host: "mx.test", Role: result.RoleMail, MailFor: "beta.test", OrgIDs: []string{"beta"}, Probes: rejected},
		{Host: "api.gamma.test", Role: result.RoleAPI, OrgIDs: []string{"gamma"}, Probes: rejected},
	}
	s := assess.Summarise(list, result.Run{RunID: "2026-01-01T030000Z"}, records)
	dir := t.TempDir()
	if err := Build(dir, []assess.RunSummary{s}, Options{}); err != nil {
		t.Fatal(err)
	}
	read := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	html := string(read("index.html"))
	for _, row := range []struct {
		sector string
		cells  []string
	}{
		{"Banks and building societies", []string{"1", "0 / 1", "0 / 0", "1 / 1", "0 / 0"}},
		{"Central government departments", []string{"2", "2 / 2", "1 / 1", "0 / 1", "1 / 2"}},
		{"NHS trusts", []string{"0", "0 / 0", "0 / 0", "0 / 0", "0 / 0"}},
		{"All organisations", []string{"3", "2 / 3", "1 / 1", "1 / 2", "1 / 2"}},
	} {
		want := fmt.Sprintf(`<tr><th scope="row">%s</th>`, row.sector)
		for _, cell := range row.cells {
			want += fmt.Sprintf(`<td class="num">%s</td>`, cell)
		}
		if !strings.Contains(html, want+"</tr>") {
			t.Errorf("missing endpoint coverage row for %s", row.sector)
		}
	}

	fields := []string{"has_website_listed", "website_conclusive", "has_login_listed", "login_conclusive",
		"has_api_listed", "api_conclusive", "has_mail_listed", "mail_conclusive"}
	wantByID := map[string][]bool{
		"alpha": {true, true, true, true, false, false, true, false},
		"beta":  {true, true, false, false, true, false, true, true},
		"gamma": {true, false, false, false, true, true, false, false},
	}
	csvRows, err := csv.NewReader(strings.NewReader(string(read("data/latest.csv")))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var jsonRun struct {
		Organisations []struct {
			ID       string         `json:"id"`
			Coverage map[string]any `json:"coverage"`
		} `json:"organisations"`
	}
	if err := json.Unmarshal(read("data/latest.json"), &jsonRun); err != nil {
		t.Fatal(err)
	}
	if len(csvRows) != 1+len(wantByID) || len(jsonRun.Organisations) != len(wantByID) {
		t.Fatal("unexpected organisation count in exports")
	}
	for i, field := range fields {
		col := slices.Index(csvRows[0], field)
		if col < 0 {
			t.Errorf("CSV field %s missing", field)
			continue
		}
		for _, row := range csvRows[1:] {
			if want, ok := wantByID[row[2]]; !ok || row[col] != strconv.FormatBool(want[i]) {
				t.Errorf("CSV %s %s = %s", row[2], field, row[col])
			}
		}
		for _, o := range jsonRun.Organisations {
			if want, ok := wantByID[o.ID]; !ok || o.Coverage[field] != want[i] {
				t.Errorf("JSON %s %s = %v", o.ID, field, o.Coverage[field])
			}
		}
	}
}

func TestReferenceEntriesDisplayedSeparately(t *testing.T) {
	org := orgs.Organisation{ID: "monzo-bank", Name: "Monzo", Sector: orgs.SectorBanks,
		Endpoints: []orgs.Endpoint{{Host: "monzo.com", Role: result.RoleWebsite},
			{Host: "openbanking.monzo.com", Role: result.RoleAPI, Source: "https://example.test/api"}},
		MailDomains: []orgs.Domain{{Domain: "monzo.com", Source: "https://example.test/mail"}}}
	s := assess.Summarise([]orgs.Organisation{org}, result.Run{RunID: "2026-12-11T205902Z"}, nil)
	dir := t.TempDir()
	if err := Build(dir, []assess.RunSummary{s}, Options{}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"index.html", "org/monzo-bank.html"} {
		b, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil {
			t.Fatal(err)
		}
		html := string(b)
		if path == "index.html" && strings.Count(html, ">reference only<") != 2 {
			t.Error("API and mail cells should distinguish reference entries from missing results")
		}
		for _, want := range []string{"For reference only", `href="https://example.test/api">openbanking.monzo.com</a>`,
			`href="https://example.test/mail">monzo.com</a>`, "No observation for this listed address"} {
			if !strings.Contains(html, want) {
				t.Errorf("%s missing %q", path, want)
			}
		}
	}
}
