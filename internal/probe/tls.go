// Package probe performs individual, polite network measurements.
//
// Every TLS probe is one ordinary handshake of the kind a browser or mail
// server makes every day. Nothing here sends malformed data or tries to
// exploit anything. Each probe offers a deliberately narrow set of options so
// that the server's answer tells us exactly one thing (for example "will you
// agree to a post-quantum key exchange if that is all I offer?").
package probe

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/diagnostic"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// Dialer opens TCP connections. *net.Dialer satisfies it; tests substitute
// their own.
type Dialer interface {
	DialContext(ctx context.Context, network, address string) (net.Conn, error)
}

// Preamble runs on a fresh TCP connection before the TLS handshake starts.
// SMTP uses it to send EHLO and STARTTLS. It returns an error if TLS cannot
// start; that error is reported as OutcomeError (unknown), never as a refusal.
type Preamble func(ctx context.Context, conn net.Conn) error

// Spec is one probe: a name and the client options it offers.
type Spec struct {
	Name   string
	Config func(serverName string) *tls.Config
}

// Target is where to connect. IP is dialled directly so every probe for one
// endpoint reaches the same address; Host is sent as the TLS server name.
type Target struct {
	Host string
	IP   string
	Port int
}

// Prober runs a list of Specs against a Target.
type Prober struct {
	Dialer     Dialer
	Timeout    time.Duration // per attempt, covering connect + preamble + handshake
	Retries    int           // extra attempts after an error or unexplained close
	RetryDelay time.Duration
	Gap        time.Duration // pause between connections to the same host
	Roots      *x509.CertPool
	ALPN       []string // offered on every probe; nil for SMTP
	Now        func() time.Time
	Sleep      func(ctx context.Context, d time.Duration) error
}

// Output is what a full set of probes found.
type Output struct {
	Probes []result.Probe
	Certs  []result.CertInfo
	Verify *result.CertVerify
}

// Run executes every spec in order against target. preamble may be nil.
func (p *Prober) Run(ctx context.Context, target Target, specs []Spec, preamble Preamble) Output {
	var out Output
	var chain [][]byte
	for i, spec := range specs {
		if i > 0 {
			if err := p.sleep(ctx, p.Gap); err != nil {
				out.Probes = append(out.Probes, result.Probe{Name: spec.Name, Outcome: result.OutcomeError, Error: diagnostic.FromError(err, diagnostic.Handshake)})
				continue
			}
		}
		pr, raw := p.runOne(ctx, target, spec, preamble)
		out.Probes = append(out.Probes, pr)
		if chain == nil && len(raw) > 0 {
			chain = raw
		}
	}
	if len(chain) > 0 {
		out.Certs = DescribeChain(chain)
		out.Verify = VerifyChain(chain, target.Host, p.Roots, p.now())
	}
	return out
}

func (p *Prober) runOne(ctx context.Context, target Target, spec Spec, preamble Preamble) (result.Probe, [][]byte) {
	pr := result.Probe{Name: spec.Name}
	var raw [][]byte
	start := p.now()
	for attempt := 0; attempt <= p.Retries; attempt++ {
		if attempt > 0 {
			if err := p.sleep(ctx, p.RetryDelay); err != nil {
				break
			}
		}
		pr.Attempts = attempt + 1
		var state *tls.ConnectionState
		var err error
		state, raw, err = p.handshake(ctx, target, spec, preamble)
		pr.Outcome, pr.Error = Classify(err)
		pr.Alert = RemoteAlert(err)
		if state != nil {
			pr.Version = tls.VersionName(state.Version)
			pr.CipherSuite = tls.CipherSuiteName(state.CipherSuite)
			pr.ALPN = state.NegotiatedProtocol
			if state.CurveID != 0 {
				pr.KeyExchange = state.CurveID.String()
			}
		}
		if pr.Outcome == result.OutcomeAccepted || pr.Outcome == result.OutcomeRejected {
			break
		}
	}
	pr.DurationMS = p.now().Sub(start).Milliseconds()
	return pr, raw
}

// errPreamble marks failures before TLS began, so they are never mistaken for
// a TLS refusal.
type errPreamble struct{ err error }

func (e errPreamble) Error() string { return "before TLS: " + e.err.Error() }
func (e errPreamble) Unwrap() error { return e.err }

type errDial struct{ err error }

