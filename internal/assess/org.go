package assess

import (
	"fmt"
	"sort"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

// LevelNames are the readiness levels 0-4 in plain English.
var LevelNames = []string{
	"Outdated encryption",
	"Modern, not quantum-safe",
	"Quantum-safe only via a CDN",
	"Quantum-safe on its own servers",
	"Quantum-safe everywhere we check",
}

// Org is the derived view of one organisation in one run.
type Org struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Sector string `json:"sector"`

	// Level is nil when we cannot tell even whether level 0 applies.
	Level *int `json:"level"`
	// AtLeast is true when a higher level might apply but some
	// measurements needed to check it were unknown.
	AtLeast bool     `json:"at_least"`
	Reasons []string `json:"reasons"`

	// Separate fields, so the level never hides the detail.
	Coverage  Coverage   `json:"coverage"`
	Endpoints []Endpoint `json:"endpoints"`
}

// Coverage summarises each part of the organisation separately.
type Coverage struct {
	WebsitePQ     tri.State `json:"website_pq"`
	WebsiteViaCDN tri.State `json:"website_via_cdn"`
	LoginPQ       tri.State `json:"login_pq"` // all listed login hosts
	APIPQ         tri.State `json:"api_pq"`   // all listed API hosts
	MailPQ        tri.State `json:"mail_pq"`  // all MX hosts of all mail domains
	MailEncrypted tri.State `json:"mail_encrypted"`
	OwnServerPQ   tri.State `json:"own_server_pq"` // any non-CDN web host with PQ
	AllWebTLS13   tri.State `json:"all_web_tls13"`
	AnyLegacyTLS  tri.State `json:"any_legacy_tls"`
	AnyNoFS       tri.State `json:"any_accepts_no_forward_secrecy"`
	AnyPQCert     tri.State `json:"any_pq_certificate"`
	CertKeys      []string  `json:"cert_keys"`
	HasLogin      bool      `json:"has_login_listed"`
	HasAPI        bool      `json:"has_api_listed"`
	HasMail       bool      `json:"has_mail_listed"`
}

// ForOrg derives an organisation's result from the records that mention it.
func ForOrg(o orgs.Organisation, records []result.Record) Org {
	out := Org{ID: o.ID, Name: o.Name, Sector: o.Sector}
	shared := map[string]bool{}
	for _, e := range o.Endpoints {
		shared[e.Host] = e.Shared
	}
	var web, mail []Endpoint
	var website *Endpoint
	for _, r := range records {
		if !contains(r.OrgIDs, o.ID) {
			continue
		}
		e := ForEndpoint(r)
		e.Shared = shared[r.Host]
		if r.Role == result.RoleMail {
			mail = append(mail, e)
		} else {
			web = append(web, e)
		}
	}
	sort.SliceStable(web, func(i, j int) bool { return roleOrder(web[i].Role) < roleOrder(web[j].Role) })
	for i := range web {
		if web[i].Role == result.RoleWebsite {
			website = &web[i]
		}
	}
	out.Endpoints = append(append([]Endpoint{}, web...), mail...)
	out.Coverage = coverage(o, website, web, mail)
	out.Level, out.AtLeast, out.Reasons = ladder(website, web, mail, out.Coverage)
	return out
}

func roleOrder(r result.Role) int {
	switch r {
	case result.RoleWebsite:
		return 0
	case result.RoleLogin:
		return 1
	case result.RoleAPI:
		return 2
	case result.RoleMail:
		return 3
	default:
		return 4
	}
}

func coverage(o orgs.Organisation, website *Endpoint, web, mail []Endpoint) Coverage {
	c := Coverage{
		WebsitePQ: tri.Unknown, WebsiteViaCDN: tri.Unknown,
		LoginPQ: tri.Unknown, APIPQ: tri.Unknown, MailPQ: tri.Unknown, MailEncrypted: tri.Unknown,
	}
	if website != nil {
		c.WebsitePQ = website.PQ
		switch website.Terminator.Kind {
		case KindCDN:
			c.WebsiteViaCDN = tri.Yes
		case KindOwn:
			c.WebsiteViaCDN = tri.No
		case KindMailProvider, KindUnknown:
		}
	}
	var login, api, tls13, legacy, nofs, certpq, own []tri.State
	keys := map[string]bool{}
	for _, e := range web {
		switch e.Role {
		case result.RoleLogin:
			login = append(login, e.PQ)
		case result.RoleAPI:
			api = append(api, e.PQ)
		case result.RoleWebsite, result.RoleMail:
		}
		tls13 = append(tls13, e.TLS13)
		legacy = append(legacy, e.Legacy)
		nofs = append(nofs, e.NoFS)
		certpq = append(certpq, e.CertPQ)
		own = append(own, tri.And(e.PQ, isOwn(e)))
		if e.CertKey != "" {
			keys[e.CertKey] = true
		}
	}
	var mpq, menc []tri.State
	for _, e := range mail {
		mpq = append(mpq, e.PQ)
		menc = append(menc, e.Encrypted)
		certpq = append(certpq, e.CertPQ)
	}
	for _, e := range o.Endpoints {
		c.HasLogin = c.HasLogin || e.Role == result.RoleLogin
		c.HasAPI = c.HasAPI || e.Role == result.RoleAPI
	}
	c.HasMail = len(o.MailDomains) > 0
	if len(login) > 0 {
		c.LoginPQ = tri.And(login...)
	}
	if len(api) > 0 {
		c.APIPQ = tri.And(api...)
	}
	if len(mail) > 0 {
		c.MailPQ = tri.And(mpq...)
		c.MailEncrypted = tri.And(menc...)
	}
	c.OwnServerPQ = tri.Or(own...)
	c.AllWebTLS13 = andOrUnknown(tls13)
	c.AnyLegacyTLS = tri.Or(legacy...)
	c.AnyNoFS = tri.Or(nofs...)
	c.AnyPQCert = tri.Or(certpq...)
	for k := range keys {
		c.CertKeys = append(c.CertKeys, k)
	}
	sort.Strings(c.CertKeys)
	return c
}

