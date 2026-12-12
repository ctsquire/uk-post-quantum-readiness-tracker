package assess

import (
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

const ownSource = "https://org.test/technical/tls-operations"

type o = result.Outcome

const (
	acc = result.OutcomeAccepted
	rej = result.OutcomeRejected
	cls = result.OutcomeClosed
	er  = result.OutcomeError
)

// web builds a web record. probes: baseline, pq_only, tls13_classical, tls10, tls11.
func web(host string, role result.Role, base, pq, t13, t10, t11 o, term string) result.Record {
	r := result.Record{
		Host: host, Role: role, OrgIDs: []string{"org"},
		DNS: result.DNS{Probed: "192.0.2.1"},
		Probes: []result.Probe{
			{Name: result.ProbeBaseline, Outcome: base, Version: "TLS 1.3"},
			{Name: result.ProbePQOnly, Outcome: pq},
			{Name: result.ProbeTLS13Classic, Outcome: t13},
			{Name: result.ProbeTLS12NoFS, Outcome: rej},
			{Name: result.ProbeTLS10, Outcome: t10},
			{Name: result.ProbeTLS11, Outcome: t11},
		},
		HTTP: &result.HTTP{Status: 200, Headers: map[string]string{}},
	}
	// A modern server refuses a retired version with the protocol_version
	// alert; see retired() in endpoint.go.
	for i := 4; i <= 5; i++ {
		if r.Probes[i].Outcome == rej {
			r.Probes[i].Alert = "protocol_version"
		}
	}
	r.Probes = append(r.Probes, result.Probe{Name: result.ProbePQP256, Outcome: pq}, result.Probe{Name: result.ProbePQP384, Outcome: pq})
	switch term {
	case "cdn":
		r.Network = &result.Network{ASN: 13335, Name: "CLOUDFLARENET"}
	case "own":
		r.Network = &result.Network{ASN: 64500, Name: "EXAMPLE-BANK"}
	case "unknown":
		r.Network = &result.Network{}
	}
	switch {
	case base != acc:
		r.Probes[0].Version = ""
	case t13 != acc && pq != acc:
		r.Probes[0].Version = "TLS 1.2"
	}
	return r
}

func mailRec(host string, starttls bool, base, pq o) result.Record {
	return result.Record{
		Host: host, Role: result.RoleMail, MailFor: "org.test", OrgIDs: []string{"org"},
		Network: &result.Network{ASN: 64500, Name: "EXAMPLE"},
		SMTP:    &result.SMTP{Banner: "mx ESMTP", STARTTLSOffered: starttls},
		Probes: []result.Probe{
			{Name: result.ProbeBaseline, Outcome: base}, {Name: result.ProbePQOnly, Outcome: pq},
			{Name: result.ProbeTLS13Classic, Outcome: base},
			{Name: result.ProbePQP256, Outcome: pq}, {Name: result.ProbePQP384, Outcome: pq},
		},
	}
}

func TestMailEncryption(t *testing.T) {
	failedGreeting := &result.SMTP{Error: "banner: unexpected reply 421"}
	cases := []struct {
		name   string
		smtp   *result.SMTP
		probes []result.Probe
		want   tri.State
	}{
		{"baseline succeeds on retry", failedGreeting, []result.Probe{
			{Name: result.ProbeBaseline, Outcome: acc, Attempts: 2},
		}, tri.Yes},
		{"later probe succeeds after failed baseline", failedGreeting, []result.Probe{
			{Name: result.ProbeBaseline, Outcome: er}, {Name: result.ProbeTLS13Classic, Outcome: acc},
		}, tri.Yes},
		{"no STARTTLS in EHLO reply", &result.SMTP{Banner: "mx ESMTP"}, []result.Probe{
			{Name: result.ProbeBaseline, Outcome: er},
		}, tri.No},
		{"failed greeting without a handshake", failedGreeting, []result.Probe{
			{Name: result.ProbeBaseline, Outcome: er},
		}, tri.Unknown},
		{"advertised STARTTLS with rejected handshake", &result.SMTP{Banner: "mx ESMTP", STARTTLSOffered: true},
			[]result.Probe{{Name: result.ProbeBaseline, Outcome: rej}}, tri.Yes},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := result.Record{Role: result.RoleMail, SMTP: tc.smtp, Probes: tc.probes}
			if got := ForEndpoint(r).Encrypted; got != tc.want {
				t.Errorf("encrypted = %s, want %s", got, tc.want)
			}
		})
	}
}

