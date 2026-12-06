package probe

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/testpki"
)

const testHost = "test.example"

// tlsServer starts a TLS server with cfg that completes handshakes and
// then closes. It returns host and port.
func tlsServer(t *testing.T, cfg *tls.Config) (string, int) {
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
				tc := tls.Server(c, cfg)
				_ = tc.Handshake()
				// Keep the socket open until the client has read the handshake or alert.
				_, _ = io.Copy(io.Discard, c)
			}(c)
		}
	}()
	return split(t, ln.Addr().String())
}

func split(t *testing.T, addr string) (string, int) {
	t.Helper()
	h, p, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	n, err := strconv.Atoi(p)
	if err != nil {
		t.Fatal(err)
	}
	return h, n
}

func newProber(t *testing.T, cfg *tls.Config) *Prober {
	t.Helper()
	return &Prober{
		Dialer: &net.Dialer{}, Timeout: 3 * time.Second, Retries: 0,
		Roots: cfg.ClientCAs, // set by callers to the trusting pool
		Sleep: func(ctx context.Context, _ time.Duration) error { return ctx.Err() },
	}
}

func outcomes(out Output) map[string]result.Outcome {
	m := map[string]result.Outcome{}
	for _, p := range out.Probes {
		m[p.Name] = p.Outcome
	}
	return m
}

func TestWebProbesAgainstConfiguredServers(t *testing.T) {
	ecCert, ecPool := testpki.Cert(t, "ecdsa", testHost)
	rsaCert, rsaPool := testpki.Cert(t, "rsa", testHost)

	cases := []struct {
		name string
		cfg  *tls.Config
		want map[string]result.Outcome
	}{
		{
			name: "modern server with post-quantum (Go default)",
			cfg:  &tls.Config{Certificates: []tls.Certificate{ecCert}, MinVersion: tls.VersionTLS12, ClientCAs: ecPool},
			want: map[string]result.Outcome{
				result.ProbeBaseline: result.OutcomeAccepted, result.ProbePQOnly: result.OutcomeAccepted,
				result.ProbeTLS13Classic: result.OutcomeAccepted, result.ProbeTLS12FS: result.OutcomeAccepted,
				result.ProbeTLS11: result.OutcomeRejected, result.ProbeTLS10: result.OutcomeRejected,
			},
		},
		{
			name: "modern server, classical key exchange only",
			cfg: &tls.Config{Certificates: []tls.Certificate{ecCert}, MinVersion: tls.VersionTLS12, ClientCAs: ecPool,
				CurvePreferences: []tls.CurveID{tls.X25519, tls.CurveP256}},
			want: map[string]result.Outcome{
				result.ProbeBaseline: result.OutcomeAccepted, result.ProbePQOnly: result.OutcomeRejected,
				result.ProbeTLS13Classic: result.OutcomeAccepted,
			},
		},
		{
			name: "TLS 1.2 only server",
			cfg: &tls.Config{Certificates: []tls.Certificate{ecCert}, MinVersion: tls.VersionTLS12, MaxVersion: tls.VersionTLS12,
				ClientCAs: ecPool},
			want: map[string]result.Outcome{
				result.ProbeBaseline: result.OutcomeAccepted, result.ProbePQOnly: result.OutcomeRejected,
				result.ProbeTLS13Classic: result.OutcomeRejected, result.ProbeTLS12FS: result.OutcomeAccepted,
			},
		},
		{
			name: "legacy server accepting TLS 1.0 and RSA key exchange",
			cfg: &tls.Config{Certificates: []tls.Certificate{rsaCert}, MinVersion: tls.VersionTLS10, MaxVersion: tls.VersionTLS12,
				ClientCAs: rsaPool,
				CipherSuites: []uint16{
					tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256, tls.TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA,
					tls.TLS_RSA_WITH_AES_128_GCM_SHA256, tls.TLS_RSA_WITH_AES_128_CBC_SHA,
				}},
			want: map[string]result.Outcome{
				result.ProbeBaseline: result.OutcomeAccepted, result.ProbePQOnly: result.OutcomeRejected,
				result.ProbeTLS12NoFS: result.OutcomeAccepted, result.ProbeTLS11: result.OutcomeAccepted,
				result.ProbeTLS10: result.OutcomeAccepted,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ip, port := tlsServer(t, tc.cfg)
			p := newProber(t, tc.cfg)
			out := p.Run(context.Background(), Target{Host: testHost, IP: ip, Port: port}, WebSpecs(), nil)
			got := outcomes(out)
			for name, want := range tc.want {
				if got[name] != want {
					t.Errorf("%s: got %s, want %s (%s)", name, got[name], want, errOf(out, name))
				}
			}
			if len(out.Certs) == 0 {
				t.Fatal("no certificate captured")
			}
			if out.Verify == nil || !out.Verify.Valid {
				t.Errorf("certificate should verify against the test root: %+v", out.Verify)
			}
		})
	}
}

func errOf(out Output, name string) string {
	for _, p := range out.Probes {
		if p.Name == name {
			return p.Error
		}
	}
	return ""
}

