package assess

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

// LevelNames are the readiness levels 0-4 in plain English.
var LevelNames = []string{
	"Outdated encryption",
	"Modern, not quantum-safe",
	"Quantum-safe main website",
	"Quantum-safe under documented organisational control",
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
	Coverage         Coverage         `json:"coverage"`
	Endpoints        []Endpoint       `json:"endpoints"`
	ReferenceOnly    []orgs.Reference `json:"reference_only,omitempty"`
	NoAddressRecords bool             `json:"no_address_records,omitempty"` // no raw record carried this organisation ID
}

// HasReference reports whether this role has any reference-only entries.
func (o Org) HasReference(role result.Role) bool {
	return slices.ContainsFunc(o.ReferenceOnly, func(r orgs.Reference) bool { return r.Role == role })
}

// MainWebsite returns the assessed endpoint used for the website result.
func (o Org) MainWebsite() *Endpoint {
	for i, e := range slices.Backward(o.Endpoints) {
		if e.Role == result.RoleWebsite {
			return &o.Endpoints[i]
		}
	}
	return nil
}

// Coverage summarises each part of the organisation separately.
type Coverage struct {
	WebsitePQ      tri.State `json:"website_pq"`
	WebsiteViaCDN  tri.State `json:"website_via_cdn"`
	LoginPQ        tri.State `json:"login_pq"` // all listed login hosts
	APIPQ          tri.State `json:"api_pq"`   // all listed API hosts
	MailPQ         tri.State `json:"mail_pq"`  // all MX hosts of all mail domains
	MailEncrypted  tri.State `json:"mail_encrypted"`
	OwnServerPQ    tri.State `json:"own_server_pq"` // any web host the organisation runs itself with PQ; see below
	AllWebTLS13    tri.State `json:"all_web_tls13"`
	AnyLegacyTLS   tri.State `json:"any_legacy_tls"`
	AnyNoFS        tri.State `json:"any_accepts_no_forward_secrecy"`
	AnyPQCert      tri.State `json:"any_pq_certificate"`
	CertKeys       []string  `json:"cert_keys"`
	HasWebsite     bool      `json:"has_website_listed"`
	HasLogin       bool      `json:"has_login_listed"`
	ListedLogins   int       `json:"listed_logins"`
	MeasuredLogins int       `json:"measured_logins"`
	HasAPI         bool      `json:"has_api_listed"`
	HasMail        bool      `json:"has_mail_listed"`

	// Conclusive means at least one currently listed endpoint had a definite
	// PQ result, independently of the all-endpoints results above.
	WebsiteConclusive bool `json:"website_conclusive"`
	LoginConclusive   bool `json:"login_conclusive"`
	APIConclusive     bool `json:"api_conclusive"`
	MailConclusive    bool `json:"mail_conclusive"`

	// OwnServerPQ above: hosts behind a CDN or a hosted platform count as
	// "no"; shared hosts and hosts with a named third-party operator are
	// left out. A positive result requires documented organisational control.

	// WebsiteRunByOthers: the main website is shared with other listed
	// organisations or has a named operator, so its result describes that
	// platform rather than the organisation.
	WebsiteRunByOthers bool `json:"website_run_by_others"`
	// HasOwnWeb: at least one assessed web host is neither marked shared nor
	// assigned a third-party operator. It can still have unknown attribution.
	HasOwnWeb bool `json:"has_own_web_listed"`
}

// ForOrg derives an organisation's result from the records that mention it.
func ForOrg(o orgs.Organisation, records []result.Record) Org {
	return forOrg(o, records, sharedWebHosts([]orgs.Organisation{o}, records))
}

func forOrg(o orgs.Organisation, records []result.Record, shared map[string]bool) Org {
	inventory, refs := o.Inventory()
	out := Org{ID: o.ID, Name: o.Name, Sector: o.Sector, ReferenceOnly: refs}
	web, mail, noRecords := listedResults(inventory, records, shared)
	out.NoAddressRecords = noRecords
	sort.SliceStable(web, func(i, j int) bool { return roleOrder(web[i].Role) < roleOrder(web[j].Role) })
	out.Endpoints = append(append([]Endpoint{}, web...), mail...)
	website := out.MainWebsite()
	out.Coverage = coverage(website, web, mail)
	out.Level, out.AtLeast, out.Reasons = ladder(o.Name, website, web, mail, out.Coverage)
	return out
}

