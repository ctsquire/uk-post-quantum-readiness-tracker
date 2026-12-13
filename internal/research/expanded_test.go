package research

import (
	"crypto/sha256"
	"fmt"
	"testing"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

// One synthetic service. Only the first observed subscribers are actually
// named on its record. Every other approval must remain inconclusive.
func sharedFixture(n, observed int) (assess.RunSummary, []orgs.MailAuthorisation, []result.Record) {
	start := time.Date(2025, 1, 1, 10, 0, 0, 0, time.UTC)
	run := assess.RunSummary{RunID: result.RunID(start), Date: "2025-01-01", FinishedAt: start.Add(time.Minute)}
	var approvals []orgs.MailAuthorisation
	const domain = "example.test"
	mail := result.Record{Schema: result.SchemaVersion, Role: result.RoleMail, RunID: run.RunID, StartedAt: start.Add(time.Second), Port: 25, Host: "mx.example.test", MailFor: "EXAMPLE.TEST.", SMTP: &result.SMTP{Banner: "220 hello"}}
	var records []result.Record
	for i := range n {
		id := fmt.Sprintf("fixture-%03d", i)
		approvals = append(approvals, orgs.MailAuthorisation{OrgID: id, ServiceID: "shared", MailForSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(domain))), ValidFrom: run.Date, ValidUntil: run.Date})
		web := result.Record{Schema: result.SchemaVersion, Role: result.RoleWebsite, RunID: run.RunID, StartedAt: start, Port: 443, Host: id + ".example.test", OrgIDs: []string{id},
			Probes: []result.Probe{{Name: result.ProbeBaseline, Outcome: result.OutcomeAccepted, Version: "TLS 1.3", KeyExchange: "X25519MLKEM768"}}}
		records = append(records, web)
		if i < observed {
			mail.OrgIDs = append(mail.OrgIDs, id)
		}
		o := assess.Org{ID: id, Sector: "test", Endpoints: []assess.Endpoint{assess.ForEndpoint(web)}}
		o.Coverage.WebsitePQ = tri.Yes
		run.Orgs = append(run.Orgs, o)
	}
	return run, approvals, append(records, mail)
}

func TestSharedSupplementaryService(t *testing.T) {
	for _, n := range []int{211, 212, 251, 252, 258} {
		run, approvals, records := sharedFixture(258, n)
		for i := range 126 {
			o := assess.Org{ID: fmt.Sprintf("original-%d", i), Sector: "test"}
			if i < 88 {
				o.Coverage.WebsitePQ = tri.Yes
				o.Coverage.HasMail = true
				o.Endpoints = []assess.Endpoint{{Role: result.RoleMail, PQ: tri.No}}
			}
			run.Orgs = append(run.Orgs, o)
		}
		report := BuildCoverage([]assess.RunSummary{run}, assess.BuildSource{}, nil, nil, approvals, map[string][]result.Record{run.RunID: records})
		e := report.Expanded[0]
		if report.Runs[0].Comparison.Paired != 88 || run.Orgs[0].Coverage.HasMail || len(run.Orgs[0].Endpoints) != 1 {
			t.Fatal("baseline mutated")
		}
		if e.Authorised != 258 || e.Observed != n || e.Added != n || e.SharedPairs != n || e.Services != 1 || e.ObservedServices != 1 ||
			e.Comparison.Total != 384 || e.Comparison.Paired != 88+n || e.Comparison.Inconclusive != 258-n ||
			e.Gap != max(0, 212-n) || e.StretchGap != max(0, 252-n) {
			t.Fatalf("n=%d: %+v", n, e)
		}
		smtp := e.Infrastructure[1]
		if smtp.Hosts.No != 1 || smtp.SharedHosts != 1 || smtp.LargestHost != n {
			t.Errorf("shared host counted incorrectly: %+v", smtp)
		}
	}
}

