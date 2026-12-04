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
}
