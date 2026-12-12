package result

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var websiteHost = regexp.MustCompile(`(?i)^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

// WebsiteHostname returns the host of a reviewed HTTPS link, or an empty
// string for a malformed domain, non-default port or embedded credentials.
func WebsiteHostname(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || !websiteHost.MatchString(u.Hostname()) ||
		len(u.Hostname()) > 253 || (u.Host != u.Hostname() && u.Host != u.Hostname()+":443") {
		return ""
	}
	return u.Hostname()
}

// ValidateWebsiteVisits checks the stored observations against their own
// run, never against a newer version of the directory.
func (r Run) ValidateWebsiteVisits() error {
	if r.Schema < 3 && r.WebsiteVisits != nil {
		return fmt.Errorf("schema %d cannot contain website visits", r.Schema)
	}
	seen := make(map[string]bool)
	for i, v := range r.WebsiteVisits {
		if WebsiteHostname(v.URL) == "" ||
			strings.TrimSpace(v.ID) == "" || seen[v.ID] || v.At.IsZero() || v.At.Before(r.StartedAt) || v.At.After(r.FinishedAt) ||
			(!v.Connected && v.KeyExchange != "") {
			return fmt.Errorf("invalid or duplicate website visit %d", i+1)
		}
		seen[v.ID] = true
	}
	return nil
}