func TestSupplementaryBoundaries(t *testing.T) {
	run, approvals, records := sharedFixture(2, 2)
	web, mail := records[0], records[2]
	base := CoverageRun{Comparison: compare(run.Orgs)}
	test := func(name string, want int, rows ...result.Record) {
		t.Helper()
		got := expand(run, base, approvals, rows)
		if got.Added != want {
			t.Errorf("%s: added %d, want %d", name, got.Added, want)
		}
	}
	test("both members", 2, records...)
	first, second := mail, mail
	first.OrgIDs = mail.OrgIDs[:1]
	second.OrgIDs = mail.OrgIDs[1:]
	test("separate subscribers, one route", 2, web, records[1], first, second)
	second.Probes = web.Probes
	test("dispute across subscribers", 0, web, records[1], first, second)
	second.Host = "other.example.test"
	test("missing membership on one route", 1, web, records[1], first, second)
	approvals = approvals[:1]
	test("one permission", 1, records...)
	test("no web", 0, mail)
	test("no mail", 0, web)
	test("duplicate", 1, web, mail, mail)
	unknown := mail
	unknown.Host = "mx2.example.test"
	unknown.SMTP = nil
	test("partial negative", 0, web, mail, unknown)
	yes := mail
	yes.SMTP = &result.SMTP{Banner: "220 hello", STARTTLSOffered: true}
	yes.Probes = web.Probes
	test("one confirmed positive", 1, web, yes, unknown)
	yes.Host = "MX.EXAMPLE.TEST."
	test("conflicting duplicate", 0, web, yes, mail)
	for name, change := range map[string]func(*result.Record){
		"wrong run":     func(r *result.Record) { r.RunID = "2025-01-01T090000Z" },
		"not a member":  func(r *result.Record) { r.OrgIDs = []string{"fixture-001"} },
		"wrong service": func(r *result.Record) { r.MailFor = "other.test" },
		"wrong port":    func(r *result.Record) { r.Port = 443 },
		"late":          func(r *result.Record) { r.StartedAt = run.FinishedAt.Add(time.Second) },
		"dns":           func(r *result.Record) { r.DNS.Error = "failed" },
		"empty host":    func(r *result.Record) { r.Host = "" },
	} {
		bad := mail
		change(&bad)
		test(name, 0, web, bad)
	}
	run.Port25 = result.Port25{Checked: true}
	test("blocked", 0, web, mail)
	run.Port25 = result.Port25{}
	run.FinishedAt = run.FinishedAt.Add(24 * time.Hour)
	test("expired by finish", 0, records...)
	approvals[0].ValidUntil = "2025-01-02"
	tomorrow := mail
	tomorrow.StartedAt = tomorrow.StartedAt.Add(24 * time.Hour)
	test("different UTC day", 0, web, tomorrow)
	run.FinishedAt = run.FinishedAt.Add(-24 * time.Hour)
	approvals[0].ValidFrom = "2025-01-02"
	test("future", 0, records...)
	approvals = nil
	test("withdrawn", 0, records...)
}

func TestDistinctServicesSharingHost(t *testing.T) {
	run, approvals, records := sharedFixture(2, 2)
	second := records[2]
	records[2].OrgIDs = second.OrgIDs[:1]
	second.OrgIDs = second.OrgIDs[1:]
	second.MailFor = "other.test"
	approvals[1].ServiceID = "other"
	approvals[1].MailForSHA256 = fmt.Sprintf("%x", sha256.Sum256([]byte(second.MailFor)))
	e := expand(run, CoverageRun{Comparison: compare(run.Orgs)}, approvals, append(records, second))
	hosts := e.Infrastructure[1]
	if e.Added != 2 || e.SharedPairs != 0 || e.Services != 2 || e.ObservedServices != 2 || hosts.SharedHosts != 1 || hosts.LargestHost != 2 {
		t.Fatalf("service count confused with host count: %+v", e)
	}
}
