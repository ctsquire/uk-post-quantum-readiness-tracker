package scan

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/probe"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/testpki"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

// mapDialer sends connections for fake addresses to real local listeners.
type mapDialer struct{ m map[string]string }

func (d mapDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	real, ok := d.m[addr]
	if !ok {
		return nil, fmt.Errorf("dial %s: no route (test)", addr)
	}
	var nd net.Dialer
	return nd.DialContext(ctx, network, real)
}

type fakeResolver struct {
	hosts map[string]string
	cname map[string]string
	asn   map[string]string // reversed-ip origin query -> TXT
	mx    map[string][]*net.MX
}

func (f fakeResolver) LookupHost(_ context.Context, h string) ([]string, error) {
	if ip, ok := f.hosts[h]; ok {
		return []string{ip}, nil
	}
	return nil, errors.New("no such host")
}
func (f fakeResolver) LookupCNAME(_ context.Context, h string) (string, error) {
	if c, ok := f.cname[h]; ok {
		return c, nil
	}
	return h + ".", nil
}
func (f fakeResolver) LookupTXT(_ context.Context, n string) ([]string, error) {
	if v, ok := f.asn[n]; ok {
		return []string{v}, nil
	}
	return nil, errors.New("nxdomain")
}
func (f fakeResolver) LookupMX(_ context.Context, n string) ([]*net.MX, error) {
	if v, ok := f.mx[n]; ok {
		return v, nil
	}
	return nil, errors.New("nxdomain")
}

// Wait for the client to consume the response or TLS alert before closing.
// The connection deadline bounds the wait.
func closeAfterPeer(c net.Conn) {
	_, _ = io.Copy(io.Discard, c)
	_ = c.Close()
}

// Handshake-only probes close without sending an HTTP request.
func readGET(tc *tls.Conn) bool {
	req, err := http.ReadRequest(bufio.NewReader(tc))
	if err != nil {
		return false
	}
	_ = req.Body.Close()
	return req.Method == http.MethodGet
}

func serveTLS(t *testing.T, cfg *tls.Config, smtp bool) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer closeAfterPeer(c)
				_ = c.SetDeadline(time.Now().Add(5 * time.Second))
				if smtp {
					r := bufio.NewReader(c)
					_, _ = fmt.Fprint(c, "220 mx ESMTP\r\n")
					if l, _ := r.ReadString('\n'); !strings.HasPrefix(l, "EHLO") {
						return
					}
					_, _ = fmt.Fprint(c, "250-mx\r\n250 STARTTLS\r\n")
					if l, _ := r.ReadString('\n'); !strings.HasPrefix(l, "STARTTLS") {
						return // e.g. the port 25 check sends QUIT
					}
					_, _ = fmt.Fprint(c, "220 go\r\n")
				}
				tc := tls.Server(c, cfg)
				if err := tc.Handshake(); err != nil {
					return
				}
				// Answer one HTTP request with CDN-style headers.
				if !smtp && readGET(tc) {
					_, _ = fmt.Fprint(tc, "HTTP/1.1 200 OK\r\nServer: nginx/1.27.4\r\nCF-Ray: abc\r\n"+
						"Via: 1.1 proxy (Varnish/7.5)\r\nX-Cache: HIT from proxy/2.0\r\nSet-Cookie: secret=1\r\n"+
						"Strict-Transport-Security: max-age=86400; includeSubDomains\r\nAlt-Svc: h3=\":443\"; ma=3600\r\n"+
						"Content-Length: 2\r\nConnection: close\r\n\r\nok")
				}
			}(c)
		}
	}()
	return ln.Addr().String()
}

