package main

import (
	"encoding/json"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/research"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/scan"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

// The two organisations share a website, but only one lists mail. The older
// run predates baseline group recording and has no mail measurement.
func researchFixture(t *testing.T, list, raw string) result.Run {
	t.Helper()
	var register orgs.File
	if err := json.Unmarshal([]byte(recomputeOrgs), &register); err != nil {
		t.Fatal(err)
	}
	register.Organisations[1].MailDomains = []orgs.Domain{{Domain: "example.test", Source: "https://example.test/contact"}}
	data, err := json.Marshal(register)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(list, "central-government.json"), string(data))

	oldMeta, oldRecords := rawRun(researchOldID, "2026-12-01", "accepted")
	year := filepath.Join(raw, "2026")
	if err := os.Mkdir(year, 0o750); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(year, researchOldID+".run.json"), oldMeta)
	write(t, filepath.Join(year, researchOldID+".jsonl"), oldRecords)

	// A second run on the same day negotiates a hybrid on the website and
	// accepts it in a targeted test on just one of two mail servers.
	start := time.Date(2026, 12, 1, 6, 0, 0, 0, time.UTC)
	id := result.RunID(start)
	web := result.Record{
		Schema: result.SchemaVersion, RunID: id, StartedAt: start,
		OrgIDs: []string{"department-for-work-pensions", "hm-revenue-customs"},
		Host:   "www.gov.uk", Role: result.RoleWebsite, Port: 443,
		Probes: []result.Probe{{Name: result.ProbeBaseline, Outcome: result.OutcomeAccepted, KeyExchange: "X25519MLKEM768"}},
	}
	mail := func(host string, outcome result.Outcome) result.Record {
		return result.Record{
			Schema: result.SchemaVersion, RunID: id, StartedAt: start,
			OrgIDs: []string{"hm-revenue-customs"}, MailFor: "example.test",
			Host: host, Role: result.RoleMail, Port: 25,
			Probes: []result.Probe{
				{Name: result.ProbeBaseline, Outcome: result.OutcomeAccepted, KeyExchange: "X25519"},
				{Name: result.ProbePQOnly, Outcome: outcome},
				{Name: result.ProbePQP256, Outcome: result.OutcomeRejected},
				{Name: result.ProbePQP384, Outcome: result.OutcomeRejected},
			},
		}
	}
	records := []result.Record{web, mail("a.example.test", result.OutcomeAccepted), mail("b.example.test", result.OutcomeRejected)}
	meta := result.Run{
		Schema: result.SchemaVersion, RunID: id, StartedAt: start, FinishedAt: start.Add(time.Minute),
		Port25: result.Port25{Checked: true, Open: true}, Endpoints: len(records),
	}
	if _, err := scan.Write(raw, meta, records); err != nil {
		t.Fatal(err)
	}
	return meta
}

const researchOldID = "2026-12-01T030000Z"