func TestBaselineReportsTLS13(t *testing.T) {
	c, pool := testpki.Cert(t, "ecdsa", testHost)
	cfg := &tls.Config{Certificates: []tls.Certificate{c}, ClientCAs: pool, MinVersion: tls.VersionTLS12}
	ip, port := tlsServer(t, cfg)
	out := newProber(t, cfg).Run(context.Background(), Target{Host: testHost, IP: ip, Port: port}, MailSpecs()[:1], nil)
	if out.Probes[0].Version != "TLS 1.3" {
		t.Fatalf("version = %q", out.Probes[0].Version)
	}
	if out.Certs[0].KeyAlgorithm != "ECDSA" || out.Certs[0].Curve != "P-256" {
		t.Fatalf("cert = %+v", out.Certs[0])
	}
}

func TestUnreachableIsErrorNotRejected(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ip, port := split(t, ln.Addr().String())
	_ = ln.Close() // nothing listening now
	p := &Prober{Dialer: &net.Dialer{}, Timeout: time.Second, Retries: 1,
		Sleep: func(context.Context, time.Duration) error { return nil }}
	out := p.Run(context.Background(), Target{Host: testHost, IP: ip, Port: port}, WebSpecs(), nil)
	for _, pr := range out.Probes {
		if pr.Outcome != result.OutcomeError {
			t.Errorf("%s: got %s, want error", pr.Name, pr.Outcome)
		}
		if pr.Attempts != 2 {
			t.Errorf("%s: attempts = %d, want 2 (one retry)", pr.Name, pr.Attempts)
		}
	}
}

type hangUpDialer struct{}

func (hangUpDialer) DialContext(context.Context, string, string) (net.Conn, error) {
	client, server := net.Pipe()
	go func() {
		defer func() { _ = server.Close() }()
		// Read the ClientHello's TLS record and close the pipe without
		// a reply. The client sees EOF without an OS-dependent TCP reset.
		var header [5]byte
		if _, err := io.ReadFull(server, header[:]); err == nil {
			_, _ = io.CopyN(io.Discard, server, int64(binary.BigEndian.Uint16(header[3:])))
		}
	}()
	return client, nil
}

func TestServerThatHangsUpIsClosed(t *testing.T) {
	p := &Prober{Dialer: hangUpDialer{}, Timeout: 2 * time.Second}
	out := p.Run(context.Background(), Target{Host: testHost}, MailSpecs()[:2], nil)
	for _, pr := range out.Probes {
		if pr.Outcome != result.OutcomeClosed {
			t.Errorf("%s: got %s (%s), want closed", pr.Name, pr.Outcome, pr.Error)
		}
	}
}

func TestTimeoutIsError(t *testing.T) {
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
			defer func() { _ = c.Close() }() // never answer
		}
	}()
	ip, port := split(t, ln.Addr().String())
	p := &Prober{Dialer: &net.Dialer{}, Timeout: 300 * time.Millisecond}
	out := p.Run(context.Background(), Target{Host: testHost, IP: ip, Port: port}, MailSpecs()[:1], nil)
	if out.Probes[0].Outcome != result.OutcomeError {
		t.Fatalf("got %s, want error", out.Probes[0].Outcome)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		err  error
		want result.Outcome
	}{
		{nil, result.OutcomeAccepted},
		{&net.OpError{Op: "remote error", Err: tls.AlertError(40)}, result.OutcomeRejected},
		{errors.New("tls: server selected unsupported protocol version 303"), result.OutcomeRejected},
		{io.EOF, result.OutcomeClosed},
		{fmt.Errorf("read: %w", io.ErrUnexpectedEOF), result.OutcomeClosed},
		{fmt.Errorf("read: %w", syscall.ECONNRESET), result.OutcomeError},
		{errors.New("read: connection reset by peer"), result.OutcomeError},
		{errDial{errors.New("connection refused")}, result.OutcomeError},
		{errPreamble{io.EOF}, result.OutcomeError}, // EOF before TLS is never a TLS refusal
		{context.DeadlineExceeded, result.OutcomeError},
		{errors.New("something odd"), result.OutcomeError},
	}
	for _, c := range cases {
		if got, _ := Classify(c.err); got != c.want {
			t.Errorf("Classify(%v) = %s, want %s", c.err, got, c.want)
		}
	}
}

// smtpServer speaks just enough SMTP to reach STARTTLS.
func smtpServer(t *testing.T, cfg *tls.Config, ehloReply string) (string, int) {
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
				r := bufio.NewReader(c)
				_, _ = fmt.Fprint(c, "220-mx.test ESMTP\r\n220 ready\r\n")
				line, _ := r.ReadString('\n')
				if !strings.HasPrefix(line, "EHLO ") {
					return
				}
				_, _ = fmt.Fprint(c, ehloReply)
				if line, _ = r.ReadString('\n'); strings.TrimSpace(line) != "STARTTLS" {
					return
				}
				_, _ = fmt.Fprint(c, "220 go ahead\r\n")
				_ = tls.Server(c, cfg).Handshake()
				// Let the client consume the handshake or alert and close first.
				// Closing the socket immediately can reset the peer on Windows.
				_, _ = io.Copy(io.Discard, c)
			}(c)
		}
	}()
	return split(t, ln.Addr().String())
}