func TestEndToEnd(t *testing.T) {
	cert, pool := testpki.Cert(t, "ecdsa", "www.org.test", "login.org.test", "mx.org.test")
	pq := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}}
	classic := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12,
		CurvePreferences: []tls.CurveID{tls.X25519}, NextProtos: []string{"http/1.1"}}

	webPQ := serveTLS(t, pq, false)
	webClassic := serveTLS(t, classic, false)
	mail := serveTLS(t, pq, true)

	dialer := mapDialer{m: map[string]string{
		"8.8.8.1:443":    webPQ,      // www: Cloudflare-fronted, PQ
		"8.8.8.2:443":    webClassic, // login: own server, classical
		"8.8.8.3:25":     mail,       // mx: PQ
		"port25.test:25": mail,
	}}
	res := fakeResolver{
		hosts: map[string]string{"www.org.test": "8.8.8.1", "login.org.test": "8.8.8.2", "mx.org.test": "8.8.8.3"},
		asn: map[string]string{
			"1.8.8.8.origin.asn.cymru.com": "13335 | 8.8.8.0/24 | GB | ripencc |",
			"2.8.8.8.origin.asn.cymru.com": "64500 | 8.8.8.0/24 | GB | ripencc |",
			"3.8.8.8.origin.asn.cymru.com": "64500 | 8.8.8.0/24 | GB | ripencc |",
		},
		mx: map[string][]*net.MX{"org.test": {{Host: "mx.org.test.", Pref: 10}}},
	}
	o := orgs.Organisation{ID: "org", Name: "Org", Sector: orgs.SectorBanks,
		Endpoints: []orgs.Endpoint{
			{Host: "www.org.test", Role: result.RoleWebsite},
			{Host: "login.org.test", Role: result.RoleLogin},
		},
		MailDomains: []orgs.Domain{{Domain: "org.test"}, {Domain: "nomail.test"}},
	}
	s := &Scanner{
		Config: Config{Concurrency: 2, PerHostGap: time.Millisecond, HandshakeTimeout: 3 * time.Second,
			SMTPTimeout: 3 * time.Second, Retries: 0, UserAgent: "test", HeloName: "probe.test",
			Port25Target: "port25.test:25", Vantage: "test"},
		Dialer: dialer, Resolver: res, Roots: pool,
	}
	run, recs := s.Run(context.Background(), []orgs.Organisation{o}, "2026-12-07T030000Z")
	if !run.Port25.Open {
		t.Fatalf("port 25 check failed: %+v", run.Port25)
	}
	if len(recs) != 4 { // www, login, mx, and the failed MX lookup for nomail.test
		t.Fatalf("got %d records", len(recs))
	}

	byHost := map[string]result.Record{}
	for _, r := range recs {
		byHost[r.Host+"|"+r.MailFor] = r
	}
	www := byHost["www.org.test|"]
	if p := www.ProbeByName(result.ProbePQOnly); p.Outcome != result.OutcomeAccepted {
		t.Fatalf("www pq: %+v", p)
	}
	login := byHost["login.org.test|"]
	if p := login.ProbeByName(result.ProbePQOnly); p.Outcome != result.OutcomeRejected {
		t.Fatalf("login pq: %+v", p)
	}
	if r := byHost["|nomail.test"]; r.DNS.Error == "" || r.Probes[0].Outcome != result.OutcomeSkipped {
		t.Fatalf("missing MX should be recorded as skipped: %+v", r)
	}

	// Store, read back, and assess.
	dir := t.TempDir()
	if _, err := Write(dir, run, recs); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(dir, run, recs); err == nil {
		t.Fatal("overwriting a run must fail")
	}
	runs, err := ReadAll(dir)
	if err != nil || len(runs) != 1 || len(runs[0].Records) != 4 {
		t.Fatalf("read back: %v %d", err, len(runs))
	}
	wantHeaders := map[string]string{
		"cf-ray": "present", "strict-transport-security": "max-age=86400; includeSubDomains",
		"alt-svc": `h3=":443"; ma=3600`,
	}
	for _, r := range runs[0].Records {
		if r.Role == result.RoleWebsite || r.Role == result.RoleLogin {
			if r.HTTP == nil || !reflect.DeepEqual(r.HTTP.Headers, wantHeaders) {
				t.Fatalf("stored HTTP evidence for %s: %+v, want %v", r.Host, r.HTTP, wantHeaders)
			}
		}
	}
	a := assess.ForOrg(o, runs[0].Records)
	if a.Level == nil || *a.Level != 2 {
		t.Fatalf("want level 2 (PQ only via CDN), got %v: %v", a.Level, a.Reasons)
	}
	if a.Coverage.WebsiteViaCDN.String() != "yes" || a.Coverage.LoginPQ.String() != "no" {
		t.Fatalf("coverage: %+v", a.Coverage)
	}
}

