package probe_test

import (
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/probe"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

func TestHTTPHeaderEvidence(t *testing.T) {
	type headers = map[string]string
	for _, tc := range []struct {
		name     string
		sent     headers
		stored   headers
		provider string
	}{
		{"Cloudflare", headers{"Server": "Cloudflare/2.3 (proxy/1.2)"}, headers{"server": "cloudflare"}, "Cloudflare"},
		{"Akamai", headers{"Server": "AkamaiGHost/10.1"}, headers{"server": "akamai"}, "Akamai"},
		{"AWS load balancer", headers{"Server": "awselb/2.0"}, headers{"server": "awselb"}, "AWS load balancer"},
		{"Netlify", headers{"Server": "Netlify"}, headers{"server": "netlify"}, "Netlify"},
		{"CloudFront", headers{"Via": "1.1 proxy (Varnish/7.5), 1.1 edge (CloudFront)"}, headers{"via": "cloudfront"}, "Amazon CloudFront"},
		{"Google", headers{"Via": "1.1 google, 1.1 proxy/4.2"}, headers{"via": "google"}, "Google front end"},
		{"Imperva", headers{"X-CDN": "Imperva/3.4"}, headers{"x-cdn": "imperva"}, "Imperva"},
		{"Incapsula", headers{"X-CDN": "Incapsula (edge/4)"}, headers{"x-cdn": "incapsula"}, "Imperva"},
		{"Fastly pair", headers{"X-Served-By": "cache-lhr (edge/1.2)", "X-Timer": "proxy/2.3"}, headers{"x-served-by": "cache-", "x-timer": "present"}, "Fastly"},
		{"incomplete Fastly evidence", headers{"X-Served-By": "cache-lhr"}, headers{"x-served-by": "cache-"}, ""},
		{"provider header by name", headers{"X-Azure-Ref": "proxy/2.3"}, headers{"x-azure-ref": "present"}, "Azure Front Door"},
		{"unrecognised products", headers{
			"Server": "Microsoft-IIS/10.0", "Via": "1.1 proxy (Apache/2.4.62)", "X-CDN": "edge/3.0",
			"X-Cache": "varnish/7.5", "X-Powered-By": "PHP/8.3", "Set-Cookie": "private",
		}, nil, ""},
		{"security extensions", headers{
			"Strict-Transport-Security": "max-age=3600; product=proxy/2.3",
			"Alt-Svc":                   `h3="proxy-1.2.example:443"; ma=3600`,
		}, headers{"strict-transport-security": "present", "alt-svc": "present"}, ""},
		{"long security setting", headers{"Strict-Transport-Security": "max-age=" + strings.Repeat("9", 300)}, headers{"strict-transport-security": "present"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			responseRead := make(chan struct{})
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				for k, v := range tc.sent {
					w.Header().Set(k, v)
				}
				w.Header().Set("Content-Length", "0")
				w.WriteHeader(http.StatusOK)
				if err := http.NewResponseController(w).Flush(); err != nil {
					t.Errorf("flush fixture headers: %v", err)
					return
				}
				// The client disables keep-alives. Let it read the headers
				// before returning from the handler closes the connection.
				<-responseRead
			}))
			defer srv.Close()
			defer close(responseRead)
			addr := srv.Listener.Addr().(*net.TCPAddr)
			f := probe.HTTPFetcher{Dialer: &net.Dialer{}, Timeout: 3 * time.Second}
			got, _ := f.Fetch(t.Context(), "test.example", addr.IP.String(), addr.Port)
			if got.Status != http.StatusOK || !maps.Equal(got.Headers, tc.stored) {
				t.Fatalf("HTTP = %+v, want status 200 and headers %v", got, tc.stored)
			}
			if term := assess.ClassifyWeb(result.Record{HTTP: &got}); term.Provider != tc.provider {
				t.Errorf("provider = %q, want %q", term.Provider, tc.provider)
			}
		})
	}
}