func TestSMTPSTARTTLS(t *testing.T) {
	c, pool := testpki.Cert(t, "ecdsa", "mx.test")
	cfg := &tls.Config{Certificates: []tls.Certificate{c}, MinVersion: tls.VersionTLS12,
		CurvePreferences: []tls.CurveID{tls.X25519}}
	ip, port := smtpServer(t, cfg, "250-mx.test\r\n250-SIZE 1000\r\n250 STARTTLS\r\n")
	info := &result.SMTP{}
	p := &Prober{Dialer: &net.Dialer{}, Timeout: 3 * time.Second, Roots: pool}
	out := p.Run(context.Background(), Target{Host: "mx.test", IP: ip, Port: port}, MailSpecs(), SMTPPreamble("probe.test", info))
	got := outcomes(out)
	if got[result.ProbeBaseline] != result.OutcomeAccepted || got[result.ProbePQOnly] != result.OutcomeRejected {
		t.Fatalf("outcomes = %v", got)
	}
	if !info.STARTTLSOffered || info.Banner != "mx.test ESMTP" {
		t.Fatalf("smtp info = %+v", info)
	}
}

func TestSMTPWithoutSTARTTLS(t *testing.T) {
	c, _ := testpki.Cert(t, "ecdsa", "mx.test")
	ip, port := smtpServer(t, &tls.Config{Certificates: []tls.Certificate{c}, MinVersion: tls.VersionTLS12}, "250-mx.test\r\n250 SIZE 1000\r\n")
	info := &result.SMTP{}
	p := &Prober{Dialer: &net.Dialer{}, Timeout: 3 * time.Second}
	out := p.Run(context.Background(), Target{Host: "mx.test", IP: ip, Port: port}, MailSpecs()[:1], SMTPPreamble("probe.test", info))
	if out.Probes[0].Outcome != result.OutcomeError {
		t.Fatalf("got %s", out.Probes[0].Outcome)
	}
	if info.STARTTLSOffered || info.Banner == "" || info.Error != "" {
		t.Fatalf("smtp info = %+v", info)
	}
}

func TestSMTPReplyBudgets(t *testing.T) {
	cert, roots := testpki.Cert(t, "ecdsa", "mx.test")
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	// Count the code, separator and CRLF in every line. Leave room at
	// the end for a shorter continuation and the final STARTTLS offer.
	line := "250-" + strings.Repeat("x", maxSMTPLineBytes-6) + "\r\n"
	prefix := strings.Repeat(line, maxSMTPReplyBytes/maxSMTPLineBytes-1)
	last := "250 STARTTLS\r\n"
	fill := strings.Repeat("y", maxSMTPReplyBytes-len(prefix)-6-len(last))
	for _, tc := range []struct {
		name, reply, wantError string
	}{
		{"exact limits", prefix + "250-" + fill + "\r\n" + last, ""},
		{"one byte over line limit", "250-" + strings.Repeat("x", maxSMTPLineBytes-5) + "\r\n", "SMTP reply line exceeds 512 bytes"},
		{"unterminated line", strings.Repeat("x", maxSMTPLineBytes), "SMTP reply line exceeds 512 bytes"},
		{"one byte over reply limit", prefix + "250-" + fill + "y\r\n" + last, "SMTP reply exceeds 16 KiB"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ip, port := smtpServer(t, cfg, tc.reply)
			info := &result.SMTP{}
			p := &Prober{Dialer: &net.Dialer{}, Timeout: 3 * time.Second, Roots: roots}
			out := p.Run(context.Background(), Target{Host: "mx.test", IP: ip, Port: port}, MailSpecs()[:1], SMTPPreamble("probe.test", info))
			want := result.OutcomeAccepted
			if tc.wantError != "" {
				want = result.OutcomeError
			}
			if info.Error != tc.wantError || info.STARTTLSOffered != (tc.wantError == "") || out.Probes[0].Outcome != want || out.Probes[0].Error != tc.wantError {
				t.Fatalf("SMTP = %+v, probe = %+v", info, out.Probes[0])
			}
		})
	}
}

func TestPort25Open(t *testing.T) {
	c, _ := testpki.Cert(t, "ecdsa", "mx.test")
	ip, port := smtpServer(t, &tls.Config{Certificates: []tls.Certificate{c}, MinVersion: tls.VersionTLS12}, "250 STARTTLS\r\n")
	res := Port25Open(context.Background(), &net.Dialer{}, net.JoinHostPort(ip, strconv.Itoa(port)), time.Second)
	if !res.Open {
		t.Fatalf("expected open: %+v", res)
	}
	res = Port25Open(context.Background(), &net.Dialer{}, "127.0.0.1:1", time.Second)
	if res.Open || res.Error == "" {
		t.Fatalf("expected closed: %+v", res)
	}
}