func TestPort25BlockedMakesMailSkipped(t *testing.T) {
	res := fakeResolver{
		hosts: map[string]string{"mx.org.test": "8.8.8.3"},
		mx:    map[string][]*net.MX{"org.test": {{Host: "mx.org.test.", Pref: 10}}},
	}
	o := orgs.Organisation{ID: "org", MailDomains: []orgs.Domain{{Domain: "org.test"}}}
	s := &Scanner{Config: Config{Concurrency: 1, HandshakeTimeout: time.Second, Port25Target: "blocked.test:25"},
		Dialer: mapDialer{m: map[string]string{}}, Resolver: res}
	run, recs := s.Run(context.Background(), []orgs.Organisation{o}, "x")
	if run.Port25.Open || !run.Port25.Checked {
		t.Fatalf("%+v", run.Port25)
	}
	for _, p := range recs[0].Probes {
		if p.Outcome != result.OutcomeSkipped {
			t.Fatalf("mail probe should be skipped, got %+v", p)
		}
	}
}

// hostLog records every connection the local servers for one simulated host
// accept, so tests can count connections and check that they never overlap
// and are spaced out.
type hostLog struct {
	handlers sync.WaitGroup // each accepted connection finishes recording before assertions
	mu       sync.Mutex
	open     int
	maxOpen  int
	conns    []connEvent // in the order they were accepted
}

type connEvent struct {
	kind       string // "tls" (a probe), "http" (the homepage request) or "smtp" (EHLO seen)
	start, end time.Time
}

func (l *hostLog) begin() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.open++
	if l.open > l.maxOpen {
		l.maxOpen = l.open
	}
	l.conns = append(l.conns, connEvent{kind: "tls", start: time.Now()})
	return len(l.conns) - 1
}

func (l *hostLog) finish(i int, kind string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.open--
	l.conns[i].end = time.Now()
	if kind != "" {
		l.conns[i].kind = kind
	}
}

func (l *hostLog) snapshot() (conns []connEvent, maxOpen int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]connEvent(nil), l.conns...), l.maxOpen
}

func (l *hostLog) count(kind string) int {
	conns, _ := l.snapshot()
	n := 0
	for _, c := range conns {
		if c.kind == kind {
			n++
		}
	}
	return n
}

// serveLogged is serveTLS with every connection written to log.
func serveLogged(t *testing.T, cfg *tls.Config, smtp bool, log *hostLog) string {
	t.Helper()
	ln, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.AcceptTCP()
			if err != nil {
				return
			}
			i := log.begin()
			log.handlers.Add(1)
			go func(c *net.TCPConn) {
				defer log.handlers.Done()
				kind := ""
				defer func() {
					_ = c.CloseWrite()
					closeAfterPeer(c)
					log.finish(i, kind)
				}()
				_ = c.SetDeadline(time.Now().Add(5 * time.Second))
				if smtp {
					r := bufio.NewReader(c)
					_, _ = fmt.Fprint(c, "220 mx ESMTP\r\n")
					if l, _ := r.ReadString('\n'); !strings.HasPrefix(l, "EHLO") {
						return
					}
					kind = "smtp"
					_, _ = fmt.Fprint(c, "250-mx\r\n250 STARTTLS\r\n")
					if l, _ := r.ReadString('\n'); !strings.HasPrefix(l, "STARTTLS") {
						return
					}
					_, _ = fmt.Fprint(c, "220 go\r\n")
				}
				tc := tls.Server(c, cfg)
				if err := tc.Handshake(); err != nil {
					return
				}
				if smtp {
					return
				}
				// A probe closes straight after the handshake; the homepage
				// request sends GET.
				if readGET(tc) {
					kind = "http"
					_, _ = fmt.Fprint(tc, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\nok")
				}
			}(c)
		}
	}()
	return ln.Addr().String()
}

// checkPolite fails if two connections to one host overlapped, or if any
// connection started less than half of gap after the previous one ended. (Half,
// because the server notices a close slightly after the client makes it.)
func checkPolite(t *testing.T, name string, log *hostLog, gap time.Duration) {
	t.Helper()
	conns, maxOpen := log.snapshot()
	if maxOpen != 1 {
		t.Errorf("%s: %d connections were open at once, want 1", name, maxOpen)
	}
	for i := 1; i < len(conns); i++ {
		if pause := conns[i].start.Sub(conns[i-1].end); pause < gap/2 {
			t.Errorf("%s: connection %d (%s) started %v after connection %d (%s) ended, want about %v",
				name, i, conns[i].kind, pause, i-1, conns[i-1].kind, gap)
		}
	}
}