func (e errDial) Error() string { return "connect: " + e.err.Error() }
func (e errDial) Unwrap() error { return e.err }

func (p *Prober) handshake(ctx context.Context, target Target, spec Spec, preamble Preamble) (*tls.ConnectionState, [][]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, p.Timeout)
	defer cancel()

	addr := net.JoinHostPort(target.IP, strconv.Itoa(target.Port))
	conn, err := p.Dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, nil, errDial{err}
	}
	defer func() { _ = conn.Close() }()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	if preamble != nil {
		if err := preamble(ctx, conn); err != nil {
			return nil, nil, errPreamble{err}
		}
	}

	cfg := spec.Config(target.Host)
	var captured [][]byte
	// We verify the chain ourselves afterwards and record the result
	// separately, so a bad certificate never hides the key-exchange result.
	cfg.InsecureSkipVerify = true //nolint:gosec // verification is done and recorded separately in VerifyChain
	cfg.VerifyPeerCertificate = func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
		captured = make([][]byte, len(rawCerts))
		copy(captured, rawCerts)
		return nil
	}
	if p.ALPN != nil {
		cfg.NextProtos = p.ALPN
	}
	tc := tls.Client(conn, cfg)
	if err := tc.HandshakeContext(ctx); err != nil {
		return nil, captured, err
	}
	st := tc.ConnectionState()
	return &st, captured, nil
}

// Classify turns a handshake error into an Outcome and a short message.
//
// The rule that matters most: only an explicit answer from the server counts
// as "rejected". Anything that might be our network, our firewall, or a
// passing glitch is "error" (unknown).
func Classify(err error) (result.Outcome, string) {
	if err == nil {
		return result.OutcomeAccepted, ""
	}
	msg := err.Error()

	var dErr errDial
	var pErr errPreamble
	if errors.As(err, &dErr) {
		return result.OutcomeError, diagnostic.FromError(err, diagnostic.Connect)
	}
	if errors.As(err, &pErr) {
		if errors.Is(err, ErrNoSTARTTLS) {
			return result.OutcomeError, diagnostic.NoSTARTTLS
		}
		return result.OutcomeError, diagnostic.FromError(err, diagnostic.SMTP)
	}
	reason := diagnostic.FromError(err, diagnostic.Handshake)
	if reason == diagnostic.Timeout || reason == diagnostic.Cancelled {
		return result.OutcomeError, reason
	}

	// The server sent a TLS alert: an explicit refusal. Over TCP, Go reports
	// alerts received from the server as a *net.OpError with Op "remote
	// error" (tls.AlertError is only used for QUIC and local alerts).
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "remote error" {
		return result.OutcomeRejected, diagnostic.Alert
	}
	var alert tls.AlertError
	if errors.As(err, &alert) {
		return result.OutcomeRejected, diagnostic.Alert
	}
	// The server answered, but with terms we did not offer.
	if strings.Contains(msg, diagnostic.Version) {
		return result.OutcomeRejected, diagnostic.Version
	}
	for _, s := range []string{
		"server selected unsupported group",
		"server chose an unconfigured cipher suite",
		"protocol version not supported",
		"no supported versions",
		"server sent an incorrect legacy version",
		"downgrade attempt detected",
		"unsupported elliptic curve",
		"server selected an invalid PSK",
		"received unexpected handshake message",
		"server's certificate contains an unsupported type of public key",
		"server sent a ServerHello extension forbidden in TLS 1.3",
	} {
		if strings.Contains(msg, s) {
			return result.OutcomeRejected, diagnostic.Negotiation
		}
	}

	// A TCP reset can come from the network or a middlebox. Keep it
	// inconclusive even if another handshake to this address succeeded.
	if reason == diagnostic.Reset || strings.Contains(msg, "connection reset") {
		return result.OutcomeError, diagnostic.Reset
	}

	// The server hung up without explanation.
	if reason == diagnostic.Closed || strings.Contains(msg, "broken pipe") {
		return result.OutcomeClosed, diagnostic.Closed
	}
	var rh tls.RecordHeaderError
	if errors.As(err, &rh) {
		// Not TLS at all (or a broken middlebox). Ambiguous.
		return result.OutcomeClosed, diagnostic.NonTLS
	}
	return result.OutcomeError, reason
}

func (p *Prober) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p *Prober) sleep(ctx context.Context, d time.Duration) error {
	if p.Sleep != nil {
		return p.Sleep(ctx, d)
	}
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
