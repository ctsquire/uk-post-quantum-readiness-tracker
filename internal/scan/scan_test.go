package scan

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/testpki"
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
				defer func() { _ = c.Close() }()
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
				if !smtp {
					buf := make([]byte, 4096)
					_, _ = tc.Read(buf)
					_, _ = fmt.Fprint(tc, "HTTP/1.1 200 OK\r\nServer: cloudflare\r\nCF-Ray: abc\r\nSet-Cookie: secret=1\r\nContent-Length: 2\r\nConnection: close\r\n\r\nok")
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
		"192.0.2.1:443":  webPQ,      // www: Cloudflare-fronted, PQ
		"192.0.2.2:443":  webClassic, // login: own server, classical
		"192.0.2.3:25":   mail,       // mx: PQ
		"port25.test:25": mail,
	}}
	res := fakeResolver{
		hosts: map[string]string{"www.org.test": "192.0.2.1", "login.org.test": "192.0.2.2", "mx.org.test": "192.0.2.3"},
		asn: map[string]string{
			"1.2.0.192.origin.asn.cymru.com": "13335 | 192.0.2.0/24 | GB | ripencc |",
			"2.2.0.192.origin.asn.cymru.com": "64500 | 192.0.2.0/24 | GB | ripencc |",
			"3.2.0.192.origin.asn.cymru.com": "64500 | 192.0.2.0/24 | GB | ripencc |",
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
	if www.HTTP == nil || www.HTTP.Headers["cf-ray"] != "abc" {
		t.Fatalf("http: %+v", www.HTTP)
	}
	if _, leaked := www.HTTP.Headers["set-cookie"]; leaked {
		t.Fatal("cookies must never be stored")
	}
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
		hosts: map[string]string{"mx.org.test": "192.0.2.3"},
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
