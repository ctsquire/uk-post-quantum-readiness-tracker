// Package assess derives conclusions from raw records. It never touches the
// network: give it the same raw data and the same rules and it always gives
// the same answer, so history can be recomputed whenever the rules change.
package assess

import (
	"strconv"
	"strings"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// TerminatorKind says who ends the encrypted connection we made.
type TerminatorKind string

// Terminator kinds.
const (
	// KindCDN: a content delivery network or similar shared edge service
	// (Cloudflare, Akamai, Fastly, CloudFront, Azure Front Door, Google's
	// front end, Imperva...). Post-quantum support here is usually switched on
	// by the provider for all customers, so it says little about the
	// organisation's own systems.
	KindCDN TerminatorKind = "cdn"
	// KindOwn: a web endpoint whose TLS configuration is under documented
	// organisational control.
	KindOwn TerminatorKind = "own"
	// KindHostedPlatform: a hosted service that many organisations use and
	// whose provider runs and configures the servers, such as a hosted
	// sign-in platform. As with a CDN, post-quantum support here is
	// switched on by the provider, so it does not count as the
	// organisation's own work. Recognised only from the short list in
	// hostedPlatformSuffixes; the organisation list can also name the
	// operator of a host directly (see orgs.Endpoint.Operator).
	KindHostedPlatform TerminatorKind = "hosted-platform"
	// KindMailProvider: a hosted email or email-security service
	// (Microsoft 365, Google Workspace, Mimecast, Proofpoint...).
	KindMailProvider TerminatorKind = "mail-provider"
	// KindUnknown: the evidence was missing or conflicting.
	KindUnknown TerminatorKind = "unknown"
)

// Terminator is the classification plus the evidence behind it.
type Terminator struct {
	Kind     TerminatorKind `json:"kind"`
	Provider string         `json:"provider,omitempty"`
	Evidence string         `json:"evidence"`
	Source   string         `json:"source,omitempty"`
}

// A leading dot matches a domain and its subdomains. Other entries match one hostname.
type suffixRule struct{ suffix, provider string }

// cdnCNAMESuffixes: a host whose DNS name points into one of these is served
// by that provider's edge.
var cdnCNAMESuffixes = []suffixRule{
	{".cdn.cloudflare.net", "Cloudflare"},
	{".akamaiedge.net", "Akamai"}, {".edgekey.net", "Akamai"}, {".edgesuite.net", "Akamai"},
	{".akamai.net", "Akamai"}, {".akamaized.net", "Akamai"}, {".akamaihd.net", "Akamai"},
	{".fastly.net", "Fastly"}, {".fastlylb.net", "Fastly"},
	{".cloudfront.net", "Amazon CloudFront"},
	{".azurefd.net", "Azure Front Door"}, {".azureedge.net", "Azure CDN"}, {".t-msedge.net", "Azure Front Door"},
	{".incapdns.net", "Imperva"}, {".impervadns.net", "Imperva"},
	{".edgecastcdn.net", "Edgio"},
	{".netlify.app", "Netlify"}, {".netlifyglobalcdn.com", "Netlify"},
	{".vercel-dns.com", "Vercel"},
	{".github.io", "GitHub Pages"},
	{".b-cdn.net", "Bunny CDN"},
	{".sucuri.net", "Sucuri"},
}

// hostedPlatformSuffixes: a host whose own name, or whose DNS alias, ends in
// one of these is served by that hosted platform. Kept short and limited to
// services whose own documentation tells customers to use these names:
//
//   - Microsoft Entra ID sign-in and Azure AD B2C tenants (<tenant>.b2clogin.com):
//     https://learn.microsoft.com/azure/active-directory-b2c/b2clogin
//   - Microsoft Entra External ID tenants (<tenant>.ciamlogin.com):
//     https://learn.microsoft.com/entra/external-id/customers/concept-custom-url-domain
//   - Okta (<org>.okta.com; custom domains point at <org>.customdomains.okta.com):
//     https://developer.okta.com/docs/guides/custom-url-domain/main/
//     and Okta's EMEA cells (<org>.okta-emea.com):
//     https://developer.okta.com/docs/concepts/okta-organizations/
//   - Auth0 (<tenant>.<region>.auth0.com; custom domains point at
//     ...edge.tenants.auth0.com):
//     https://auth0.com/docs/customize/custom-domains/auth0-managed-certificates
//   - Salesforce (my.salesforce.com, my.site.com and force.com sites; custom
//     domains point at ...live.siteforce.com):
//     https://help.salesforce.com/s/articleView?id=sf.domain_name_enhanced.htm
var hostedPlatformSuffixes = []suffixRule{
	{"login.microsoftonline.com", "Microsoft Entra ID"},
	{".b2clogin.com", "Azure AD B2C"}, {".ciamlogin.com", "Microsoft Entra External ID"},
	{".okta.com", "Okta"}, {".okta-emea.com", "Okta"},
	{".auth0.com", "Auth0"},
	{".my.salesforce.com", "Salesforce"}, {".my.site.com", "Salesforce"},
	{".force.com", "Salesforce"}, {".siteforce.com", "Salesforce"},
}

// cdnASNs: networks that only (or almost only) run shared edge services.
var cdnASNs = map[uint32]string{
	13335: "Cloudflare", 209242: "Cloudflare",
	20940: "Akamai", 16625: "Akamai", 16702: "Akamai", 21342: "Akamai", 32787: "Akamai (Prolexic)",
	54113: "Fastly",
	19551: "Imperva",
	15133: "Edgio",
	30148: "Sucuri",
}

// cloudASNs: large cloud providers that host both CDN-style edges and
// ordinary customer servers. These names describe network evidence only.
var cloudASNs = map[uint32]string{
	16509: "Amazon", 14618: "Amazon",
	8075:  "Microsoft",
	15169: "Google", 396982: "Google", 19527: "Google",
	31898: "Oracle",
	36351: "IBM Cloud",
}

// mailProviderSuffixes identify hosted mail and mail-security services by
// their MX host names.
var mailProviderSuffixes = []suffixRule{
	{".mail.protection.outlook.com", "Microsoft 365"},
	{".protection.outlook.com", "Microsoft 365"},
	{".aspmx.l.google.com", "Google Workspace"},
	{".googlemail.com", "Google Workspace"}, {"smtp.google.com", "Google Workspace"},
	{".mimecast.com", "Mimecast"}, {".mimecast.co.za", "Mimecast"},
	{".pphosted.com", "Proofpoint"}, {".ppe-hosted.com", "Proofpoint Essentials"},
	{".messagelabs.com", "Broadcom Email Security.cloud"},
	{".mailcontrol.com", "Forcepoint"},
	{".iphmx.com", "Cisco Secure Email"},
	{".barracudanetworks.com", "Barracuda"},
	{".trendmicro.eu", "Trend Micro"}, {".trendmicro.com", "Trend Micro"},
	{".sophos.com", "Sophos"},
	{".hornetsecurity.com", "Hornetsecurity"},
}

func matchSuffix(name string, rules []suffixRule) (string, bool) {
	name = strings.ToLower(strings.TrimSuffix(name, "."))
	for _, r := range rules {
		domain, includeSubdomains := strings.CutPrefix(r.suffix, ".")
		if name == domain || (includeSubdomains && strings.HasSuffix(name, r.suffix)) {
			return r.provider, true
		}
	}
	return "", false
}

// headerCDN identifies an edge service from response headers.
func headerCDN(h map[string]string) (string, string) {
	get := func(k string) string { return strings.ToLower(h[k]) }
	switch {
	case h["cf-ray"] != "":
		return "Cloudflare", "CF-Ray"
	case get("server") == "cloudflare":
		return "Cloudflare", "Server"
	case h["x-amz-cf-id"] != "":
		return "Amazon CloudFront", "X-Amz-Cf-Id"
	case strings.Contains(get("via"), "cloudfront"):
		return "Amazon CloudFront", "Via"
	case h["x-azure-ref"] != "":
		return "Azure Front Door", "X-Azure-Ref"
	case h["akamai-grn"] != "":
		return "Akamai", "Akamai-GRN"
	case h["x-akamai-transformed"] != "":
		return "Akamai", "X-Akamai-Transformed"
	case h["x-akamai-request-id"] != "":
		return "Akamai", "X-Akamai-Request-Id"
	case strings.HasPrefix(get("server"), "akamai"):
		return "Akamai", "Server"
	case h["x-fastly-request-id"] != "":
		return "Fastly", "X-Fastly-Request-Id"
	case strings.Contains(get("x-served-by"), "cache-") && h["x-timer"] != "":
		return "Fastly", "X-Served-By and X-Timer"
	case h["x-iinfo"] != "":
		return "Imperva", "X-Iinfo"
	case strings.Contains(get("x-cdn"), "imperva") || strings.Contains(get("x-cdn"), "incapsula"):
		return "Imperva", "X-CDN"
	case h["x-vercel-id"] != "":
		return "Vercel", "X-Vercel-Id"
	case h["x-nf-request-id"] != "":
		return "Netlify", "X-Nf-Request-Id"
	case get("server") == "netlify":
		return "Netlify", "Server"
	case strings.Contains(get("via"), "google"):
		return "Google front end", "Via"
	}
	return "", ""
}

// ClassifyWeb infers a TLS provider from the network observations for a web endpoint.
// Order of evidence: a known hosted platform's host name or DNS alias, then
// a CDN's DNS alias, then response headers, then network owner.
func ClassifyWeb(r result.Record) Terminator {
	if p, ok := matchSuffix(r.Host, hostedPlatformSuffixes); ok {
		return Terminator{Kind: KindHostedPlatform, Provider: p, Evidence: "host name " + r.Host}
	}
	if p, ok := matchSuffix(r.DNS.CNAME, hostedPlatformSuffixes); ok {
		return Terminator{Kind: KindHostedPlatform, Provider: p, Evidence: "DNS alias " + r.DNS.CNAME}
	}
	if p, ok := matchSuffix(r.DNS.CNAME, cdnCNAMESuffixes); ok {
		return Terminator{Kind: KindCDN, Provider: p, Evidence: "DNS alias " + r.DNS.CNAME}
	}
	if r.HTTP != nil && r.HTTP.Headers != nil {
		if p, headers := headerCDN(r.HTTP.Headers); p != "" {
			return Terminator{Kind: KindCDN, Provider: p, Evidence: "HTTP response header evidence from " + headers}
		}
	}
	t := Terminator{Kind: KindUnknown}
	var evidence []string
	if r.DNS.CNAME != "" {
		evidence = append(evidence, "DNS alias "+r.DNS.CNAME+" has no recognised provider suffix")
	}
	if r.Network != nil && r.Network.ASN != 0 {
		if p, ok := cdnASNs[r.Network.ASN]; ok {
			return Terminator{Kind: KindCDN, Provider: p, Evidence: asnEvidence(r.Network)}
		}
		t.Provider = r.Network.Name
		if p, ok := cloudASNs[r.Network.ASN]; ok {
			t.Provider = p + " cloud"
		}
		evidence = append(evidence, asnEvidence(r.Network))
	} else {
		evidence = append(evidence, "network owner not found")
	}
	if r.HTTP != nil && r.HTTP.Error == "" && r.HTTP.Status != 0 {
		if strings.HasPrefix(strings.ToLower(r.HTTP.Headers["server"]), "awselb") {
			t.Provider = "AWS load balancer"
			evidence = append(evidence, "AWS load balancer response header")
		}
		evidence = append(evidence, "no recognised CDN response headers")
	} else {
		evidence = append(evidence, "no usable HTTP response")
	}
	t.Evidence = strings.Join(evidence, "; ")
	return t
}

// ClassifyMail decides whether an MX host belongs to a hosted mail service.
func ClassifyMail(r result.Record) Terminator {
	if r.Host == "" {
		return Terminator{Kind: KindUnknown, Evidence: "no mail server found"}
	}
	if p, ok := matchSuffix(r.Host, mailProviderSuffixes); ok {
		return Terminator{Kind: KindMailProvider, Provider: p, Evidence: "MX host name " + r.Host}
	}
	if r.Network != nil && r.Network.ASN != 0 {
		return Terminator{Kind: KindUnknown, Provider: r.Network.Name, Evidence: asnEvidence(r.Network)}
	}
	return Terminator{Kind: KindUnknown, Evidence: "network owner not found"}
}

func asnEvidence(n *result.Network) string {
	s := "network AS" + strconv.FormatUint(uint64(n.ASN), 10)
	if n.Name != "" {
		s += " (" + n.Name + ")"
	}
	return s
}