func org(mail bool) orgs.Organisation {
	o := orgs.Organisation{ID: "org", Name: "Org", Sector: orgs.SectorBanks,
		Endpoints: []orgs.Endpoint{
			{Host: "www.org.test", Role: result.RoleWebsite, OwnOperatorSource: ownSource},
			{Host: "login.org.test", Role: result.RoleLogin, OwnOperatorSource: ownSource},
		}}
	if mail {
		o.MailDomains = []orgs.Domain{{Domain: "org.test"}}
	}
	return o
}

func TestLadder(t *testing.T) {
	good := func(h string, r result.Role, term string) result.Record {
		return web(h, r, acc, acc, acc, rej, rej, term)
	}
	classical := func(h string, r result.Role, term string) result.Record {
		return web(h, r, acc, rej, acc, rej, rej, term)
	}
	cases := []struct {
		name    string
		mail    bool
		recs    []result.Record
		level   int // -1 = nil
		atLeast bool
	}{
		{"TLS 1.0 on login host is level 0", false, []result.Record{
			good("www.org.test", result.RoleWebsite, "cdn"),
			web("login.org.test", result.RoleLogin, acc, rej, acc, acc, rej, "own"),
		}, 0, false},
		{"no TLS 1.3 is level 0", false, []result.Record{
			web("www.org.test", result.RoleWebsite, acc, rej, rej, rej, rej, "own"),
		}, 0, false},
		{"retired login cannot decide the current login's level", false, []result.Record{
			good("www.org.test", result.RoleWebsite, "own"),
			web("old.org.test", result.RoleLogin, acc, rej, rej, acc, rej, "own"),
			pqRec("login.org.test", result.RoleLogin, "own", "other"),
		}, -1, false},
		{"modern but classical is level 1", false, []result.Record{
			classical("www.org.test", result.RoleWebsite, "own"), classical("login.org.test", result.RoleLogin, "own"),
		}, 1, false},
		{"PQ only via CDN is level 2", false, []result.Record{
			good("www.org.test", result.RoleWebsite, "cdn"), classical("login.org.test", result.RoleLogin, "own"),
		}, 2, false},
		{"PQ on own login server is level 3; no mail listed so at least", false, []result.Record{
			good("www.org.test", result.RoleWebsite, "cdn"), good("login.org.test", result.RoleLogin, "own"),
		}, 3, true},
		{"PQ everywhere including mail is level 4", true, []result.Record{
			good("www.org.test", result.RoleWebsite, "cdn"), good("login.org.test", result.RoleLogin, "own"),
			mailRec("mx1.org.test", true, acc, acc),
		}, 4, false},
		{"mail without STARTTLS stops at 3", true, []result.Record{
			good("www.org.test", result.RoleWebsite, "own"), good("login.org.test", result.RoleLogin, "own"),
			mailRec("mx1.org.test", false, er, er),
		}, 3, false},
		{"website unreachable gives no level", false, []result.Record{
			web("www.org.test", result.RoleWebsite, er, er, er, er, er, "own"),
		}, -1, false},
		{"PQ probe timed out gives at-least-1, never 'not ready'", false, []result.Record{
			web("www.org.test", result.RoleWebsite, acc, er, acc, rej, rej, "own"),
			good("login.org.test", result.RoleLogin, "own"),
		}, 1, true},
		{"login host timed out: cannot confirm level 1", false, []result.Record{
			good("www.org.test", result.RoleWebsite, "own"),
			web("login.org.test", result.RoleLogin, er, er, er, er, er, "own"),
		}, -1, false},
		{"PQ refusal by hang-up counts as no only when baseline worked", false, []result.Record{
			web("www.org.test", result.RoleWebsite, acc, cls, acc, rej, rej, "own"),
			good("login.org.test", result.RoleLogin, "own"),
		}, 1, false},
		{"mail blocked at vantage point: at least 3", true, []result.Record{
			good("www.org.test", result.RoleWebsite, "own"),
			good("login.org.test", result.RoleLogin, "own"),
			{Host: "mx.org.test", Role: result.RoleMail, MailFor: "org.test", OrgIDs: []string{"org"}, Probes: []result.Probe{
				{Name: result.ProbeBaseline, Outcome: result.OutcomeSkipped},
				{Name: result.ProbePQOnly, Outcome: result.OutcomeSkipped},
			}},
		}, 3, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := ForOrg(org(c.mail), c.recs)
			if c.level == -1 {
				if a.Level != nil {
					t.Fatalf("want no level, got %d (%v)", *a.Level, a.Reasons)
				}
				return
			}
			if a.Level == nil {
				t.Fatalf("want level %d, got none (%v)", c.level, a.Reasons)
			}
			if *a.Level != c.level || a.AtLeast != c.atLeast {
				t.Fatalf("got level %d at-least=%v, want %d at-least=%v; reasons %v", *a.Level, a.AtLeast, c.level, c.atLeast, a.Reasons)
			}
			if len(a.Reasons) == 0 {
				t.Fatal("reasons must always be given")
			}
		})
	}
}