func TestResearchReplay(t *testing.T) {
	list, raw, site := t.TempDir(), t.TempDir(), t.TempDir()
	meta := researchFixture(t, list, raw)
	before := hashTree(t, raw)

	read := func(name string, dst any) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(site, "data", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, dst); err != nil {
			t.Fatal(err)
		}
	}
	build := func(history string) research.Report {
		t.Helper()
		args := []string{"build", "-orgs", list, "-out", site, "-raw", history,
			"-build-commit", "code", "-org-commit", "current-list", "-raw-commit", "history"}
		if err := run(t.Context(), args, io.Discard, io.Discard); err != nil {
			t.Fatal(err)
		}
		var report research.Report
		read("research.json", &report)
		want := assess.BuildSource{Release: version, BuildCommit: "code", OrgListCommit: "current-list", RawCommit: "history"}
		if report.MethodVersion != research.MethodVersion || report.Build != want {
			t.Fatalf("wrong method or build provenance: %q %+v", report.MethodVersion, report.Build)
		}
		return report
	}
	report := build(raw)
	if !maps.Equal(before, hashTree(t, raw)) {
		t.Fatal("replay changed saved evidence")
	}
	if len(report.Runs) != 2 {
		t.Fatalf("expected both same-day runs, got %d", len(report.Runs))
	}
	old, current := report.Runs[0], report.Runs[1]
	if old.RunID != researchOldID || current.RunID != meta.RunID || current.PreviousRunID != researchOldID ||
		old.ScanOrgListCommit != "scan-register" || old.ScannerVersion != "0.1.0" ||
		current.ScanSource != (assess.ScanSource{}) || !current.FinishedAt.Equal(meta.FinishedAt) {
		t.Fatal("same-day order or scan provenance changed during replay")
	}
	if old.Comparison.Inconclusive != 1 || old.Comparison.NoMail != 1 || old.Comparison.Paired != 0 {
		t.Errorf("missing mail observation: %+v", old.Comparison)
	}
	if old.BothWebsiteHosts != 0 || current.BothWebsiteHosts != 1 {
		t.Errorf("distinct websites with dual support: got %d then %d, want 0 then 1", old.BothWebsiteHosts, current.BothWebsiteHosts)
	}
	// The shared website accounts for two stable links, but only one host.
	// Newly observed mail servers cannot establish gains or losses.
	wantChanges := []research.Change{
		{Protocol: research.HTTPS, Matched: 2, StableYes: 2},
		{Protocol: research.SMTP, Entered: 2},
	}
	if len(old.Changes) != 0 || !slices.Equal(current.Changes, wantChanges) {
		t.Errorf("unexpected matched changes: %+v then %+v", old.Changes, current.Changes)
	}
	var latest assess.RunSummary
	read("latest.json", &latest)
	want := research.Comparison{
		Total: 2, Paired: 1, Both: 1, NoMail: 1,
		Website: research.Counts{Yes: 2}, Mail: research.Counts{Yes: 1},
	}
	if current.Comparison != want || latest.RunID != current.RunID || len(latest.Orgs) != want.Total {
		t.Fatalf("wrong latest comparison: %+v, latest assessment %s", current.Comparison, latest.RunID)
	}
	for _, o := range latest.Orgs {
		if o.Coverage.WebsitePQ != tri.Yes || (o.ID == "hm-revenue-customs" && o.Coverage.MailPQ != tri.No) {
			t.Errorf("expected website support and mixed mail to preserve the all-mail assessment: %+v", o.Coverage)
		}
	}
	checkServices := func(r research.Run, mail research.Counts) {
		t.Helper()
		if len(r.Services) != 2 || r.Services[0].Protocol != research.HTTPS || r.Services[1].Protocol != research.SMTP ||
			r.Services[0].Shared != 1 || r.Services[0].Hosts != (research.Counts{Yes: 1}) || r.Services[1].Hosts != mail {
			t.Fatalf("%s: wrong distinct host counts: %+v", r.RunID, r.Services)
		}
		for _, s := range r.Services {
			hosts := s.Hosts.Yes + s.Hosts.No + s.Hosts.Unknown
			baselines := s.BaselineUnknown + s.BaselineOther
			for _, a := range s.Algorithms {
				baselines += a.Negotiated
				if a.Targeted.Yes+a.Targeted.No+a.Targeted.Unknown != hosts {
					t.Errorf("%s %s: %s targeted counts do not cover %d hosts", r.RunID, s.Protocol, a.Group, hosts)
				}
			}
			if len(s.Algorithms) != 3 || baselines != hosts {
				t.Errorf("%s %s: incomplete group or baseline counts: %+v", r.RunID, s.Protocol, s)
			}
		}
	}
	checkServices(old, research.Counts{})
	checkServices(current, research.Counts{Yes: 1, No: 1})
	checkGroup := func(s research.Service, targeted research.Counts, negotiated int) {
		t.Helper()
		for _, a := range s.Algorithms {
			if a.Group == "X25519MLKEM768" {
				if a.Targeted != targeted || a.Negotiated != negotiated {
					t.Errorf("%s: got %+v, want targeted %+v and negotiated %d", s.Protocol, a, targeted, negotiated)
				}
				return
			}
		}
		t.Errorf("%s missing X25519MLKEM768", s.Protocol)
	}
	checkGroup(old.Services[0], research.Counts{Yes: 1}, 0)
	checkGroup(current.Services[0], research.Counts{Unknown: 1}, 1)
	checkGroup(current.Services[1], research.Counts{Yes: 1, No: 1}, 0)

	// Reusing the output directory must not leave yesterday's research behind.
	if empty := build(t.TempDir()); empty.Runs == nil || len(empty.Runs) != 0 {
		t.Fatalf("want empty runs array after replay without history, got %#v", empty.Runs)
	}
}
