package scan

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/probe"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

func TestRedirectEvidence(t *testing.T) {
	for _, tc := range []struct{ location, host string }{
		{"https://visitor:secret@elsewhere.test:8443/private?token=fabricated#fragment", "elsewhere.test"},
		{"/private?token=fabricated", "origin.test"},
		{"https://%zz/private", ""},
	} {
		t.Run(tc.location, func(t *testing.T) {
			var requests atomic.Int32
			responseRead := make(chan struct{})
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				requests.Add(1)
				w.Header().Set("Location", tc.location)
				w.Header().Set("Server", "cloudflare")
				w.Header().Set("Content-Length", "0")
				w.WriteHeader(http.StatusFound)
				if err := http.NewResponseController(w).Flush(); err != nil {
					t.Errorf("flush redirect headers: %v", err)
					return
				}
				// Fetch disables keep-alives. Let it read the redirect before
				// returning from the handler can close the connection.
				<-responseRead
			}))
			defer server.Close()
			defer close(responseRead)
			f := probe.HTTPFetcher{Dialer: mapDialer{m: map[string]string{"192.0.2.1:443": server.Listener.Addr().String()}}, Timeout: 5 * time.Second}
			h, page := f.Fetch(t.Context(), "origin.test", "192.0.2.1", 443)
			raw, err := json.Marshal(h)
			if err != nil {
				t.Fatal(err)
			}
			if string(raw) != `{"status":302,"headers":{"server":"cloudflare"}}` {
				t.Fatalf("raw HTTP = %s", raw)
			}
			if page.RedirectHost != tc.host || requests.Load() != 1 {
				t.Fatalf("discovery host = %q, requests = %d", page.RedirectHost, requests.Load())
			}
			e := assess.ForEndpoint(result.Record{Host: "origin.test", Role: result.RoleWebsite, HTTP: &h})
			if e.Terminator.Provider != "Cloudflare" || e.Terminator.Kind != assess.KindCDN {
				t.Fatalf("responder attribution = %+v", e.Terminator)
			}
		})
	}
}

type failedDialer struct{}

func (failedDialer) DialContext(context.Context, string, string) (net.Conn, error) {
	return nil, errors.New("fabricated transport detail from 192.0.2.219:45678")
}

func TestConnectionEvidence(t *testing.T) {
	target := probe.Target{Host: "origin.test", IP: "192.0.2.2", Port: 443}
	p := probe.Prober{Dialer: failedDialer{}, Timeout: time.Second}
	o := p.Run(t.Context(), target, probe.WebSpecs()[:1], nil)
	f := probe.HTTPFetcher{Dialer: failedDialer{}, Timeout: time.Second}
	h, _ := f.Fetch(t.Context(), target.Host, target.IP, target.Port)
	raw, err := json.Marshal(h)
	if err != nil || string(raw) != `{"error":"HTTP request failed"}` {
		t.Fatalf("raw HTTP = %s, err = %v", raw, err)
	}
	got := o.Probes[0]
	got.DurationMS = 0 // wall time varies
	raw, err = json.Marshal(got)
	if err != nil || string(raw) != `{"name":"baseline","outcome":"error","error":"could not connect","attempts":1,"duration_ms":0}` {
		t.Fatalf("raw probe = %s, err = %v", raw, err)
	}
	e := assess.ForEndpoint(result.Record{Host: target.Host, Role: result.RoleWebsite, HTTP: &h, Probes: o.Probes})
	if e.Reachable != tri.Unknown || !reflect.DeepEqual(e.Unknowns, []string{"baseline: could not connect"}) {
		t.Fatalf("endpoint = %+v", e)
	}
}

func TestReplayBoundsOlderDiagnostics(t *testing.T) {
	const id = "2026-12-01T030000Z"
	const line = `{"schema":2,"run_id":"2026-12-01T030000Z","host":"origin.test","role":"website",` +
		`"http":{"status":302,"location":"https://elsewhere.test/private?fabricated","headers":{"server":"cloudflare"}},` +
		`"dns":{"error":"lookup fabricated: i/o timeout"},"probes":[` +
		`{"name":"baseline","outcome":"error","error":"dial tcp fabricated: connection refused"},` +
		`{"name":"pq_only","outcome":"error","error":"fabricated detail"},` +
		`{"name":"tls12_nofs","outcome":"error","error":"connect: dial tcp fabricated: no route to host"}]}`
	const mailLine = `{"schema":2,"run_id":"2026-12-01T030000Z","host":"mx.test","role":"mail",` +
		`"smtp":{"banner":"mx.test ESMTP","starttls_offered":false},"probes":[` +
		`{"name":"baseline","outcome":"error","error":"before TLS: server does not offer STARTTLS"},` +
		`{"name":"tls13_classical","outcome":"error","error":"before TLS: unexpected reply from fabricated"}]}`
	run := strings.Replace(schema1Run, "%d", "2", 1)
	run = strings.Replace(run, `"endpoints":1`, `"endpoints":2`, 1)
	run = strings.Replace(run, `"open":false`, `"open":false,"error":"banner: unexpected reply from fabricated"`, 1)
	dir := t.TempDir()
	writeRawRun(t, dir, id, run, line+"\n"+mailLine)
	runs, err := ReadAll(dir)
	if err != nil {
		t.Fatal(err)
	}
	r := runs[0].Records[0]
	e := assess.ForEndpoint(r)
	want := []string{"DNS: connection timed out", "baseline: connection refused", "pq_only: TLS handshake failed",
		"tls12_nofs: could not connect"}
	if !reflect.DeepEqual(e.Unknowns, want) || e.Reachable != tri.Unknown || e.Terminator.Provider != "Cloudflare" {
		t.Fatalf("historical endpoint = %+v", e)
	}
	if r.HTTP.Location != "https://elsewhere.test/private?fabricated" {
		t.Fatalf("historical location = %q", r.HTTP.Location)
	}
	mail := assess.ForEndpoint(runs[0].Records[1])
	want = []string{"baseline: server does not offer STARTTLS", "tls13_classical: SMTP greeting or negotiation failed"}
	if !reflect.DeepEqual(mail.Unknowns, want) || mail.Encrypted != tri.No || mail.Reachable != tri.Unknown {
		t.Fatalf("historical mail endpoint = %+v", mail)
	}
	summary := assess.Summarise(nil, runs[0].Run, nil)
	if summary.Port25.Error != "SMTP greeting or negotiation failed" {
		t.Fatalf("historical port 25 summary = %+v", summary.Port25)
	}
}
