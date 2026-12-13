package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"sync"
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

// websiteWorkers bounds concurrent visits. Each origin still receives one
// request per run, however many directory entries share it.
const websiteWorkers = 16

// A single HEAD request needs no page content or response headers stored.
// An unsuccessful request leaves an explicit unknown, never a negative.
func visitWebsites(ctx context.Context, client *http.Client, agent string, visits []result.WebsiteVisit) {
	byURL := map[string][]int{}
	var order []string
	for i, v := range visits {
		if _, ok := byURL[v.URL]; !ok {
			order = append(order, v.URL)
		}
		byURL[v.URL] = append(byURL[v.URL], i)
	}
	jobs := make(chan string)
	var wg sync.WaitGroup
	for range min(websiteWorkers, len(order)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for u := range jobs {
				if ctx.Err() != nil {
					continue
				}
				at := time.Now().UTC()
				connected, group := visitOnce(ctx, client, agent, u)
				for _, i := range byURL[u] {
					visits[i].At, visits[i].Connected, visits[i].KeyExchange = at, connected, group
				}
			}
		}()
	}
	for _, u := range order {
		if ctx.Err() != nil {
			break
		}
		select {
		case jobs <- u:
		case <-ctx.Done():
		}
	}
	close(jobs)
	wg.Wait()
}

func visitOnce(ctx context.Context, client *http.Client, agent, rawURL string) (bool, string) {
	if ctx.Err() != nil {
		return false, ""
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, rawURL, nil)
	if err != nil || req.URL.Scheme != "https" || req.URL.User != nil {
		return false, ""
	}
	req.Header.Set("User-Agent", agent)
	resp, err := client.Do(req) //nolint:gosec // reviewed links, public destinations only, redirects disabled
	if err != nil {
		return false, ""
	}
	_ = resp.Body.Close()
	if resp.TLS == nil || len(resp.TLS.VerifiedChains) == 0 {
		return false, ""
	}
	if resp.TLS.CurveID == 0 {
		return true, ""
	}
	return true, resp.TLS.CurveID.String()
}
