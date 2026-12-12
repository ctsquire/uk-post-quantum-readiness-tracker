package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/netinfo"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

func includeDailyWebsites(only string, dry bool) bool {
	return os.Getenv("PQTRACKER_DAILY_WEBSITES") == "1" && only == "" && !dry
}

// Use the default HTTPS offer and normal certificate checks. Keep each
// observation on the reviewed origin, even when a site sends a redirect.
func websiteClient() *http.Client {
	return &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			DisableKeepAlives: true,
			ForceAttemptHTTP2: true,
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				host, port, err := net.SplitHostPort(addr)
				if err != nil || port != "443" {
					return nil, errors.New("expected HTTPS on the default port")
				}
				ip := netinfo.Resolve(ctx, net.DefaultResolver, host).Probed
				if ip == "" {
					return nil, errors.New("no public address")
				}
				return (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort(ip, port))
			},
		},
	}
}

// A single HEAD request needs no page content or response headers stored.
// An unsuccessful request leaves an explicit unknown, never a negative.
func visitWebsites(ctx context.Context, client *http.Client, agent string, visits []result.WebsiteVisit) {
	for i := range visits {
		if ctx.Err() != nil {
			return
		}
		v := &visits[i]
		v.At = time.Now().UTC()
		req, err := http.NewRequestWithContext(ctx, http.MethodHead, v.URL, nil)
		if err != nil || req.URL.Scheme != "https" || req.URL.User != nil {
			continue
		}
		req.Header.Set("User-Agent", agent)
		resp, err := client.Do(req) //nolint:gosec // reviewed links, public destinations only, redirects disabled
		if err != nil {
			continue
		}
		_ = resp.Body.Close()
		if resp.TLS == nil || len(resp.TLS.VerifiedChains) == 0 {
			continue
		}
		v.Connected = true
		if resp.TLS.CurveID != 0 {
			v.KeyExchange = resp.TLS.CurveID.String()
		}
	}
}