// listedResults matches a run to the current inventory. A missing web address
// or mail domain contributes one unknown. A mail domain can have several MX
// records, all of which contribute to its coverage.
func listedResults(o orgs.Organisation, records []result.Record, shared map[string]bool) (web, mail []Endpoint, noRecords bool) {
	type webKey struct {
		host string
		role result.Role
	}
	byWeb := make(map[webKey][]Endpoint)
	byDomain := make(map[string][]Endpoint)
	for _, r := range records {
		if !contains(r.OrgIDs, o.ID) {
			continue
		}
		e := ForEndpoint(r)
		if r.Role == result.RoleMail {
			e.Shared = len(r.OrgIDs) > 1
			byDomain[r.MailFor] = append(byDomain[r.MailFor], e)
		} else {
			key := webKey{r.Host, r.Role}
			byWeb[key] = append(byWeb[key], e)
		}
	}
	for _, listed := range o.Endpoints {
		matches := byWeb[webKey{listed.Host, listed.Role}]
		if len(matches) == 0 {
			matches = []Endpoint{{Host: listed.Host, Role: listed.Role, Missing: true, Terminator: Terminator{Kind: KindUnknown},
				Unknowns: []string{"No observation for this listed address and role in this run."}}}
		}
		for _, e := range matches {
			applyWebAttribution(&e, listed, shared[listed.Host])
			web = append(web, e)
		}
	}
	for _, d := range o.MailDomains {
		matches := byDomain[d.Domain]
		if len(matches) == 0 {
			matches = []Endpoint{{Role: result.RoleMail, MailFor: d.Domain, Missing: true, Terminator: Terminator{Kind: KindUnknown},
				Unknowns: []string{"No observation for this listed mail domain in this run."}}}
		}
		mail = append(mail, matches...)
	}
	return web, mail, len(byWeb) == 0 && len(byDomain) == 0
}

