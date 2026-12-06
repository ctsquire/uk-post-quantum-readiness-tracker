package assess

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/diagnostic"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/probe"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/testpki"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

// legacyRec is a reachable modern web endpoint whose tls10 and tls11 probes
// are given.
func legacyRec(t10, t11 result.Probe) result.Record {
	t10.Name, t11.Name = result.ProbeTLS10, result.ProbeTLS11
	return result.Record{
		Schema: result.SchemaVersion, Host: "www.org.test", Role: result.RoleWebsite, OrgIDs: []string{"org"},
		Probes: []result.Probe{
			{Name: result.ProbeBaseline, Outcome: acc, Version: "TLS 1.3"},
			{Name: result.ProbePQOnly, Outcome: acc},
			{Name: result.ProbeTLS13Classic, Outcome: acc},
			t10, t11,
		},
	}
}

func hasUnknown(e Endpoint, substr string) bool {
	for _, u := range e.Unknowns {
		if strings.Contains(u, substr) {
			return true
		}
	}
	return false
}

func TestOrgLegacyTLSUsesWebObservations(t *testing.T) {
	website := func(tls10 o) result.Record {
		return web("www.org.test", result.RoleWebsite, acc, acc, acc, tls10, rej, "own")
	}
	login := web("login.org.test", result.RoleLogin, acc, acc, acc, rej, rej, "own")
	mail := mailRec("mx.org.test", true, acc, acc)
	for _, tc := range []struct {
		name    string
		records []result.Record
		want    tri.State
	}{
		{"no records", nil, tri.Unknown},
		{"only mail measured", []result.Record{mail}, tri.Unknown},
		{"one web host accepts", []result.Record{website(acc), login}, tri.Yes},
		{"all web hosts refuse", []result.Record{website(rej), login}, tri.No},
		{"one web result inconclusive", []result.Record{website(er), login}, tri.Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ForOrg(org(true), tc.records).Coverage.AnyLegacyTLS
			if got != tc.want {
				t.Errorf("any_legacy_tls = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestRetiredVersionRefusals(t *testing.T) {
	pv := result.Probe{Outcome: rej, Alert: "protocol_version", Error: "remote error: tls: protocol version not supported"}
	hf := result.Probe{Outcome: rej, Alert: "handshake_failure", Error: "remote error: tls: handshake failure"}
	cases := []struct {
		name       string
		t10, t11   result.Probe
		want       tri.State
		wantReason string // substring of an Unknowns entry, if any
	}{
		{"protocol_version on both is a definite no", pv, pv, tri.No, ""},
		{"handshake_failure to TLS 1.0 is unknown", hf, pv, tri.Unknown, "tls10: refused with the handshake_failure alert"},
		{"handshake_failure to TLS 1.1 is unknown", pv, hf, tri.Unknown, "tls11: refused with the handshake_failure alert"},
		{"other alerts are unknown too", result.Probe{Outcome: rej, Alert: "insufficient_security"}, pv, tri.Unknown,
			"insufficient_security alert, not protocol_version"},
		{"server answering with another version is a definite no",
			result.Probe{Outcome: rej, Error: "tls: server selected unsupported protocol version 303"}, pv, tri.No, ""},
		{"refusal with no alert recorded (schema 1) is unknown",
			result.Probe{Outcome: rej, Error: "remote error: tls: protocol version not supported"}, pv, tri.Unknown,
			"no alert name was recorded"},
		{"accepting TLS 1.1 is yes, whatever TLS 1.0 said", hf, result.Probe{Outcome: acc, Version: "TLS 1.1"}, tri.Yes, ""},
		{"hang-up after a working baseline is unknown",
			result.Probe{Outcome: cls}, result.Probe{Outcome: cls}, tri.Unknown, "tls10: connection closed without an explanation"},
		{"accepted version wins over a hang-up", result.Probe{Outcome: cls}, result.Probe{Outcome: acc}, tri.Yes, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := ForEndpoint(legacyRec(c.t10, c.t11))
			if e.Legacy != c.want {
				t.Fatalf("legacy = %s, want %s (unknowns %v)", e.Legacy, c.want, e.Unknowns)
			}
			if c.wantReason != "" && !hasUnknown(e, c.wantReason) {
				t.Errorf("unknowns %v should explain %q", e.Unknowns, c.wantReason)
			}
			if c.wantReason == "" && hasUnknown(e, "tls1") {
				t.Errorf("no retired-version reason expected, got %v", e.Unknowns)
			}
		})
	}
}

// A real TCP server reads each ClientHello and closes without replying. This
// simulates a hang-up; it does not claim why a production server closed.
func TestRetiredHangupAgainstLocalServer(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var handlers sync.WaitGroup
	go func() {
		defer close(done)
		defer handlers.Wait()
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			handlers.Add(1)
			go func() {
				defer handlers.Done()
				_ = c.SetDeadline(time.Now().Add(3 * time.Second))
				var header [5]byte
				if _, err := io.ReadFull(c, header[:]); err == nil {
					_, _ = io.CopyN(io.Discard, c, int64(binary.BigEndian.Uint16(header[3:])))
				}
				// Send FIN, then drain any remaining client bytes before closing;
				// closing a socket with unread data can produce a TCP reset.
				_ = c.(*net.TCPConn).CloseWrite()
				_, _ = io.Copy(io.Discard, c)
				_ = c.Close()
			}()
		}
	}()
	t.Cleanup(func() { _ = ln.Close(); <-done })
	ip, portText, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	var specs []probe.Spec
	for _, s := range probe.WebSpecs() {
		if s.Name == result.ProbeTLS10 || s.Name == result.ProbeTLS11 {
			specs = append(specs, s)
		}
	}
	if len(specs) != 2 {
		t.Fatalf("got %d retired specs, want 2", len(specs))
	}
	p := &probe.Prober{Dialer: &net.Dialer{}, Timeout: 3 * time.Second, Sleep: func(ctx context.Context, _ time.Duration) error { return ctx.Err() }}
	out := p.Run(context.Background(), probe.Target{Host: "www.org.test", IP: ip, Port: port}, specs, nil)
	for _, got := range out.Probes {
		// Windows can report a TCP reset or timeout even when the server sends
		// FIN. Both are errors and must remain unknown. Linux CI requires EOF.
		if runtime.GOOS == "windows" && got.Outcome == result.OutcomeError &&
			(got.Error == diagnostic.Reset || got.Error == diagnostic.Timeout) {
			for _, baselineOK := range []bool{false, true} {
				if state, _ := retired(&got, baselineOK); state != tri.Unknown {
					t.Errorf("%s reset with baseline=%v: got %s, want unknown", got.Name, baselineOK, state)
				}
			}
			continue
		}
		if got.Outcome != result.OutcomeClosed {
			t.Fatalf("%s: got %s (%s), want closed", got.Name, got.Outcome, got.Error)
		}
		for _, baselineOK := range []bool{false, true} {
			state, reason := retired(&got, baselineOK)
			if state != tri.Unknown || !strings.Contains(reason, "connection closed without an explanation") {
				t.Errorf("%s baseline=%v: got %s, %q", got.Name, baselineOK, state, reason)
			}
		}
	}
}

// An ambiguous retired-version refusal must never count as "not ready": the
// level is withheld (unknown), not lowered.
func TestHandshakeFailureWithholdsLevelInsteadOfPassing(t *testing.T) {
	hf := result.Probe{Outcome: rej, Alert: "handshake_failure"}
	pv := result.Probe{Outcome: rej, Alert: "protocol_version"}
	login := func(r result.Record) result.Record { r.Host, r.Role = "login.org.test", result.RoleLogin; return r }

	ok := ForOrg(org(false), []result.Record{legacyRec(pv, pv), login(legacyRec(pv, pv))})
	if ok.Level == nil || *ok.Level < 1 {
		t.Fatalf("with protocol_version everywhere, level should be at least 1: %+v", ok)
	}
	amb := ForOrg(org(false), []result.Record{legacyRec(hf, pv), login(legacyRec(pv, pv))})
	if amb.Level != nil {
		t.Fatalf("with handshake_failure to TLS 1.0, level 1 can't be confirmed, so no level; got %d", *amb.Level)
	}
	if amb.Coverage.AnyLegacyTLS != tri.Unknown {
		t.Fatalf("any retired TLS = %s, want unknown", amb.Coverage.AnyLegacyTLS)
	}
}

func TestHangupWithholdsLevelInsteadOfPassing(t *testing.T) {
	pv := result.Probe{Outcome: rej, Alert: "protocol_version"}
	closed := result.Probe{Outcome: cls}
	login := legacyRec(pv, pv)
	login.Host, login.Role = "login.org.test", result.RoleLogin
	got := ForOrg(org(false), []result.Record{legacyRec(closed, pv), login})
	if got.Level != nil || got.Coverage.AnyLegacyTLS != tri.Unknown {
		t.Fatalf("hang-up should withhold level 1 and leave retired TLS unknown: %+v", got)
	}
}

// A raw line exactly as schema 1 wrote it (no "alert" field) still reads and
// assesses: the retired-version answer becomes unknown, not no.
func TestSchema1RecordAssessesRetiredVersionsAsUnknown(t *testing.T) {
	line := `{"schema":1,"run_id":"2026-12-01T030000Z","org_ids":["org"],"host":"www.org.test","port":443,"role":"website",` +
		`"started_at":"2026-12-01T03:00:00Z","dns":{"addresses":["192.0.2.1"],"probed_ip":"192.0.2.1"},` +
		`"probes":[{"name":"baseline","outcome":"accepted","version":"TLS 1.3","attempts":1,"duration_ms":20},` +
		`{"name":"pq_only","outcome":"accepted","version":"TLS 1.3","attempts":1,"duration_ms":20},` +
		`{"name":"tls13_classical","outcome":"accepted","version":"TLS 1.3","attempts":1,"duration_ms":20},` +
		`{"name":"tls11","outcome":"rejected","error":"remote error: tls: protocol version not supported","attempts":1,"duration_ms":5},` +
		`{"name":"tls10","outcome":"rejected","error":"remote error: tls: protocol version not supported","attempts":1,"duration_ms":5}]}`
	dec := json.NewDecoder(strings.NewReader(line))
	dec.DisallowUnknownFields()
	var r result.Record
	if err := dec.Decode(&r); err != nil {
		t.Fatal(err)
	}
	e := ForEndpoint(r)
	if e.Legacy != tri.Unknown || !hasUnknown(e, "no alert name was recorded") {
		t.Fatalf("legacy = %s, unknowns %v; want unknown with a reason", e.Legacy, e.Unknowns)
	}
	if e.PQ != tri.Yes || e.TLS13 != tri.Yes {
		t.Fatalf("other fields should be unaffected: pq %s, tls13 %s", e.PQ, e.TLS13)
	}
}

// End to end against real local servers: probe, then assess.
func TestRetiredVersionAgainstRealServers(t *testing.T) {
	ecCert, ecPool := testpki.Cert(t, "ecdsa", "www.org.test")
	rsaCert, rsaPool := testpki.Cert(t, "rsa", "www.org.test")
	cases := []struct {
		name string
		cfg  *tls.Config
		want tri.State
	}{
		{"modern server: protocol_version, so a definite no",
			&tls.Config{Certificates: []tls.Certificate{ecCert}, ClientCAs: ecPool, MinVersion: tls.VersionTLS12}, tri.No},
		// This server does accept TLS 1.0, but only on the P-521 curve,
		// which our TLS 1.0 probe doesn't offer. It stands in for a server
		// that accepts TLS 1.0 only with a cipher suite Go can't offer (Go's
		// server can't be given such a suite). It refuses with
		// handshake_failure, and the answer must be unknown, not no.
		{"TLS 1.0 server our probe can't satisfy: handshake_failure, so unknown",
			&tls.Config{ //nolint:gosec // deliberately old
				Certificates: []tls.Certificate{rsaCert}, ClientCAs: rsaPool,
				MinVersion: tls.VersionTLS10, MaxVersion: tls.VersionTLS12,
				CipherSuites:     []uint16{tls.TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA, tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256},
				CurvePreferences: []tls.CurveID{tls.CurveP521},
			}, tri.Unknown},
		{"TLS 1.0 server our probe can satisfy: yes",
			&tls.Config{ //nolint:gosec // deliberately old
				Certificates: []tls.Certificate{rsaCert}, ClientCAs: rsaPool,
				MinVersion: tls.VersionTLS10, MaxVersion: tls.VersionTLS12,
			}, tri.Yes},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ip, port := serve(t, c.cfg)
			p := &probe.Prober{Dialer: &net.Dialer{}, Timeout: 3 * time.Second, Roots: c.cfg.ClientCAs,
				Sleep: func(ctx context.Context, _ time.Duration) error { return ctx.Err() }}
			out := p.Run(context.Background(), probe.Target{Host: "www.org.test", IP: ip, Port: port}, probe.WebSpecs(), nil)
			r := result.Record{Schema: result.SchemaVersion, Host: "www.org.test", Role: result.RoleWebsite,
				OrgIDs: []string{"org"}, Probes: out.Probes, Certs: out.Certs, Verify: out.Verify}
			e := ForEndpoint(r)
			if e.Reachable != tri.Yes {
				t.Fatalf("reachable = %s; probes %+v", e.Reachable, out.Probes)
			}
			if e.Legacy != c.want {
				t.Fatalf("legacy = %s, want %s; probes %+v", e.Legacy, c.want, out.Probes)
			}
			if c.want == tri.Unknown && !hasUnknown(e, "handshake_failure") {
				t.Errorf("unknowns %v should name the handshake_failure alert", e.Unknowns)
			}
		})
	}
}

// serve runs a TLS server that completes (or refuses) handshakes.
func serve(t *testing.T, cfg *tls.Config) (string, int) {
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
				_ = tls.Server(c, cfg).Handshake()
				// Let the client read the TLS alert before closing the socket.
				_, _ = io.Copy(io.Discard, c)
			}(c)
		}
	}()
	h, p, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	n, err := strconv.Atoi(p)
	if err != nil {
		t.Fatal(err)
	}
	return h, n
}
