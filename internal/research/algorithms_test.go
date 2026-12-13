package research

import (
	"slices"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

func TestAlgorithmsSeparateNegotiationAndTargetedTests(t *testing.T) {
	var orgs []assess.Org
	var records []result.Record
	add := func(name string, probes ...result.Probe) {
		orgs = append(orgs, assess.Org{ID: name, Endpoints: []assess.Endpoint{{Role: result.RoleWebsite, Host: name}}})
		records = append(records, result.Record{Host: name, OrgIDs: []string{name}, Role: result.RoleWebsite, Probes: probes})
	}
	add("legacy",
		result.Probe{Name: result.ProbeBaseline, Outcome: result.OutcomeAccepted},
		result.Probe{Name: result.ProbePQOnly, Outcome: result.OutcomeAccepted})
	add("classical",
		result.Probe{Name: result.ProbeBaseline, Outcome: result.OutcomeAccepted, KeyExchange: "X25519"},
		result.Probe{Name: result.ProbePQOnly, Outcome: result.OutcomeClosed},
		result.Probe{Name: result.ProbePQP256, Outcome: result.OutcomeAccepted, KeyExchange: "SecP256r1MLKEM768"},
		result.Probe{Name: result.ProbePQP384, Outcome: result.OutcomeRejected, Alert: "unexpected_message"})
	add("hybrid",
		result.Probe{Name: result.ProbeBaseline, Outcome: result.OutcomeAccepted, KeyExchange: "SecP384r1MLKEM1024"},
		result.Probe{Name: result.ProbePQOnly, Outcome: result.OutcomeRejected},
		result.Probe{Name: result.ProbePQP256, Outcome: result.OutcomeSkipped})
	add("failed",
		result.Probe{Name: result.ProbeBaseline, Outcome: result.OutcomeError, KeyExchange: "X25519MLKEM768"},
		result.Probe{Name: result.ProbePQOnly, Outcome: result.OutcomeClosed},
		result.Probe{Name: result.ProbePQP256, Outcome: result.OutcomeError},
		result.Probe{Name: result.ProbePQP384, Outcome: result.OutcomeAccepted, KeyExchange: "X25519"})
	s := Service{Protocol: HTTPS}
	algorithms(&s, distinctHosts(orgs, HTTPS), records, orgs)
	want := []Algorithm{
		{Group: "X25519MLKEM768", Targeted: Counts{Yes: 1, No: 2, Unknown: 1}},
		{Group: "SecP256r1MLKEM768", Targeted: Counts{Yes: 1, Unknown: 3}},
		{Group: "SecP384r1MLKEM1024", Targeted: Counts{Unknown: 4}, Negotiated: 1},
	}
	if !slices.Equal(s.Algorithms, want) || s.BaselineOther != 1 || s.BaselineUnknown != 2 {
		t.Fatalf("unexpected algorithm counts %+v", s)
	}
}

func TestAlgorithmsSharedMailAndConflicts(t *testing.T) {
	orgs := []assess.Org{
		{ID: "a", Endpoints: []assess.Endpoint{
			{Role: result.RoleMail, Host: "mx.example", MailFor: "a.example"},
			{Role: result.RoleMail, Host: "missing.example", MailFor: "a.example", Missing: true},
		}},
		{ID: "b", Endpoints: []assess.Endpoint{{Role: result.RoleMail, Host: "MX.EXAMPLE.", MailFor: "b.example"}}},
	}
	hosts := distinctHosts(orgs, SMTP)
	accepted := []result.Probe{
		{Name: result.ProbeBaseline, Outcome: result.OutcomeAccepted, KeyExchange: "X25519MLKEM768"},
		{Name: result.ProbePQOnly, Outcome: result.OutcomeAccepted},
		{Name: result.ProbePQP384, Outcome: result.OutcomeAccepted},
	}
	records := []result.Record{
		{Host: "mx.example", Role: result.RoleMail, MailFor: "a.example", OrgIDs: []string{"old", "a"}, Probes: accepted},
		{Host: "MX.EXAMPLE.", Role: result.RoleMail, MailFor: "b.example", OrgIDs: []string{"b"}, Probes: accepted},
		{Host: "mx.example", Role: result.RoleMail, MailFor: "retired.example", OrgIDs: []string{"a"}},
		{Host: "mx.example", Role: result.RoleMail, MailFor: "a.example", OrgIDs: []string{"old"}},
		{Host: "mx.example", Role: result.RoleLogin, OrgIDs: []string{"a"}},
	}
	check := func(records []result.Record, x, p384 Counts, negotiated, unknown int) {
		t.Helper()
		s := Service{Protocol: SMTP}
		algorithms(&s, hosts, records, orgs)
		if s.Algorithms[0].Targeted != x || s.Algorithms[2].Targeted != p384 ||
			s.Algorithms[0].Negotiated != negotiated || s.BaselineUnknown != unknown || s.BaselineOther != 0 {
			t.Fatalf("unexpected shared host counts %+v", s)
		}
	}
	yes, missing := Counts{Yes: 1}, Counts{Unknown: 1}
	check(nil, missing, missing, 0, 1)
	check(records, yes, yes, 1, 0)
	records[1].Probes = []result.Probe{
		{Name: result.ProbeBaseline, Outcome: result.OutcomeAccepted, KeyExchange: "X25519"},
		{Name: result.ProbePQOnly, Outcome: result.OutcomeRejected},
		{Name: result.ProbePQP384, Outcome: result.OutcomeAccepted},
	}
	check(records, missing, yes, 0, 1)
	slices.Reverse(records)
	check(records, missing, yes, 0, 1)
}