// applyWebAttribution combines network inference with curated operator evidence.
// A recognised provider, sharing or a named third party takes precedence.
func applyWebAttribution(e *Endpoint, listed orgs.Endpoint, shared bool) {
	e.Shared = shared
	e.Operator, e.OperatorSource = listed.Operator, listed.OperatorSource
	if e.Terminator.Kind == KindUnknown && !runByOthers(*e) && listed.OwnOperatorSource != "" {
		e.Terminator.Kind = KindOwn
		e.Terminator.Source = listed.OwnOperatorSource
		evidence := "Public source documents control of this endpoint’s TLS settings."
		if e.Terminator.Evidence != "" {
			evidence += " Network observations include " + e.Terminator.Evidence
		}
		e.Terminator.Evidence = evidence
	}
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

func coverage(website *Endpoint, web, mail []Endpoint) Coverage {
	c := Coverage{
		WebsitePQ: tri.Unknown, WebsiteViaCDN: tri.Unknown,
	}
	if website != nil {
		c.HasWebsite = true
		c.WebsitePQ = website.PQ
		c.WebsiteRunByOthers = runByOthers(*website)
		switch website.Terminator.Kind {
		case KindCDN:
			c.WebsiteViaCDN = tri.Yes
		case KindOwn:
			c.WebsiteViaCDN = tri.No
		case KindHostedPlatform, KindMailProvider, KindUnknown:
		}
	}
	var login, api, tls13, legacy, nofs, certpq, own []tri.State
	keys := map[string]bool{}
	loginHosts := map[string]bool{}
	for _, e := range web {
		conclusive := e.PQ != tri.Unknown
		switch e.Role {
		case result.RoleLogin:
			login = append(login, e.PQ)
			loginHosts[e.Host] = !e.Missing
			c.LoginConclusive = c.LoginConclusive || conclusive
		case result.RoleAPI:
			api = append(api, e.PQ)
			c.APIConclusive = c.APIConclusive || conclusive
		case result.RoleWebsite:
			c.WebsiteConclusive = c.WebsiteConclusive || conclusive
		case result.RoleMail:
		}
		tls13 = append(tls13, e.TLS13)
		legacy = append(legacy, e.Legacy)
		nofs = append(nofs, e.NoFS)
		certpq = append(certpq, e.CertPQ)
		if !runByOthers(e) {
			own = append(own, tri.And(e.PQ, isOwn(e)))
		}
		if e.CertKey != "" {
			keys[e.CertKey] = true
		}
	}
	var mpq, menc []tri.State
	for _, e := range mail {
		mpq = append(mpq, e.PQ)
		menc = append(menc, e.Encrypted)
		certpq = append(certpq, e.CertPQ)
		c.MailConclusive = c.MailConclusive || e.PQ != tri.Unknown
	}
	c.HasLogin, c.HasAPI, c.HasMail = len(login) > 0, len(api) > 0, len(mail) > 0
	c.ListedLogins = len(loginHosts)
	for _, measured := range loginHosts {
		if measured {
			c.MeasuredLogins++
		}
	}
	c.LoginPQ = andOrUnknown(login)
	c.APIPQ = andOrUnknown(api)
	c.MailPQ = andOrUnknown(mpq)
	c.MailEncrypted = andOrUnknown(menc)
	c.HasOwnWeb = len(own) > 0
	c.OwnServerPQ = tri.Unknown
	if c.HasOwnWeb {
		c.OwnServerPQ = tri.Or(own...)
	}
	c.AllWebTLS13 = andOrUnknown(tls13)
	c.AnyLegacyTLS = tri.Unknown
	if len(legacy) > 0 {
		c.AnyLegacyTLS = tri.Or(legacy...)
	}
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

// runByOthers: the list marks the host as shared between organisations, or
// names someone else as its operator. Such a host never counts as the
// organisation's own server, whatever the network evidence says.
func runByOthers(e Endpoint) bool {
	return e.Shared || e.Operator != ""
}

// platformPhrase describes, for reason text, who runs a host that is not the organisation's own.
func platformPhrase(e Endpoint) string {
	switch {
	case e.Shared && e.Operator != "":
		return "a shared platform run by " + e.Operator
	case e.Shared:
		return "a shared platform used by other organisations too"
	default:
		return "run by " + e.Operator
	}
}

// label names a host in reason text, saying when it is a shared platform or
// run by someone else.
func label(e Endpoint) string {
	if runByOthers(e) {
		return e.Host + " (" + platformPhrase(e) + ")"
	}
	return e.Host
}

// isOwn is Yes only for documented organisational control. Shared hosts
// and hosts with named third-party operators are excluded before this check.
func isOwn(e Endpoint) tri.State {
	switch e.Terminator.Kind {
	case KindCDN, KindHostedPlatform:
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
//	Level 2 needs: the main website accepts post-quantum key exchange. If the
//	  website is a shared platform or run by someone else, the reason says
//	  this step describes that platform, not the organisation.
//	Level 3 needs: documented organisational control of at least one web
//	  endpoint that accepts it.
//	Level 4 needs: every listed web host and every mail server accepts it.
//	  Shared and platform hosts count here: visitors really are protected.
func ladder(name string, website *Endpoint, web, mail []Endpoint, c Coverage) (*int, bool, []string) {
	var reasons []string
	if website == nil {
		return nil, false, []string{"No website result for this run."}
	}
	if website.Missing {
		return nil, false, []string{missingWebReason(*website)}
	}
	if website.Reachable == tri.Unknown {
		return nil, false, []string{"Could not confirm a connection to the listed website in this run, so no level is given."}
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
	steps := []step{
		{
			pass:  tri.And(c.AllWebTLS13, tri.Not(c.AnyLegacyTLS)),
			yes:   "Every web host we check supports TLS 1.3 and refuses TLS 1.0/1.1.",
			no:    foundationsProblem(web),
			unkwn: "Could not confirm the basics (TLS 1.3 support, no TLS 1.0/1.1) on every web host.",
		},
		{
			pass:  website.PQ,
			yes:   websiteYes(name, website),
			no:    "The main website" + aside(website) + " does not accept post-quantum key exchange.",
			unkwn: "Could not tell whether the main website" + aside(website) + " accepts post-quantum key exchange.",
		},
		{
			pass:  c.OwnServerPQ,
			yes:   ownYes(name, web),
			no:    "None of the web results qualifies as post-quantum under documented organisational control.",
			unkwn: ownUnknown(name, web, c),
		},
		{
			pass:  tri.And(allWebPQ, c.MailPQ),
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
			if i == 0 {
				for _, e := range web {
					if e.Missing {
						reasons = append(reasons, missingWebReason(e))
					}
				}
				return nil, false, append(reasons, s.unkwn)
			}
			return &level, true, append(reasons, s.unkwn)
		}
	}
	return &level, false, reasons
}

func missingWebReason(e Endpoint) string {
	return fmt.Sprintf("This run has no observation for the listed %s at %s.", e.Role, e.Host)
}

func viaWhom(e *Endpoint) string {
	if e.Terminator.Provider == "" {
		return ""
	}
	switch e.Terminator.Kind {
	case KindCDN:
		return ", provided by its CDN (" + e.Terminator.Provider + ")"
	case KindHostedPlatform:
		return ", provided by the hosted platform it runs on (" + e.Terminator.Provider + ")"
	case KindOwn, KindMailProvider, KindUnknown:
	}
	return ""
}

// aside adds ", host (shared platform ...)," after "the main website" when
// the website is not the organisation's own.
func aside(e *Endpoint) string {
	if runByOthers(*e) {
		return ", " + label(*e) + ","
	}
	return ""
}

func websiteYes(name string, w *Endpoint) string {
	if runByOthers(*w) {
		return fmt.Sprintf("The main website, %s, is %s, so this step describes that platform, not %s itself: it accepts post-quantum key exchange%s.",
			w.Host, platformPhrase(*w), name, viaWhom(w))
	}
	return "The main website accepts post-quantum key exchange" + viaWhom(w) + "."
}

func ownYes(name string, web []Endpoint) string {
	for _, e := range web {
		if !runByOthers(e) && tri.And(e.PQ, isOwn(e)) == tri.Yes {
			return fmt.Sprintf("%s (%s) accepts post-quantum key exchange and has a public source documenting control by %s or its corporate group.", e.Host, e.Role, name)
		}
	}
	return "At least one web host that " + name + " runs itself accepts post-quantum key exchange."
}

func roleAndPlatform(e Endpoint) string {
	if runByOthers(e) {
		return string(e.Role) + ", " + platformPhrase(e)
	}
	return string(e.Role)
}

func ownUnknown(name string, web []Endpoint, c Coverage) string {
	if c.HasOwnWeb {
		for _, e := range web {
			if !runByOthers(e) && e.PQ != tri.No && isOwn(e) == tri.Unknown {
				return "Level 3 needs documented control of a web endpoint with confirmed post-quantum support. Control of " + e.Host + " is unverified."
			}
		}
		return "Could not confirm post-quantum key exchange on a web endpoint under documented organisational control."
	}
	var others []string
	for _, e := range web {
		others = append(others, e.Host+", "+platformPhrase(e))
	}
	return fmt.Sprintf("Every web host we list for %s is shared or run by someone else (%s), so we can't check this level yet. That is a gap in our list, not a finding about %s.",
		name, strings.Join(others, "; "), name)
}

func foundationsProblem(web []Endpoint) string {
	for _, e := range web {
		if e.Legacy == tri.Yes {
			return fmt.Sprintf("%s still accepts TLS 1.0 or 1.1, which are retired.", label(e))
		}
	}
	for _, e := range web {
		if e.TLS13 == tri.No {
			return fmt.Sprintf("%s does not support TLS 1.3, which post-quantum key exchange needs.", label(e))
		}
	}
	return "The basics (TLS 1.3, no TLS 1.0/1.1) are not in place."
}

func coverageGap(web, mail []Endpoint) string {
	for _, e := range web {
		if e.PQ == tri.No {
			return fmt.Sprintf("%s (%s) does not accept post-quantum key exchange.", e.Host, roleAndPlatform(e))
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