func TestLevel4ReplaysEveryListedMailDomain(t *testing.T) {
	o := org(true)
	o.MailDomains = append(o.MailDomains, orgs.Domain{Domain: "second.test"})
	first := mailRec("mx1.org.test", true, acc, acc)
	second := first // The same MX serves two domains, with separate attributions.
	second.MailFor = "second.test"
	refusal := mailRec("mx2.org.test", false, er, er)
	obsolete := refusal
	obsolete.MailFor = "removed.test"
	otherOrg := second
	otherOrg.OrgIDs = []string{"other"}

	for _, tc := range []struct {
		name    string
		mail    []result.Record
		level   int
		atLeast bool
		state   tri.State // both PQ and STARTTLS
	}{
		{"complete, obsolete refusal ignored", []result.Record{first, second, obsolete}, 4, false, tri.Yes},
		{"second domain missing for this organisation", []result.Record{first, otherOrg}, 3, true, tri.Unknown},
		{"another MX refuses despite missing domain", []result.Record{first, refusal}, 3, false, tri.No},
	} {
		t.Run(tc.name, func(t *testing.T) {
			records := []result.Record{
				pqRec("www.org.test", result.RoleWebsite, "own", o.ID),
				pqRec("login.org.test", result.RoleLogin, "own", o.ID),
			}
			got := ForOrg(o, append(records, tc.mail...))
			wantLevel(t, got, tc.level, tc.atLeast)
			if c := got.Coverage; c.MailPQ != tc.state || c.MailEncrypted != tc.state || !c.MailConclusive {
				t.Errorf("mail PQ %s, encrypted %s, conclusive %t", c.MailPQ, c.MailEncrypted, c.MailConclusive)
			}
		})
	}
}

func TestClosedWithoutBaselineIsUnknown(t *testing.T) {
	r := web("www.org.test", result.RoleWebsite, er, cls, cls, cls, cls, "own")
	e := ForEndpoint(r)
	if e.PQ != tri.Unknown || e.Legacy != tri.Unknown || e.Reachable != tri.Unknown {
		t.Fatalf("%+v", e)
	}
}