func politeScanner(dialer mapDialer, res fakeResolver, pool *x509.CertPool, gap time.Duration) *Scanner {
	return &Scanner{
		Config: Config{Concurrency: 8, PerHostGap: gap, HandshakeTimeout: 3 * time.Second,
			SMTPTimeout: 3 * time.Second, Retries: 0, UserAgent: "test", HeloName: "probe.test",
			Port25Target: "port25.test:25", Vantage: "test"},
		Dialer: dialer, Resolver: res, Roots: pool,
	}
}

// A web host listed under two roles, and an MX host shared by two mail
// domains (as hosted mail-security services are), are each contacted once
// per run, one connection at a time, and the result is attributed to every
// endpoint that uses them.
func TestSharedHostsProbedOnce(t *testing.T) {
	const gap = 100 * time.Millisecond
	cert, pool := testpki.Cert(t, "ecdsa", "www.shared.test", "mx.hosted.test")
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}}
	var web, mail hostLog
	dialer := mapDialer{m: map[string]string{
		"8.8.8.10:443":   serveLogged(t, cfg, false, &web),
		"8.8.8.20:25":    serveLogged(t, cfg, true, &mail),
		"port25.test:25": serveTLS(t, cfg, true),
	}}
	res := fakeResolver{
		hosts: map[string]string{"www.shared.test": "8.8.8.10", "mx.hosted.test": "8.8.8.20"},
		mx: map[string][]*net.MX{
			"a.test": {{Host: "mx.hosted.test.", Pref: 10}},
			"b.test": {{Host: "MX.hosted.test.", Pref: 5}},
		},
	}
	list := []orgs.Organisation{
		{ID: "a", Endpoints: []orgs.Endpoint{{Host: "www.shared.test", Role: result.RoleWebsite}},
			MailDomains: []orgs.Domain{{Domain: "a.test"}}},
		{ID: "b", Endpoints: []orgs.Endpoint{{Host: "www.shared.test", Role: result.RoleLogin}},
			MailDomains: []orgs.Domain{{Domain: "b.test"}}},
	}
	_, recs := politeScanner(dialer, res, pool, gap).Run(context.Background(), list, "x")

	// The client can finish its final handshake before the server records it.
	web.handlers.Wait()
	mail.handlers.Wait()
	if n, h := web.count("tls"), web.count("http"); n != 9 || h != 1 {
		t.Errorf("web host: %d probe connections and %d homepage requests, want 9 and 1 (once, not once per role)", n, h)
	}
	if n := mail.count("smtp"); n != 5 {
		t.Errorf("MX host: %d SMTP conversations, want 5 (once, not once per mail domain)", n)
	}
	if conns, _ := web.snapshot(); len(conns) == 0 || conns[len(conns)-1].kind != "http" {
		t.Errorf("the homepage request should be the last web connection: %+v", conns)
	}
	checkPolite(t, "web host", &web, gap)
	checkPolite(t, "MX host", &mail, gap)

	// Records: one per endpoint, each attributed to its own organisation.
	if len(recs) != 4 {
		t.Fatalf("got %d records, want 4", len(recs))
	}
	got := map[string]result.Record{}
	for _, r := range recs {
		got[string(r.Role)+"|"+r.Host+"|"+r.MailFor+"|"+strings.Join(r.OrgIDs, ",")] = r
	}
	pairs := [][2]string{
		{"website|www.shared.test||a", "login|www.shared.test||b"},
		{"mail|mx.hosted.test|a.test|a", "mail|mx.hosted.test|b.test|b"},
	}
	for _, p := range pairs {
		r1, ok1 := got[p[0]]
		r2, ok2 := got[p[1]]
		if !ok1 || !ok2 {
			t.Fatalf("missing record %q or %q in %v", p[0], p[1], keys(got))
		}
		if len(r1.Probes) == 0 || r1.ProbeByName(result.ProbePQOnly).Outcome != result.OutcomeAccepted {
			t.Errorf("%s: pq_only should be accepted: %+v", p[0], r1.Probes)
		}
		if !reflect.DeepEqual(r1.Probes, r2.Probes) || !reflect.DeepEqual(r1.DNS, r2.DNS) || r1.StartedAt != r2.StartedAt {
			t.Errorf("%s and %s should carry the same observations", p[0], p[1])
		}
	}
	if www := got["website|www.shared.test||a"]; www.HTTP == nil || www.HTTP.Status != 200 {
		t.Errorf("homepage: %+v", www.HTTP)
	}
	if mx := got["mail|mx.hosted.test|b.test|b"]; mx.SMTP == nil || !mx.SMTP.STARTTLSOffered || mx.Port != 25 {
		t.Errorf("mail record: %+v", mx)
	}

	// Each organisation assesses from its own records.
	for _, o := range list {
		a := assess.ForOrg(o, recs)
		if len(a.Endpoints) != 2 {
			t.Errorf("org %s: %d endpoints assessed, want 2 (one web, one mail)", o.ID, len(a.Endpoints))
		}
	}
}

