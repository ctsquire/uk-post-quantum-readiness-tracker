package dashboard

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

func TestBuildEmpty(t *testing.T) {
	dir := t.TempDir()
	if err := Build(dir, nil, Options{RepoURL: "https://github.com/x/y"}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "No scans have run yet") {
		t.Fatal("empty state missing")
	}
}

func TestBuildEscapesAndRenders(t *testing.T) {
	o := orgs.Organisation{ID: "x", Name: `<script>alert(1)</script> Trust`, Sector: orgs.SectorNHSTrusts,
		Endpoints: []orgs.Endpoint{{Host: "www.x.test", Role: result.RoleWebsite}}}
	rec := result.Record{Host: "www.x.test", Role: result.RoleWebsite, OrgIDs: []string{"x"},
		Network: &result.Network{ASN: 13335},
		Probes: []result.Probe{
			{Name: result.ProbeBaseline, Outcome: result.OutcomeAccepted, Version: "TLS 1.3"},
			{Name: result.ProbePQOnly, Outcome: result.OutcomeAccepted},
			{Name: result.ProbeTLS10, Outcome: result.OutcomeRejected, Alert: "protocol_version"},
			{Name: result.ProbeTLS11, Outcome: result.OutcomeRejected, Alert: "protocol_version"},
		}}
	s := assess.Summarise([]orgs.Organisation{o}, result.Run{RunID: "2026-12-07T030000Z", Vantage: "test"}, []result.Record{rec})
	dir := t.TempDir()
	if err := Build(dir, []assess.RunSummary{s}, Options{RepoURL: "https://github.com/x/y"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "index.html"))
	html := string(b)
	if strings.Contains(html, "<script>alert(1)") {
		t.Fatal("organisation name not escaped")
	}
	for _, want := range []string{"via Cloudflare", "NHS trusts", "Level 2"} {
		if !strings.Contains(html, want) {
			t.Errorf("page missing %q", want)
		}
	}
	for _, f := range []string{"data/latest.json", "data/history.json", "data/runs/2026-12-07T030000Z.json"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Error(err)
		}
	}
	if !strings.Contains(html, `href="quantum.html">Certificate keys</a>`) {
		t.Error("certificate heading does not link to the resource page")
	}
	resourcePage, err := os.ReadFile(filepath.Join(dir, "quantum.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"RSA-2048", "ECDSA P-256", "not predict when"} {
		if !strings.Contains(string(resourcePage), want) {
			t.Errorf("resource page missing %q", want)
		}
	}
}

func TestHistoryPagesAndCSV(t *testing.T) {
	o := assess.Org{ID: "example", Name: `<script>bad</script>, Trust`, Sector: "nhs-trusts", Reasons: []string{"Reason <one>"}, Endpoints: []assess.Endpoint{{Host: "host.example", Role: result.RoleWebsite, Legacy: tri.Yes, NoFS: tri.No}, {Host: "mail.example", Role: result.RoleMail, Encrypted: tri.No}}}
	a := assess.RunSummary{RunID: "first", Date: "2026-01-01", Orgs: []assess.Org{o}, Counts: map[string][6]int{"all": {99, 1, 0, 0, 0, 1}}}
	b := a
	b.RunID = "second"
	b.Date = "2026-01-02"
	dir := t.TempDir()
	if err := Build(dir, []assess.RunSummary{a, b}, Options{}); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(dir, "org", "example.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"&lt;script&gt;bad&lt;/script&gt;", "first", "second", "Reason &lt;one&gt;", "host.example", "Legacy TLS: Yes", "Accepts no forward secrecy: No", "Mail encrypted: No"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("organisation page missing %q", want)
		}
	}
	if strings.Contains(string(page), "<script>bad") {
		t.Fatal("unescaped organisation name")
	}
	index, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"org/example.html", "data/latest.csv", "first", "second", "No level", "Level 1: Modern, not quantum-safe", "width: 0.9900990099009901%"} {
		if !strings.Contains(string(index), want) {
			t.Errorf("index missing %q", want)
		}
	}
	f, err := os.Open(filepath.Join(dir, "data", "latest.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[1][0] != "second" || rows[1][3] != o.Name {
		t.Fatalf("unexpected CSV: %#v", rows)
	}
	if len(rows[0]) != len(rows[1]) || !strings.Contains(strings.Join(rows[0], ","), "mail_encrypted") {
		t.Fatalf("coverage missing: %#v", rows)
	}
}

func TestRejectUnsafeOrgID(t *testing.T) {
	err := Build(t.TempDir(), []assess.RunSummary{{Orgs: []assess.Org{{ID: "../escape"}}}}, Options{})
	if err == nil {
		t.Fatal("unsafe ID accepted")
	}
}