func TestMatchSuffix(t *testing.T) {
	rules := []suffixRule{{"login.platform.test", "Login"}, {".edge.test", "Edge"}}
	for _, tc := range []struct{ host, provider string }{
		{"LOGIN.platform.test.", "Login"},
		{"tenant.login.platform.test", ""},
		{"otherlogin.platform.test", ""},
		{"edge.test", "Edge"},
		{"Tenant.Region.Edge.Test.", "Edge"},
		{"otheredge.test", ""},
	} {
		got, ok := matchSuffix(tc.host, rules)
		if got != tc.provider || ok != (tc.provider != "") {
			t.Errorf("matchSuffix(%q) = (%q, %t), want provider %q", tc.host, got, ok, tc.provider)
		}
	}
}

func TestClassifyWeb(t *testing.T) {
	cases := []struct {
		name string
		rec  result.Record
		kind TerminatorKind
		prov string
	}{
		{"cname wins", result.Record{DNS: result.DNS{CNAME: "www.x.edgekey.net"}, Network: &result.Network{ASN: 64500}}, KindCDN, "Akamai"},
		{"cloudfront header in AWS", result.Record{Network: &result.Network{ASN: 16509},
			HTTP: &result.HTTP{Status: 200, Headers: map[string]string{"x-amz-cf-id": "abc"}}}, KindCDN, "Amazon CloudFront"},
		{"AWS without CDN headers is unverified", result.Record{Network: &result.Network{ASN: 16509},
			HTTP: &result.HTTP{Status: 200, Headers: map[string]string{"server": "awselb/2.0"}}}, KindUnknown, "AWS load balancer"},
		{"AWS with no HTTP is unknown", result.Record{Network: &result.Network{ASN: 16509}, HTTP: &result.HTTP{Error: "timeout"}}, KindUnknown, "Amazon cloud"},
		{"cloudflare ASN", result.Record{Network: &result.Network{ASN: 13335}}, KindCDN, "Cloudflare"},
		{"fastly headers", result.Record{Network: &result.Network{ASN: 64500},
			HTTP: &result.HTTP{Status: 200, Headers: map[string]string{"x-served-by": "cache-lhr7300-LHR", "x-timer": "S1"}}}, KindCDN, "Fastly"},
		{"unrecognised network", result.Record{Network: &result.Network{ASN: 64500, Name: "BANK"}}, KindUnknown, "BANK"},
		{"no ASN", result.Record{}, KindUnknown, ""},
	}
	for _, c := range cases {
		got := ClassifyWeb(c.rec)
		if got.Kind != c.kind || got.Provider != c.prov {
			t.Errorf("%s: got %+v", c.name, got)
		}
	}
}

func TestClassifyMail(t *testing.T) {
	for _, tc := range []struct {
		host     string
		kind     TerminatorKind
		provider string
	}{
		{"org-test.mail.protection.outlook.com", KindMailProvider, "Microsoft 365"},
		{"eu-smtp-inbound-1.mimecast.com", KindMailProvider, "Mimecast"},
		{"SMTP.Google.Com.", KindMailProvider, "Google Workspace"},
		{"othersmtp.google.com", KindUnknown, ""},
		{"tenant.smtp.google.com", KindUnknown, ""},
		{"aspmx.l.google.com", KindMailProvider, "Google Workspace"},
		{"alt1.aspmx.l.google.com", KindMailProvider, "Google Workspace"},
		{"otheraspmx.l.google.com", KindUnknown, ""},
	} {
		got := ClassifyMail(result.Record{Host: tc.host})
		if got.Kind != tc.kind || got.Provider != tc.provider {
			t.Errorf("%s: got %+v", tc.host, got)
		}
	}
}