// A host that is both a web host and an MX host gets its web probes, the
// homepage request and its SMTP conversations from one worker, in turn.
func TestWebAndMailOnOneHostDoNotOverlap(t *testing.T) {
	const gap = 100 * time.Millisecond
	cert, pool := testpki.Cert(t, "ecdsa", "mail.org.test")
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}}
	var host hostLog // both listeners stand for the same host
	dialer := mapDialer{m: map[string]string{
		"8.8.8.30:443":   serveLogged(t, cfg, false, &host),
		"8.8.8.30:25":    serveLogged(t, cfg, true, &host),
		"port25.test:25": serveTLS(t, cfg, true),
	}}
	res := fakeResolver{
		hosts: map[string]string{"mail.org.test": "8.8.8.30"},
		mx:    map[string][]*net.MX{"org.test": {{Host: "mail.org.test.", Pref: 10}}},
	}
	list := []orgs.Organisation{{ID: "org",
		Endpoints:   []orgs.Endpoint{{Host: "mail.org.test", Role: result.RoleAPI}},
		MailDomains: []orgs.Domain{{Domain: "org.test"}}}}
	_, recs := politeScanner(dialer, res, pool, gap).Run(context.Background(), list, "x")
	host.handlers.Wait()
	if len(recs) != 2 {
		t.Fatalf("got %d records, want 2", len(recs))
	}
	if n, h, m := host.count("tls"), host.count("http"), host.count("smtp"); n != 9 || h != 1 || m != 5 {
		t.Errorf("got %d probe connections, %d homepage requests and %d SMTP conversations, want 9, 1 and 5", n, h, m)
	}
	checkPolite(t, "host", &host, gap)
}

func keys(m map[string]result.Record) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// These record calls at the resolver and dialer boundaries. Every dial fails
// locally, so even an unexpected destination cannot reach the network.
type destinationResolver struct {
	fakeResolver
	answers []string
	queries []string
}

func (r *destinationResolver) LookupHost(context.Context, string) ([]string, error) {
	return r.answers, nil
}

func (r *destinationResolver) LookupTXT(_ context.Context, name string) ([]string, error) {
	r.queries = append(r.queries, name)
	return nil, errors.New("no fixture ASN record")
}

type recordingDialer struct {
	addresses []string
}

func (d *recordingDialer) DialContext(_ context.Context, _, address string) (net.Conn, error) {
	d.addresses = append(d.addresses, address)
	return nil, errors.New("offline fixture")
}

