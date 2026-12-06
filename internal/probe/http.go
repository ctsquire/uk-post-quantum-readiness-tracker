package probe

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// Keep ordinary security settings when the entire value is safe to publish.
// Extensions and alternative hostnames can contain arbitrary product strings.
const (
	hstsDirective = `(?:max-age\s*=\s*[0-9]+|includeSubDomains|preload)`
	altService    = `(?:h2|h3(?:-[0-9]+)?)\s*=\s*":[0-9]+"(?:\s*;\s*(?:ma\s*=\s*[0-9]+|persist\s*=\s*1))*`
)

var (
	hstsSetting = regexp.MustCompile(`(?i)^` + hstsDirective + `(?:\s*;\s*` + hstsDirective + `)*\s*;?$`)
	altSetting  = regexp.MustCompile(`^(?:clear|` + altService + `(?:\s*,\s*` + altService + `)*)$`)
)

// headerEvidence returns the part of a header used by assess, or a bounded
// security setting. No free-form server, proxy or request ID is retained.
func headerEvidence(name, value string) string {
	if value == "" {
		return ""
	}
	switch name {
	case "cf-ray", "x-amz-cf-id", "x-azure-ref", "akamai-grn", "x-akamai-transformed",
		"x-akamai-request-id", "x-fastly-request-id", "x-timer", "x-iinfo", "x-vercel-id", "x-nf-request-id":
		return "present"
	case "server":
		product := strings.ToLower(value)
		if i := strings.IndexAny(product, "/ \t,"); i >= 0 {
			product = product[:i]
		}
		switch {
		case product == "cloudflare", product == "netlify":
			return product
		case strings.HasPrefix(product, "akamai"):
			return "akamai"
		case strings.HasPrefix(product, "awselb"):
			return "awselb"
		}
	case "via":
		via := strings.ToLower(value)
		if strings.Contains(via, "cloudfront") {
			return "cloudfront"
		}
		if strings.Contains(via, "google") {
			return "google"
		}
	case "x-served-by":
		if strings.Contains(strings.ToLower(value), "cache-") {
			return "cache-"
		}
	case "x-cdn":
		cdn := strings.ToLower(value)
		for _, token := range []string{"imperva", "incapsula"} {
			if strings.Contains(cdn, token) {
				return token
			}
		}
	case "strict-transport-security", "alt-svc":
		if len(value) <= 300 && ((name == "strict-transport-security" && hstsSetting.MatchString(value)) ||
			(name == "alt-svc" && altSetting.MatchString(value))) {
			return value
		}
		return "present"
	}
	return ""
}

// HTTPFetcher makes one plain GET of "/" per endpoint.
type HTTPFetcher struct {
	Dialer    Dialer
	Timeout   time.Duration
	UserAgent string
	MaxBody   int64
}

// Fetch requests https://host/ from the given IP and records status,
// redirect target and allow-listed headers. It never follows redirects.
func (f *HTTPFetcher) Fetch(ctx context.Context, host, ip string, port int) (result.HTTP, []byte) {
	tr := &http.Transport{
		Proxy: nil, // never measure through a proxy: it would replace the server's TLS with its own
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return f.Dialer.DialContext(ctx, network, net.JoinHostPort(ip, strconv.Itoa(port)))
		},
		TLSClientConfig: &tls.Config{
			ServerName:         host,
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: true, //nolint:gosec // we read headers only; certificate validity is recorded by VerifyChain
		},
		ForceAttemptHTTP2:   true,
		TLSHandshakeTimeout: f.Timeout,
		DisableKeepAlives:   true,
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{
		Transport: tr,
		Timeout:   f.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	u := "https://" + host
	if port != 443 {
		u += ":" + strconv.Itoa(port)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u+"/", nil)
	if err != nil {
		return result.HTTP{Error: err.Error()}, nil
	}
	req.Header.Set("User-Agent", f.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-GB,en;q=0.8")
	resp, err := client.Do(req)
	if err != nil {
		return result.HTTP{Error: err.Error()}, nil
	}
	defer func() { _ = resp.Body.Close() }()
	maxBody := f.MaxBody
	if maxBody <= 0 {
		maxBody = 64 << 10
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxBody))

	out := result.HTTP{Status: resp.StatusCode, Location: resp.Header.Get("Location")}
	for name, values := range resp.Header {
		key := strings.ToLower(name)
		if v := headerEvidence(key, strings.TrimSpace(strings.Join(values, ", "))); v != "" {
			if out.Headers == nil {
				out.Headers = map[string]string{}
			}
			out.Headers[key] = v
		}
	}
	return out, body
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
