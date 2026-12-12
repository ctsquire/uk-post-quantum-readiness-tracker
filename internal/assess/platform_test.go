package assess

import (
	"strings"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

// Tests for issue #12: shared hosts and hosted platforms must never give an
// organisation credit for work someone else did.

// pqRec is a web record that accepts post-quantum key exchange and has the
// basics (TLS 1.3, no TLS 1.0/1.1) in place.
func pqRec(host string, role result.Role, term string, owners ...string) result.Record {
	r := web(host, role, acc, acc, acc, rej, rej, term)
	r.OrgIDs = owners
	return r
}

// classicRec is a modern web record without post-quantum key exchange.
func classicRec(host string, role result.Role, term string, owners ...string) result.Record {
	r := web(host, role, acc, rej, acc, rej, rej, term)
	r.OrgIDs = owners
	return r
}

func dept(id, name string, extra ...orgs.Endpoint) orgs.Organisation {
	return orgs.Organisation{ID: id, Name: name, Sector: orgs.SectorCentralGov,
		Endpoints: append([]orgs.Endpoint{{Host: "www.gov.uk", Role: result.RoleWebsite, Shared: true,
			Operator: "Government Digital Service", OperatorSource: "https://www.gov.uk/help/about-govuk"}}, extra...)}
}

func find(t *testing.T, s RunSummary, id string) Org {
	t.Helper()
	for _, o := range s.Orgs {
		if o.ID == id {
			return o
		}
	}
	t.Fatalf("organisation %s missing", id)
	return Org{}
}

func wantLevel(t *testing.T, a Org, level int, atLeast bool) {
	t.Helper()
	if a.Level == nil {
		t.Fatalf("%s: want level %d, got none (%v)", a.ID, level, a.Reasons)
	}
	if *a.Level != level || a.AtLeast != atLeast {
		t.Fatalf("%s: got level %d at-least=%v, want %d at-least=%v; reasons %q", a.ID, *a.Level, a.AtLeast, level, atLeast, a.Reasons)
	}
}

func wantReason(t *testing.T, a Org, step int, parts ...string) {
	t.Helper()
	if step >= len(a.Reasons) {
		t.Fatalf("%s: no reason for step %d: %q", a.ID, step, a.Reasons)
	}
	for _, p := range parts {
		if !strings.Contains(a.Reasons[step], p) {
			t.Errorf("%s: reason %d %q does not contain %q", a.ID, step, a.Reasons[step], p)
		}
	}
}

// An organisation whose only non-CDN post-quantum host is shared must not
// reach level 3 - for example a sign-in platform listed for many
// departments. The organisation that does run its own post-quantum server
// still gets level 3.
func TestSharedHostNeverGivesLevel3(t *testing.T) {
	shared := orgs.Endpoint{Host: "signin.shared.test", Role: result.RoleLogin, Shared: true}
	a := orgs.Organisation{ID: "a", Name: "A", Sector: orgs.SectorBanks,
		Endpoints: []orgs.Endpoint{{Host: "www.a.test", Role: result.RoleWebsite}, shared}}
	b := orgs.Organisation{ID: "b", Name: "B", Sector: orgs.SectorBanks,
		Endpoints: []orgs.Endpoint{{Host: "www.b.test", Role: result.RoleWebsite, OwnOperatorSource: ownSource}, shared}}
	recs := []result.Record{
		pqRec("www.a.test", result.RoleWebsite, "cdn", "a"),
		pqRec("www.b.test", result.RoleWebsite, "own", "b"),
		pqRec("signin.shared.test", result.RoleLogin, "own", "a", "b"),
	}
	s := Summarise([]orgs.Organisation{a, b}, result.Run{RunID: "x"}, recs)

	oa := find(t, s, "a")
	wantLevel(t, oa, 2, false)
	if oa.Coverage.OwnServerPQ != tri.No || !oa.Coverage.HasOwnWeb {
		t.Fatalf("own-server coverage = %v, has own = %v", oa.Coverage.OwnServerPQ, oa.Coverage.HasOwnWeb)
	}
	wantReason(t, oa, 2, "None of the web results qualifies")
	// The shared login still counts for coverage: visitors there really are
	// protected.
	if oa.Coverage.LoginPQ != tri.Yes {
		t.Fatalf("login coverage = %v", oa.Coverage.LoginPQ)
	}

	ob := find(t, s, "b")
	wantLevel(t, ob, 3, true) // no mail listed, so level 4 can't be confirmed
	wantReason(t, ob, 2, "www.b.test (website)", "public source documenting control by B")

	// The headline split counts the shared host as a platform, not as
	// anyone's own server.
	if s.Edge.PQOwn != 1 || s.Edge.PQPlatform != 1 || s.Edge.PQViaCDN != 1 || s.Edge.Total != 3 {
		t.Fatalf("edge = %+v", s.Edge)
	}
}

// The raw record alone is enough to spot a shared host: a past run where
// several organisations were listed for a host still treats it as shared,
// even if today's list entry forgot the flag.
func TestSharedInRawRecordIsShared(t *testing.T) {
	a := orgs.Organisation{ID: "a", Name: "A", Sector: orgs.SectorBanks,
		Endpoints: []orgs.Endpoint{{Host: "www.a.test", Role: result.RoleWebsite}, {Host: "signin.shared.test", Role: result.RoleLogin}}}
	recs := []result.Record{
		pqRec("www.a.test", result.RoleWebsite, "cdn", "a"),
		pqRec("signin.shared.test", result.RoleLogin, "own", "a", "z"),
	}
	oa := ForOrg(a, recs)
	wantLevel(t, oa, 2, false)
}

func TestEdgeCountsEachWebHostOnce(t *testing.T) {
	records := []result.Record{
		pqRec("own.test", result.RoleWebsite, "own", "a"),
		pqRec("own.test", result.RoleLogin, "own", "a"),
		pqRec("shared.test", result.RoleWebsite, "own", "a"),
		pqRec("shared.test", result.RoleLogin, "own", "b"),
		pqRec("cdn.test", result.RoleWebsite, "cdn", "a", "b"),
		mailRec("own.test", true, acc, rej),
	}
	want := EdgeStats{Total: 3, PQUnknownWho: 1, PQPlatform: 1, PQViaCDN: 1}
	if got := Summarise(nil, result.Run{}, records).Edge; got != want {
		t.Fatalf("edge = %+v, want %+v", got, want)
	}
}

func TestEdgeDocumentedControlAcrossResults(t *testing.T) {
	list := []orgs.Organisation{{ID: "a", Endpoints: []orgs.Endpoint{
		{Host: "site.test", Role: result.RoleWebsite, OwnOperatorSource: ownSource},
		{Host: "login.test", Role: result.RoleLogin, OwnOperatorSource: ownSource},
		{Host: "api.test", Role: result.RoleAPI, OwnOperatorSource: ownSource},
		{Host: "cdn.test", Role: result.RoleAPI, OwnOperatorSource: ownSource},
		{Host: "missing.test", Role: result.RoleAPI, OwnOperatorSource: ownSource},
	}}}
	records := []result.Record{
		pqRec("site.test", result.RoleWebsite, "own", "a"),
		pqRec("site.test", result.RoleLogin, "own", "a"),
		classicRec("login.test", result.RoleLogin, "own", "a"),
		{Host: "api.test", Role: result.RoleAPI, OrgIDs: []string{"a"}},
		pqRec("cdn.test", result.RoleAPI, "cdn", "a"),
		mailRec("mx.test", true, acc, acc),
	}
	want := EdgeStats{Total: 4, DocumentedControl: 3, PQOwn: 1, NotPQ: 1, Unknown: 1, PQViaCDN: 1}
	if got := Summarise(list, result.Run{}, records).Edge; got != want {
		t.Fatalf("edge = %+v, want %+v", got, want)
	}
}

func TestEdgeConflictsStayUnknown(t *testing.T) {
	site := pqRec("host.test", result.RoleWebsite, "own", "a")
	list := []orgs.Organisation{{ID: "a", Endpoints: []orgs.Endpoint{
		{Host: site.Host, Role: site.Role, OwnOperatorSource: ownSource},
	}}}
	for _, tc := range []struct {
		other      result.Record
		documented int
	}{
		{classicRec("host.test", result.RoleLogin, "own", "a"), 1},
		{pqRec("host.test", result.RoleLogin, "cdn", "a"), 0},
	} {
		for _, records := range [][]result.Record{{site, tc.other, site}, {tc.other, site, site}} {
			want := EdgeStats{Total: 1, Unknown: 1, DocumentedControl: tc.documented}
			if got := Summarise(list, result.Run{}, records).Edge; got != want {
				t.Errorf("edge = %+v, want %+v", got, want)
			}
		}
	}
}

// A department whose website is www.gov.uk: level 2 describes GOV.UK, and
// the reason says so. With nothing of its own listed, level 3 can't be
// checked, which is a gap in the list, not "not ready".
func TestGovUKWebsiteReasonNamesSharedPlatform(t *testing.T) {
	dwp := dept("dwp", "Department for Work and Pensions")
	hmrc := dept("hmrc", "HM Revenue & Customs",
		orgs.Endpoint{Host: "www.tax.service.gov.uk", Role: result.RoleLogin, OwnOperatorSource: ownSource})

	for _, term := range []string{"cdn", "own"} {
		t.Run("www.gov.uk handled by "+term, func(t *testing.T) {
			site := pqRec("www.gov.uk", result.RoleWebsite, term, "dwp", "hmrc")
			if term == "cdn" {
				site.Network = &result.Network{ASN: 54113, Name: "FASTLY"}
			}
			recs := []result.Record{site, classicRec("www.tax.service.gov.uk", result.RoleLogin, "own", "hmrc")}
			s := Summarise([]orgs.Organisation{dwp, hmrc}, result.Run{RunID: "x"}, recs)

			d := find(t, s, "dwp")
			wantLevel(t, d, 2, true)
			if !d.Coverage.WebsiteRunByOthers || d.Coverage.HasOwnWeb || d.Coverage.OwnServerPQ != tri.Unknown {
				t.Fatalf("coverage = %+v", d.Coverage)
			}
			wantReason(t, d, 1, "www.gov.uk", "shared platform run by Government Digital Service",
				"describes that platform, not Department for Work and Pensions itself")
			if term == "cdn" {
				wantReason(t, d, 1, "provided by its CDN (Fastly)")
			}
			wantReason(t, d, 2, "Every web host we list for Department for Work and Pensions is shared or run by someone else",
				"www.gov.uk, a shared platform run by Government Digital Service", "gap in our list")

			// HMRC's own login is classical, so HMRC stops at 2 for certain,
			// even when GOV.UK itself runs post-quantum on non-CDN servers.
			h := find(t, s, "hmrc")
			wantLevel(t, h, 2, false)
			wantReason(t, h, 2, "None of the web results qualifies")
		})
	}

	t.Run("HMRC's own login is post-quantum", func(t *testing.T) {
		recs := []result.Record{
			pqRec("www.gov.uk", result.RoleWebsite, "cdn", "dwp", "hmrc"),
			pqRec("www.tax.service.gov.uk", result.RoleLogin, "own", "hmrc"),
		}
		h := ForOrg(hmrc, recs)
		wantLevel(t, h, 3, true)
		wantReason(t, h, 2, "www.tax.service.gov.uk (login)", "public source documenting control by HM Revenue & Customs")
	})

	t.Run("shared website without a named operator", func(t *testing.T) {
		o := dept("dwp", "Department for Work and Pensions")
		o.Endpoints[0].Operator, o.Endpoints[0].OperatorSource = "", ""
		d := ForOrg(o, []result.Record{pqRec("www.gov.uk", result.RoleWebsite, "cdn", "dwp", "hmrc")})
		wantLevel(t, d, 2, true)
		wantReason(t, d, 1, "a shared platform used by other organisations too")
	})

	t.Run("shared website without post-quantum names the platform", func(t *testing.T) {
		d := ForOrg(dwp, []result.Record{classicRec("www.gov.uk", result.RoleWebsite, "cdn", "dwp", "hmrc")})
		wantLevel(t, d, 1, false)
		wantReason(t, d, 1, "The main website, www.gov.uk (a shared platform run by Government Digital Service), does not accept")
	})
}

// A login host on a known hosted sign-in platform is treated like a CDN:
// the platform switched post-quantum on, not the organisation.
func TestHostedPlatformLoginIsNotOwnServer(t *testing.T) {
	bank := orgs.Organisation{ID: "bank", Name: "Small Bank", Sector: orgs.SectorBanks,
		Endpoints: []orgs.Endpoint{{Host: "www.bank.test", Role: result.RoleWebsite}, {Host: "login.bank.test", Role: result.RoleLogin, OwnOperatorSource: ownSource}}}
	login := pqRec("login.bank.test", result.RoleLogin, "own", "bank")
	login.DNS.CNAME = "smallbank.customdomains.okta.com"
	recs := []result.Record{pqRec("www.bank.test", result.RoleWebsite, "cdn", "bank"), login}

	s := Summarise([]orgs.Organisation{bank}, result.Run{RunID: "x"}, recs)
	o := find(t, s, "bank")
	wantLevel(t, o, 2, false)
	var got Terminator
	for _, e := range o.Endpoints {
		if e.Host == "login.bank.test" {
			got = e.Terminator
		}
	}
	if got.Kind != KindHostedPlatform || got.Provider != "Okta" || got.Evidence != "DNS alias smallbank.customdomains.okta.com" {
		t.Fatalf("terminator = %+v", got)
	}
	if s.Edge.PQPlatform != 1 || s.Edge.PQOwn != 0 || s.Edge.DocumentedControl != 0 {
		t.Fatalf("edge = %+v", s.Edge)
	}

	// Without provider evidence, the public source establishes who controls the endpoint.
	login.DNS.CNAME = ""
	wantLevel(t, ForOrg(bank, []result.Record{recs[0], login}), 3, true)
}

// The list can name who runs a host (for example a hosted banking platform
// that many small banks use) when DNS gives no clue. That host then never
// counts as the organisation's own server.
func TestListedOperatorIsNotOwnServer(t *testing.T) {
	bank := orgs.Organisation{ID: "bank", Name: "Small Bank", Sector: orgs.SectorBanks,
		Endpoints: []orgs.Endpoint{
			{Host: "www.bank.test", Role: result.RoleWebsite},
			{Host: "banking.bank.test", Role: result.RoleLogin, Operator: "Hosted Banking Ltd", OperatorSource: "https://platform.test/clients"},
		}}
	recs := []result.Record{
		pqRec("www.bank.test", result.RoleWebsite, "cdn", "bank"),
		pqRec("banking.bank.test", result.RoleLogin, "own", "bank"),
	}
	s := Summarise([]orgs.Organisation{bank}, result.Run{RunID: "x"}, recs)
	o := find(t, s, "bank")
	wantLevel(t, o, 2, false)
	if o.Endpoints[1].Operator != "Hosted Banking Ltd" || o.Endpoints[1].OperatorSource != "https://platform.test/clients" {
		t.Fatalf("operator not carried to the endpoint: %+v", o.Endpoints[1])
	}
	if s.Edge.PQPlatform != 1 || s.Edge.PQOwn != 0 || s.Edge.DocumentedControl != 0 {
		t.Fatalf("edge = %+v", s.Edge)
	}

	// A website run by an operator is described as that operator's.
	bank.Endpoints[0].Operator, bank.Endpoints[0].OperatorSource = "Site Host Ltd", "https://sitehost.test/clients"
	o = ForOrg(bank, []result.Record{pqRec("www.bank.test", result.RoleWebsite, "own", "bank"), recs[1]})
	wantLevel(t, o, 2, true)
	wantReason(t, o, 1, "The main website, www.bank.test, is run by Site Host Ltd, so this step describes that platform, not Small Bank itself")
}

// Shared and platform hosts still count for the basics (level 1) and for
// coverage (level 4), because visitors really use them.
func TestSharedHostsCountForBasicsAndCoverage(t *testing.T) {
	hmrc := dept("hmrc", "HM Revenue & Customs", orgs.Endpoint{Host: "www.tax.service.gov.uk", Role: result.RoleLogin, OwnOperatorSource: ownSource})
	hmrc.MailDomains = []orgs.Domain{{Domain: "org.test"}}
	mx := mailRec("mx1.org.test", true, acc, acc)
	mx.OrgIDs = []string{"hmrc"}

	all := []result.Record{
		pqRec("www.gov.uk", result.RoleWebsite, "cdn", "dwp", "hmrc"),
		pqRec("www.tax.service.gov.uk", result.RoleLogin, "own", "hmrc"),
		mx,
	}
	wantLevel(t, ForOrg(hmrc, all), 4, false)

	old := web("www.gov.uk", result.RoleWebsite, acc, acc, acc, acc, rej, "cdn")
	old.OrgIDs = []string{"dwp", "hmrc"}
	h := ForOrg(hmrc, []result.Record{old, all[1], mx})
	wantLevel(t, h, 0, false)
	wantReason(t, h, 0, "www.gov.uk (a shared platform run by Government Digital Service) still accepts TLS 1.0 or 1.1")

	// A shared sign-in platform without post-quantum blocks level 4 for a
	// department whose own API does have it, and the reason names it.
	hmrc.Endpoints = append(hmrc.Endpoints,
		orgs.Endpoint{Host: "signin.gov.test", Role: result.RoleLogin, Shared: true},
		orgs.Endpoint{Host: "api.hmrc.test", Role: result.RoleAPI})
	h = ForOrg(hmrc, []result.Record{
		all[0], all[1],
		classicRec("signin.gov.test", result.RoleLogin, "own", "dwp", "hmrc"),
		pqRec("api.hmrc.test", result.RoleAPI, "own", "hmrc"),
		mx,
	})
	wantLevel(t, h, 3, false)
	wantReason(t, h, 3, "signin.gov.test (login, a shared platform used by other organisations too) does not accept")
}

func TestClassifyHostedPlatforms(t *testing.T) {
	cases := []struct {
		host, cname string
		kind        TerminatorKind
		prov        string
	}{
		{"login.microsoftonline.com", "", KindHostedPlatform, "Microsoft Entra ID"},
		{"otherlogin.microsoftonline.com", "", KindUnknown, "EXAMPLE"},
		{"login.bank.test", "tenant.login.microsoftonline.com", KindUnknown, "EXAMPLE"},
		{"contoso.b2clogin.com", "", KindHostedPlatform, "Azure AD B2C"},
		{"bank.okta.com", "", KindHostedPlatform, "Okta"},
		{"id.bank.test", "bank-cd-abc123.edge.tenants.eu.auth0.com", KindHostedPlatform, "Auth0"},
		{"help.bank.test", "help.bank.test.00d000000000000.live.siteforce.com", KindHostedPlatform, "Salesforce"},
		{"bank.my.site.com", "", KindHostedPlatform, "Salesforce"},
		// Look-alikes must not match: the suffix rule needs a dot boundary.
		{"www.airforce.com", "", KindUnknown, "EXAMPLE"},
		{"www.notokta.com", "", KindUnknown, "EXAMPLE"},
		// A hosted platform's alias wins over the network owner.
		{"login.bank.test", "x.okta-emea.com", KindHostedPlatform, "Okta"},
	}
	for _, c := range cases {
		r := result.Record{Host: c.host, DNS: result.DNS{CNAME: c.cname}, Network: &result.Network{ASN: 64500, Name: "EXAMPLE"}}
		got := ClassifyWeb(r)
		if got.Kind != c.kind || got.Provider != c.prov {
			t.Errorf("%s (%s): got %+v", c.host, c.cname, got)
		}
	}
}

func TestNetworkObservationsCannotEstablishOrganisationalControl(t *testing.T) {
	const host = "login.bank.test"
	bank := orgs.Organisation{ID: "bank", Name: "Bank", Endpoints: []orgs.Endpoint{
		{Host: "www.bank.test", Role: result.RoleWebsite},
		{Host: host, Role: result.RoleLogin, Source: "https://bank.test/login"},
	}}
	site := pqRec("www.bank.test", result.RoleWebsite, "cdn", bank.ID)
	login := pqRec(host, result.RoleLogin, "own", bank.ID)
	login.DNS.CNAME = "tenant.supplier.test"
	login.Network = &result.Network{ASN: 16509, Name: "AMAZON"}
	login.HTTP.Headers["server"] = "nginx"
	records := []result.Record{site, login}

	s := Summarise([]orgs.Organisation{bank}, result.Run{}, records)
	got := find(t, s, bank.ID)
	wantLevel(t, got, 2, true)
	wantReason(t, got, 2, host, "unverified")
	e := got.Endpoints[1]
	if e.PQ != tri.Yes || e.Terminator.Kind != KindUnknown || e.Terminator.Source != "" ||
		s.Edge != (EdgeStats{Total: 2, PQViaCDN: 1, PQUnknownWho: 1}) {
		t.Fatalf("supplier-hosted result = %+v, headline = %+v", e, s.Edge)
	}
	for _, part := range []string{"tenant.supplier.test", "AS16509", "no recognised CDN response headers"} {
		if !strings.Contains(e.Terminator.Evidence, part) {
			t.Errorf("evidence %q is missing %q", e.Terminator.Evidence, part)
		}
	}

	bank.Endpoints[1].OwnOperatorSource = ownSource
	s = Summarise([]orgs.Organisation{bank}, result.Run{}, records)
	got = find(t, s, bank.ID)
	wantLevel(t, got, 3, true)
	if term := got.Endpoints[1].Terminator; term.Kind != KindOwn || term.Source != ownSource ||
		s.Edge != (EdgeStats{Total: 2, DocumentedControl: 1, PQViaCDN: 1, PQOwn: 1}) {
		t.Fatalf("sourced classification = %+v, headline = %+v", term, s.Edge)
	}

	// A historical second user makes the host shared even in another role.
	alsoUsed := login
	alsoUsed.Role, alsoUsed.OrgIDs = result.RoleAPI, []string{"other"}
	s = Summarise([]orgs.Organisation{bank}, result.Run{}, append(records, alsoUsed))
	got = find(t, s, bank.ID)
	wantLevel(t, got, 2, false)
	if e := got.Endpoints[1]; !e.Shared || e.Terminator.Source != "" ||
		s.Edge != (EdgeStats{Total: 2, PQViaCDN: 1, PQPlatform: 1}) {
		t.Fatalf("shared classification = %+v, headline = %+v", e, s.Edge)
	}
}
