package research

import (
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/diagnostic"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

func TestCauses(t *testing.T) {
	failure := func(name, reason string) result.Probe {
		return result.Probe{Name: name, Outcome: result.OutcomeError, Error: reason}
	}
	// Exercise the actual saved-record explanations, including unrelated
	// probes and repeated reasons on the same route.
	smtp := assess.ForEndpoint(result.Record{Role: result.RoleMail, Probes: []result.Probe{
		failure(result.ProbeBaseline, diagnostic.Timeout),
		failure(result.ProbePQP256, diagnostic.SMTP),
		failure(result.ProbePQP384, diagnostic.SMTP),
	}})
	dns := assess.ForEndpoint(result.Record{Role: result.RoleMail, Host: "mx.example", DNS: result.DNS{Error: diagnostic.DNS},
		Probes: []result.Probe{failure(result.ProbePQOnly, diagnostic.NoAddress)}})
	failedMX := func(reason string) assess.Endpoint {
		r := result.Record{Role: result.RoleMail, MailFor: "example.org", DNS: result.DNS{Error: reason}}
		for _, name := range []string{result.ProbeBaseline, result.ProbePQOnly, result.ProbePQP256, result.ProbePQP384} {
			r.Probes = append(r.Probes, result.Probe{Name: name, Outcome: result.OutcomeSkipped, Error: reason})
		}
		return assess.ForEndpoint(r)
	}
	alert := assess.ForEndpoint(result.Record{Role: result.RoleMail, Probes: []result.Probe{
		{Name: result.ProbePQOnly, Outcome: result.OutcomeRejected, Alert: "unexpected_message"},
		failure(result.ProbeTLS13Classic, diagnostic.SMTP),
	}})
	timeout := assess.ForEndpoint(result.Record{Role: result.RoleWebsite, Probes: []result.Probe{
		failure(result.ProbePQOnly, diagnostic.Timeout),
	}})
	unrelated := assess.ForEndpoint(result.Record{Role: result.RoleWebsite, Probes: []result.Probe{
		failure(result.ProbeTLS10, diagnostic.Timeout),
		{Name: result.ProbeTLS11, Outcome: result.OutcomeRejected, Alert: "unexpected_message"},
	}})
	blocked := assess.ForEndpoint(result.Record{Role: result.RoleMail, Probes: []result.Probe{
		{Name: result.ProbePQOnly, Outcome: result.OutcomeSkipped, Error: diagnostic.Port25},
	}})
	known := assess.Endpoint{Role: result.RoleWebsite, PQ: tri.Yes}
	negative := assess.Endpoint{Role: result.RoleMail, PQ: tri.No}
	positive := assess.Endpoint{Role: result.RoleMail, PQ: tri.Yes}
	missing := assess.Endpoint{Role: result.RoleMail, Missing: true}
	org := func(web assess.Endpoint, mail ...assess.Endpoint) assess.Org {
		return assess.Org{
			Coverage:  assess.Coverage{WebsitePQ: web.PQ, HasMail: len(mail) > 0},
			Endpoints: append([]assess.Endpoint{web, {Role: result.RoleLogin, Missing: true}}, mail...),
		}
	}
	var all []assess.Org
	for _, tc := range []struct {
		name string
		org  assess.Org
		want Causes
	}{
		{"no mail", org(timeout), Causes{}},
		{"paired despite missing route", org(known, positive, missing), Causes{}},
		{"partial negative", org(known, negative, smtp, smtp), Causes{SMTP: 1}},
		{"lookup and skipped offers", org(known, dns), Causes{DNS: 1}},
		{"failed MX lookup", org(known, failedMX(diagnostic.DNS)), Causes{DNS: 1}},
		{"no MX records", org(known, failedMX(diagnostic.NoMX)), Causes{DNS: 1}},
		{"MX lookup timed out", org(known, failedMX(diagnostic.Timeout)), Causes{DNS: 1}},
		{"MX and separate mail failure", org(known, failedMX(diagnostic.NoMX), smtp), Causes{Mixed: 1}},
		{"ambiguous hybrid alert", org(known, alert), Causes{Ambiguous: 1}},
		{"only website unresolved", org(timeout, positive, smtp), Causes{Timeout: 1}},
		{"missing records", org(assess.Endpoint{Role: result.RoleWebsite, Missing: true}, missing), Causes{Missing: 1}},
		{"mixed routes", org(known, dns, smtp), Causes{Mixed: 1}},
		{"mixed services", org(timeout, missing), Causes{Mixed: 1}},
		{"unrelated legacy probes", org(unrelated, negative), Causes{Other: 1}},
		{"blocked at collector", org(known, blocked), Causes{Collector: 1}},
		{"no diagnostic", org(known, assess.Endpoint{Role: result.RoleMail}), Causes{Other: 1}},
	} {
		all = append(all, tc.org)
		t.Run(tc.name, func(t *testing.T) {
			if got := causes([]assess.Org{tc.org}); got != tc.want {
				t.Errorf("causes = %+v, want %+v", got, tc.want)
			}
		})
	}
	c := causes(all)
	if c.Missing+c.DNS+c.SMTP+c.Ambiguous+c.Timeout+c.Mixed+c.Other+c.Collector != compare(all).Inconclusive {
		t.Errorf("diagnostics do not reconcile with inconclusive count: %+v", c)
	}
	if got := causes(nil); got != (Causes{}) {
		t.Errorf("empty causes = %+v", got)
	}
}
