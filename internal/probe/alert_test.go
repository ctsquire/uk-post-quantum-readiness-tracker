package probe

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/testpki"
)

func probeByName(t *testing.T, out Output, name string) result.Probe {
	t.Helper()
	for _, p := range out.Probes {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("no %s probe in output", name)
	return result.Probe{}
}

// A modern server that has switched TLS 1.0 and 1.1 off says so with the
// protocol_version alert. The raw record must keep that name.
func TestRetiredProbesRecordProtocolVersionAlert(t *testing.T) {
	c, pool := testpki.Cert(t, "ecdsa", testHost)
	cfg := &tls.Config{Certificates: []tls.Certificate{c}, ClientCAs: pool, MinVersion: tls.VersionTLS12}
	ip, port := tlsServer(t, cfg)
	out := newProber(t, cfg).Run(context.Background(), Target{Host: testHost, IP: ip, Port: port}, WebSpecs(), nil)

	for _, name := range []string{result.ProbeTLS10, result.ProbeTLS11} {
		p := probeByName(t, out, name)
		if p.Outcome != result.OutcomeRejected || p.Alert != "protocol_version" {
			t.Errorf("%s: outcome %s, alert %q (%s); want rejected with protocol_version", name, p.Outcome, p.Alert, p.Error)
		}
	}
	if p := probeByName(t, out, result.ProbeBaseline); p.Outcome != result.OutcomeAccepted || p.Alert != "" {
		t.Errorf("baseline: outcome %s, alert %q; want accepted with no alert", p.Outcome, p.Alert)
	}
}

// legacyOnlyWithUnofferedOptions is a real server that still accepts TLS 1.0,
// but only with options our TLS 1.0 probe does not offer.
//
// The case the issue worries about is a server that accepts TLS 1.0 only with
// a cipher suite Go cannot offer (such as the DHE family). Go's own server
// cannot be set up with such a suite, because Go has never implemented them.
// So we build the same situation another way: this server only allows
// ECDHE suites on the P-521 curve, and our TLS 1.0 probe offers only X25519,
// P-256 and P-384. To our probe it looks exactly like the DHE-only case: the
// server refuses with handshake_failure ("nothing in common"), not
// protocol_version, even though TLS 1.0 is switched on.
func legacyOnlyWithUnofferedOptions(t *testing.T) *tls.Config {
	t.Helper()
	c, pool := testpki.Cert(t, "rsa", testHost)
	return &tls.Config{ //nolint:gosec // deliberately old: the test needs a server that still accepts TLS 1.0
		Certificates: []tls.Certificate{c}, ClientCAs: pool,
		MinVersion: tls.VersionTLS10, MaxVersion: tls.VersionTLS12,
		CipherSuites: []uint16{
			tls.TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA, tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
		},
		CurvePreferences: []tls.CurveID{tls.CurveP521},
	}
}

func TestRetiredProbeRecordsHandshakeFailureFromServerThatStillAcceptsTLS10(t *testing.T) {
	cfg := legacyOnlyWithUnofferedOptions(t)
	ip, port := tlsServer(t, cfg)

	// First show the server really does accept TLS 1.0, to a client that
	// offers what it wants.
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 3 * time.Second}, "tcp",
		net.JoinHostPort(ip, strconv.Itoa(port)),
		&tls.Config{ //nolint:gosec // deliberately old, to prove the server accepts TLS 1.0
			ServerName: testHost, RootCAs: cfg.ClientCAs,
			MinVersion: tls.VersionTLS10, MaxVersion: tls.VersionTLS10,
			CurvePreferences: []tls.CurveID{tls.CurveP521},
		})
	if err != nil {
		t.Fatalf("server should accept TLS 1.0 with P-521: %v", err)
	}
	if v := conn.ConnectionState().Version; v != tls.VersionTLS10 {
		t.Fatalf("negotiated %s, want TLS 1.0", tls.VersionName(v))
	}
	_ = conn.Close()

	// Now our probes: refused, with handshake_failure recorded.
	out := newProber(t, cfg).Run(context.Background(), Target{Host: testHost, IP: ip, Port: port}, WebSpecs(), nil)
	for _, name := range []string{result.ProbeTLS10, result.ProbeTLS11} {
		p := probeByName(t, out, name)
		if p.Outcome != result.OutcomeRejected || p.Alert != "handshake_failure" {
			t.Errorf("%s: outcome %s, alert %q (%s); want rejected with handshake_failure", name, p.Outcome, p.Alert, p.Error)
		}
	}
	// The browser-like probe still works (it offers P-521), so the server is
	// reachable and the refusal above is about our narrower offer.
	if p := probeByName(t, out, result.ProbeBaseline); p.Outcome != result.OutcomeAccepted {
		t.Errorf("baseline: %s (%s), want accepted", p.Outcome, p.Error)
	}
}

// A server that is not speaking TLS, or hangs up, sent no alert.
func TestNoAlertWhenServerHangsUp(t *testing.T) {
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
			buf := make([]byte, 512)
			_, _ = c.Read(buf)
			_ = c.Close()
		}
	}()
	ip, port := split(t, ln.Addr().String())
	p := &Prober{Dialer: &net.Dialer{}, Timeout: 2 * time.Second}
	out := p.Run(context.Background(), Target{Host: testHost, IP: ip, Port: port}, []Spec{legacySpec(result.ProbeTLS10, tls.VersionTLS10)}, nil)
	if pr := out.Probes[0]; pr.Outcome != result.OutcomeClosed || pr.Alert != "" {
		t.Fatalf("outcome %s, alert %q; want closed with no alert", pr.Outcome, pr.Alert)
	}
}

func TestRemoteAlert(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"nil", nil, ""},
		{"protocol_version", &net.OpError{Op: "remote error", Err: tls.AlertError(70)}, "protocol_version"},
		{"handshake_failure, wrapped", fmt.Errorf("handshake: %w", &net.OpError{Op: "remote error", Err: tls.AlertError(40)}), "handshake_failure"},
		{"unassigned number", &net.OpError{Op: "remote error", Err: tls.AlertError(200)}, "unassigned_200"},
		{"our own alert is not the server's", &net.OpError{Op: "local error", Err: tls.AlertError(40)}, ""},
		{"remote error that is not an alert", &net.OpError{Op: "remote error", Err: io.EOF}, ""},
		{"plain error", errors.New("tls: server selected unsupported protocol version 303"), ""},
	}
	for _, c := range cases {
		if got := RemoteAlert(c.err); got != c.want {
			t.Errorf("%s: RemoteAlert = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestAlertNames(t *testing.T) {
	// Check the numbers assess relies on against Go's own wording for the
	// same alert, so a typo in our table can't silently change a result.
	for code, want := range map[uint8]struct{ name, goText string }{
		70: {"protocol_version", "tls: protocol version not supported"},
		40: {"handshake_failure", "tls: handshake failure"},
		71: {"insufficient_security", "tls: insufficient security level"},
	} {
		if got := AlertName(code); got != want.name {
			t.Errorf("AlertName(%d) = %q, want %q", code, got, want.name)
		}
		if got := tls.AlertError(code).Error(); got != want.goText {
			t.Errorf("Go's text for alert %d = %q, want %q", code, got, want.goText)
		}
	}
	if len(alertNames) != 35 {
		t.Errorf("alert table has %d entries; the IANA registry lists 35 assigned alerts", len(alertNames))
	}
}