func TestWebAndMXUseSelectedDestination(t *testing.T) {
	const v6Query = "1.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.7.4.6.0.6.2.origin6.asn.cymru.com"
	for _, tc := range []struct {
		name       string
		answers    []string
		ip, origin string
	}{
		{"public IPv6", []string{"2606:4700:0000::1", "2606:4700::2"}, "2606:4700::1", v6Query},
		{"mixed", []string{"127.0.0.1", "2606:4700::1", "::ffff:8.8.4.4", "8.8.8.8"}, "8.8.4.4", "4.4.8.8.origin.asn.cymru.com"},
		{"ineligible", []string{"::ffff:127.0.0.1", "fe80::1", "invalid"}, "", ""},
		{"empty", nil, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := &destinationResolver{answers: tc.answers, fakeResolver: fakeResolver{
				mx: map[string][]*net.MX{"org.test": {{Host: "service.test."}}},
			}}
			d := &recordingDialer{}
			s := &Scanner{Resolver: res, Dialer: d, Config: Config{HandshakeTimeout: time.Second, SMTPTimeout: time.Second}}
			list := []orgs.Organisation{{ID: "one", Endpoints: []orgs.Endpoint{{Host: "service.test", Role: result.RoleWebsite}},
				MailDomains: []orgs.Domain{{Domain: "org.test"}}}}
			jobs := newJobs()
			s.addWeb(jobs, list)
			if failed := s.addMail(context.Background(), jobs, list, "fixture"); len(failed) != 0 || len(jobs.list) != 1 {
				t.Fatalf("MX discovery: %+v, jobs %+v", failed, jobs.list)
			}
			records := s.scanHost(context.Background(), jobs.list[0], "fixture", false)
			if len(records) != 2 {
				t.Fatalf("got %d records, want web and MX", len(records))
			}
			var wantQueries, wantDials []string
			for _, r := range records {
				if r.DNS.Probed != tc.ip || !slices.Equal(r.DNS.Addresses, tc.answers) {
					t.Fatalf("host %s: %+v", r.Host, r.DNS)
				}
				if tc.ip == "" {
					if r.DNS.Error == "" || r.Network != nil || r.HTTP != nil || r.SMTP != nil || len(r.Probes) == 0 {
						t.Fatalf("expected skipped %s record: %+v", r.Role, r)
					}
					for _, p := range r.Probes {
						if p.Outcome != result.OutcomeSkipped || p.Error == "" {
							t.Errorf("expected skipped probe: %+v", p)
						}
					}
					if e := assess.ForEndpoint(r); e.PQ != tri.Unknown || e.Reachable != tri.Unknown {
						t.Errorf("expected unknown readiness: %+v", e)
					}
				}
			}
			if tc.ip != "" {
				wantQueries = []string{tc.origin}
				// Each web handshake plus the homepage request, then each mail handshake.
				for range len(probe.WebSpecs()) + 1 {
					wantDials = append(wantDials, net.JoinHostPort(tc.ip, "443"))
				}
				for range probe.MailSpecs() {
					wantDials = append(wantDials, net.JoinHostPort(tc.ip, "25"))
				}
			}
			if !slices.Equal(res.queries, wantQueries) || !slices.Equal(d.addresses, wantDials) {
				t.Errorf("ASN queries %v, want %v; dials %v, want %v", res.queries, wantQueries, d.addresses, wantDials)
			}
		})
	}
}

func TestScanSkipsOnlyReferenceEntries(t *testing.T) {
	api := orgs.Endpoint{Host: "openbanking.monzo.com", Role: result.RoleAPI}
	list := []orgs.Organisation{
		{ID: "monzo-bank", Endpoints: []orgs.Endpoint{{Host: "monzo.com", Role: result.RoleWebsite}, api},
			MailDomains: []orgs.Domain{{Domain: "monzo.com"}, {Domain: "other.test"}}},
		{ID: "food-standards-agency", Endpoints: []orgs.Endpoint{{Host: "api.ratings.food.gov.uk", Role: result.RoleAPI}}},
		{ID: "another-bank", Endpoints: []orgs.Endpoint{api}},
	}
	// With no DNS answers, each attempted web host and mail domain still
	// produces a record, without opening any connections.
	s := Scanner{Resolver: fakeResolver{}}
	_, records := s.Run(t.Context(), list, "test")
	var got []string
	for _, r := range records {
		got = append(got, fmt.Sprintf("%s %s %v", r.Role, r.Host+r.MailFor, r.OrgIDs))
	}
	want := []string{"api openbanking.monzo.com [another-bank]", "mail other.test [monzo-bank]", "website monzo.com [monzo-bank]"}
	if !slices.Equal(got, want) {
		t.Fatalf("scan inventory = %v, want %v", got, want)
	}
	if len(list[0].Endpoints) != 2 || list[0].MailDomains[0].Domain != "monzo.com" {
		t.Fatal("scan changed the register")
	}
}
