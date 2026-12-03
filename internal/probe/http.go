package probe

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// headerAllowList is the only response headers we keep. They identify who
// terminates TLS (CDNs and load balancers stamp their own headers) or are
// directly security-relevant. We deliberately do not store cookies or
// headers that reveal software versions.
var headerAllowList = []string{
	"Server", "Via", "X-Cache", "X-Served-By", "X-Timer", "X-CDN",
	"CF-Ray", "CF-Cache-Status",
	"X-Amz-Cf-Id", "X-Amz-Cf-Pop",
	"X-Azure-Ref", "X-MSEdge-Ref",
	"Akamai-GRN", "X-Akamai-Transformed", "X-Akamai-Request-ID",
	"X-Iinfo",
	"X-Fastly-Request-ID",
	"X-Vercel-Id", "X-NF-Request-ID",
	"Strict-Transport-Security", "Alt-Svc",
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
	for _, h := range headerAllowList {
		if v := resp.Header.Values(h); len(v) > 0 {
			if out.Headers == nil {
				out.Headers = map[string]string{}
			}
			out.Headers[strings.ToLower(h)] = truncate(strings.Join(v, ", "), 300)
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