func andOrUnknown(s []tri.State) tri.State {
	if len(s) == 0 {
		return tri.Unknown
	}
	return tri.And(s...)
}

// isOwn: Yes if the endpoint is terminated somewhere other than a CDN.
func isOwn(e Endpoint) tri.State {
	switch e.Terminator.Kind {
	case KindCDN:
		return tri.No
	case KindOwn:
		return tri.Yes
	case KindMailProvider, KindUnknown:
		return tri.Unknown
	default:
		return tri.Unknown
	}
}

// ladder applies the readiness levels. Each level requires every level
// below it. We climb while each test is a definite yes; a definite no stops
// the climb; an unknown stops it and marks the result "at least".
//
//	Level 1 needs: every web host supports TLS 1.3, and none accepts TLS 1.0/1.1.
//	Level 2 needs: the main website accepts post-quantum key exchange.
//	Level 3 needs: at least one web host that is NOT behind a CDN accepts it.
//	Level 4 needs: every listed web host and every mail server accepts it.
func ladder(website *Endpoint, web, mail []Endpoint, c Coverage) (*int, bool, []string) {
	var reasons []string
	if website == nil {
		return nil, false, []string{"No website result for this run."}
	}
	if website.Reachable == tri.Unknown {
		return nil, false, []string{"Could not connect to the website in this run, so no level is given (this is not the same as 'not ready')."}
	}

	type step struct {
		pass  tri.State
		yes   string
		no    string
		unkwn string
	}
	allWebPQ := tri.Unknown
	if len(web) > 0 {
		var s []tri.State
		for _, e := range web {
			s = append(s, e.PQ)
		}
		allWebPQ = tri.And(s...)
	}
	mailPQ := tri.Unknown
	if len(mail) > 0 {
		mailPQ = c.MailPQ
	}
	steps := []step{
		{
			pass:  tri.And(c.AllWebTLS13, tri.Not(c.AnyLegacyTLS)),
			yes:   "Every web host we check supports TLS 1.3 and refuses TLS 1.0/1.1.",
			no:    foundationsProblem(web),
			unkwn: "Could not confirm the basics (TLS 1.3 support, no TLS 1.0/1.1) on every web host.",
		},
		{
			pass:  website.PQ,
			yes:   "The main website accepts post-quantum key exchange" + viaWhom(website) + ".",
			no:    "The main website does not accept post-quantum key exchange.",
			unkwn: "Could not tell whether the main website accepts post-quantum key exchange.",
		},
		{
			pass:  c.OwnServerPQ,
			yes:   "At least one web host that is not behind a CDN accepts post-quantum key exchange.",
			no:    "No web host outside a CDN accepts post-quantum key exchange, so the protection we see comes from the CDN.",
			unkwn: "Could not tell whether any web host outside a CDN accepts post-quantum key exchange.",
		},
		{
			pass:  tri.And(allWebPQ, mailPQ),
			yes:   "Every web host and mail server we check accepts post-quantum key exchange.",
			no:    coverageGap(web, mail),
			unkwn: "Could not check every web host and mail server (some results unknown, or no mail domain listed).",
		},
	}
	level := 0
	for i, s := range steps {
		switch s.pass {
		case tri.Yes:
			level = i + 1
			reasons = append(reasons, s.yes)
		case tri.No:
			reasons = append(reasons, s.no)
			return &level, false, reasons
		case tri.Unknown:
			reasons = append(reasons, s.unkwn)
			if i == 0 {
				return nil, false, reasons
			}
			return &level, true, reasons
		}
	}
	return &level, false, reasons
}

func viaWhom(e *Endpoint) string {
	if e.Terminator.Kind == KindCDN && e.Terminator.Provider != "" {
		return ", provided by its CDN (" + e.Terminator.Provider + ")"
	}
	return ""
}

func foundationsProblem(web []Endpoint) string {
	for _, e := range web {
		if e.Legacy == tri.Yes {
			return fmt.Sprintf("%s still accepts TLS 1.0 or 1.1, which are retired.", e.Host)
		}
	}
	for _, e := range web {
		if e.TLS13 == tri.No {
			return fmt.Sprintf("%s does not support TLS 1.3, which post-quantum key exchange needs.", e.Host)
		}
	}
	return "The basics (TLS 1.3, no TLS 1.0/1.1) are not in place."
}

func coverageGap(web, mail []Endpoint) string {
	for _, e := range web {
		if e.PQ == tri.No {
			return fmt.Sprintf("%s (%s) does not accept post-quantum key exchange.", e.Host, e.Role)
		}
	}
	for _, e := range mail {
		if e.Encrypted == tri.No {
			return fmt.Sprintf("Mail server %s does not offer encryption at all.", e.Host)
		}
		if e.PQ == tri.No {
			return fmt.Sprintf("Mail server %s does not accept post-quantum key exchange.", e.Host)
		}
	}
	return "Not every web host and mail server accepts post-quantum key exchange."
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