func TestSummariseCountsSharedHostOnce(t *testing.T) {
	a := orgs.Organisation{ID: "a", Name: "A", Sector: orgs.SectorCentralGov,
		Endpoints: []orgs.Endpoint{{Host: "www.gov.test", Role: result.RoleWebsite, Shared: true}}}
	b := a
	b.ID, b.Name = "b", "B"
	r := web("www.gov.test", result.RoleWebsite, acc, acc, acc, rej, rej, "cdn")
	r.OrgIDs = []string{"a", "b"}
	s := Summarise([]orgs.Organisation{a, b}, result.Run{RunID: "x"}, []result.Record{r})
	if s.Edge.Total != 1 || s.Edge.PQViaCDN != 1 {
		t.Fatalf("edge = %+v", s.Edge)
	}
	if s.Counts["all"][2] != 2 {
		t.Fatalf("counts = %v", s.Counts)
	}
	if !s.Orgs[0].Endpoints[0].Shared {
		t.Fatal("shared flag lost")
	}
	// An organisation added after the run is unknown, not level 0.
	c := a
	c.ID, c.Name = "c", "C"
	c.Endpoints = []orgs.Endpoint{{Host: "www.c.test", Role: result.RoleWebsite}}
	s = Summarise([]orgs.Organisation{c}, result.Run{RunID: "x"}, []result.Record{r})
	if s.Orgs[0].Level != nil || s.Counts["all"][LevelUnknown] != 1 {
		t.Fatalf("new org should have no level: %+v", s.Orgs[0])
	}
}

func TestReferenceOnlyAndMissingObservations(t *testing.T) {
	monzo := orgs.Organisation{ID: "monzo-bank", Endpoints: []orgs.Endpoint{
		{Host: "monzo.com", Role: result.RoleWebsite},
		{Host: "web.monzo.com", Role: result.RoleLogin},
		{Host: "openbanking.monzo.com", Role: result.RoleAPI},
	}, MailDomains: []orgs.Domain{{Domain: "monzo.com"}}}
	fsa := dept("food-standards-agency", "Food Standards Agency", orgs.Endpoint{Host: "api.ratings.food.gov.uk", Role: result.RoleAPI})
	fsa.MailDomains = []orgs.Domain{{Domain: "food.gov.uk"}}
	records := []result.Record{
		pqRec("monzo.com", result.RoleWebsite, "cdn", monzo.ID),
		pqRec("web.monzo.com", result.RoleLogin, "unknown", monzo.ID),
		pqRec("www.gov.uk", result.RoleWebsite, "cdn", fsa.ID),
	}
	summary := Summarise([]orgs.Organisation{monzo, fsa}, result.Run{}, records)
	bank, agency := find(t, summary, monzo.ID), find(t, summary, fsa.ID)
	wantLevel(t, bank, 2, true)
	wantLevel(t, agency, 2, true)
	if len(bank.ReferenceOnly) != 2 || len(bank.Endpoints) != 2 || bank.Coverage.HasAPI || bank.Coverage.HasMail {
		t.Fatalf("unexpected bank inventory: %+v", bank)
	}
	if len(agency.ReferenceOnly) != 1 || agency.Coverage.HasAPI || !agency.Coverage.HasMail || agency.Coverage.MailPQ != tri.Unknown {
		t.Fatalf("unexpected agency inventory: %+v", agency)
	}

	// A positive historical result for a reference-only domain cannot
	// substitute for the missing measurement of another mail domain.
	monzo.Endpoints[1].OwnOperatorSource = ownSource
	monzo.MailDomains = append(monzo.MailDomains, orgs.Domain{Domain: "new.test"})
	old := mailRec("mx.test", true, acc, acc)
	old.OrgIDs, old.MailFor = []string{monzo.ID}, "monzo.com"
	mail := ForOrg(monzo, append(records, old))
	wantLevel(t, mail, 3, true)
	if !mail.Coverage.HasMail || mail.Coverage.MailConclusive || mail.Coverage.MailPQ != tri.Unknown {
		t.Fatalf("missing mail must leave level 4 unknown: %+v", mail)
	}

	// An additional API is in scope even for an organisation with an excluded API.
	monzo.Endpoints = append(monzo.Endpoints, orgs.Endpoint{Host: "new.test", Role: result.RoleAPI})
	missing := ForOrg(monzo, records)
	if missing.Level != nil || !missing.Coverage.HasAPI || missing.Coverage.AllWebTLS13 != tri.Unknown {
		t.Fatalf("missing API must leave foundations unknown: %+v", missing)
	}
	wantReason(t, missing, 0, "new.test")
}
