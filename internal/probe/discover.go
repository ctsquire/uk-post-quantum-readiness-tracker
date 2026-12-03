package probe

import (
	"html"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// Candidate is a host found on a homepage that might be a login or API
// address. Candidates are suggestions for a person to check and add to the
// organisation list with a source; they are never added automatically.
type Candidate struct {
	Host   string `json:"host"`
	Role   string `json:"suggested_role"`
	Reason string `json:"reason"`
	Href   string `json:"href"`
}

var (
	anchorRe  = regexp.MustCompile(`(?is)<a\b([^>]*)>(.*?)</a>`)
	hrefRe    = regexp.MustCompile(`(?is)\bhref\s*=\s*("([^"]*)"|'([^']*)')`)
	tagRe     = regexp.MustCompile(`(?s)<[^>]*>`)
	loginWord = regexp.MustCompile(`(?i)\b(log ?in|sign ?in|log on|online banking|internet banking|my account)\b`)
	apiWord   = regexp.MustCompile(`(?i)\b(api|developer|open banking)\b`)
)

// FindCandidates scans an HTML page for links whose text or address
// suggests sign-in or API hosts on a different host name from the page.
func FindCandidates(page []byte, pageURL string) []Candidate {
	base, err := url.Parse(pageURL)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var out []Candidate
	for _, m := range anchorRe.FindAllSubmatch(page, -1) {
		hm := hrefRe.FindSubmatch(m[1])
		if hm == nil {
			continue
		}
		raw := string(hm[2])
		if raw == "" {
			raw = string(hm[3])
		}
		u, err := base.Parse(html.UnescapeString(strings.TrimSpace(raw)))
		if err != nil || u.Scheme != "https" || u.Hostname() == "" {
			continue
		}
		host := strings.ToLower(u.Hostname())
		text := strings.Join(strings.Fields(html.UnescapeString(tagRe.ReplaceAllString(string(m[2]), " "))), " ")
		role, reason := "", ""
		switch {
		case loginWord.MatchString(text):
			role, reason = "login", "link text: "+text
		case loginWord.MatchString(host) || strings.Contains(host, "login") || strings.Contains(host, "signin") || strings.Contains(host, "onlinebanking"):
			role, reason = "login", "host name"
		case apiWord.MatchString(text):
			role, reason = "api", "link text: "+text
		case strings.HasPrefix(host, "api.") || strings.HasPrefix(host, "developer."):
			role, reason = "api", "host name"
		default:
			continue
		}
		if host == strings.ToLower(base.Hostname()) || seen[host+role] {
			continue
		}
		seen[host+role] = true
		out = append(out, Candidate{Host: host, Role: role, Reason: truncate(reason, 120), Href: u.String()})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Role != out[j].Role {
			return out[i].Role < out[j].Role
		}
		return out[i].Host < out[j].Host
	})
	return out
}
