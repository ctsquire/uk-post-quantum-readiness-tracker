package assess

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/diagnostic"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/probe"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

// Endpoint describes an observed address or a listed address missing from a run.
type Endpoint struct {
	Host    string      `json:"host"`
	Role    result.Role `json:"role"`
	MailFor string      `json:"mail_for,omitempty"`
	Missing bool        `json:"missing_observation,omitempty"` // no matching raw record
	Shared  bool        `json:"shared,omitempty"`
	// Operator is copied from the organisation list: who runs this host
	// when it is not the organisation itself.
	Operator       string `json:"operator,omitempty"`
	OperatorSource string `json:"operator_source,omitempty"`

	Reachable  tri.State  `json:"reachable"`  // a browser-like (or mail-server-like) handshake worked
	PQ         tri.State  `json:"pq"`         // accepts at least one tested hybrid post-quantum key exchange
	TLS13      tri.State  `json:"tls13"`      // supports TLS 1.3
	Legacy     tri.State  `json:"legacy_tls"` // still accepts TLS 1.0 or 1.1
	NoFS       tri.State  `json:"accepts_no_forward_secrecy"`
	Encrypted  tri.State  `json:"encrypted"` // mail only: offers STARTTLS at all
	Terminator Terminator `json:"terminator"`

	CertKey   string    `json:"cert_key,omitempty"` // e.g. "RSA-2048", "ECDSA-P-256"
	CertPQ    tri.State `json:"cert_pq"`
	CertValid tri.State `json:"cert_valid"`
	Unknowns  []string  `json:"unknowns,omitempty"` // why any field is unknown
}

// definite interprets one probe.
//
//   - accepted: yes
//   - rejected (explicit refusal): no
//   - closed (dropped without explanation): no, but only if the baseline
//     handshake to the same address worked in the same run, which shows the
//     server was reachable and dropping our narrower offer on purpose;
//     otherwise unknown
//   - error, skipped or missing: unknown
func definite(p *result.Probe, baselineOK bool) tri.State {
	if p == nil {
		return tri.Unknown
	}
	switch p.Outcome {
	case result.OutcomeAccepted:
		return tri.Yes
	case result.OutcomeRejected:
		return tri.No
	case result.OutcomeClosed:
		if baselineOK {
			return tri.No
		}
		return tri.Unknown
	case result.OutcomeError, result.OutcomeSkipped:
		return tri.Unknown
	default:
		return tri.Unknown
	}
}

// retiredNames are the versions the retired-version probes offer, for
// reasons shown to readers.
var retiredNames = map[string]string{
	result.ProbeTLS10: "TLS 1.0",
	result.ProbeTLS11: "TLS 1.1",
}

// retired interprets a tls10 or tls11 probe, and says why if the answer is
// unknown.
//
// Go's TLS client cannot offer every old cipher suite (it has never had the
// "DHE" family, Camellia or SEED, for example). A server that still accepts
// TLS 1.0, but only with one of those, refuses our offer. So a refusal is
// only a definite "no" when it shows the version itself was refused:
//
//   - the server sent the protocol_version alert, which means "I don't
//     support the version you asked for"; or
//   - the server answered with a different version from the one we offered
//     (Go reports "server selected unsupported protocol version").
//
// Any other refusal, such as handshake_failure ("we have nothing in
// common", which may only mean our cipher suites), is unknown. Records
// written before the alert was stored (schema 1) have no alert name, so
// their alert refusals are unknown too. A hang-up is also unknown: it does
// not say whether the version or another part of the offer was refused.
// Other outcomes are read as for every other probe (see definite).
func retired(p *result.Probe, baselineOK bool) (tri.State, string) {
	if p != nil && p.Outcome == result.OutcomeClosed {
		return tri.Unknown, fmt.Sprintf("%s: connection closed without an explanation, so we can't tell whether %s itself was refused", p.Name, retiredNames[p.Name])
	}
	if p == nil || p.Outcome != result.OutcomeRejected {
		return definite(p, baselineOK), ""
	}
	if p.Alert == "protocol_version" ||
		strings.Contains(p.Error, diagnostic.Version) {
		return tri.No, ""
	}
	version := retiredNames[p.Name]
	if p.Alert != "" {
		return tri.Unknown, fmt.Sprintf("%s: refused with the %s alert, not protocol_version, "+
			"so it may only mean none of the cipher suites we can offer was acceptable, not that %s is switched off",
			p.Name, p.Alert, version)
	}
	return tri.Unknown, fmt.Sprintf("%s: refused, but no alert name was recorded (older scan, or a refusal without an alert), "+
		"so we can't tell whether %s itself was refused", p.Name, version)
}

// HybridKeyExchange reports whether a connection used a recognised hybrid group.
func HybridKeyExchange(name string) bool {
	return name == "X25519MLKEM768" || name == "SecP256r1MLKEM768" || name == "SecP384r1MLKEM1024"
}

// HybridProbe interprets a single hybrid-only offer. A successful baseline
// helps interpret a closed connection but never replaces the targeted result.
func HybridProbe(p *result.Probe, baselineOK bool) (tri.State, string) {
	if p != nil && p.Outcome == result.OutcomeRejected && p.Alert == "unexpected_message" {
		return tri.Unknown, "The server reported a TLS message it did not expect (unexpected_message), so we could not tell whether it supports the offered hybrid key exchange."
	}
	return definite(p, baselineOK), ""
}

// hybridPQ combines the baseline and the three hybrid-only offers.
func hybridPQ(r result.Record, base *result.Probe, baseOK bool) (tri.State, string) {
	if baseOK && HybridKeyExchange(base.KeyExchange) {
		return tri.Yes, ""
	}
	pq := tri.No
	var why string
	for _, name := range []string{result.ProbePQOnly, result.ProbePQP256, result.ProbePQP384} {
		state, reason := HybridProbe(r.ProbeByName(name), baseOK)
		if reason != "" {
			why = reason
		}
		pq = tri.Or(pq, state)
		if pq == tri.Yes {
			return tri.Yes, ""
		}
	}
	return pq, why
}

// ForEndpoint derives an Endpoint from one record.
func ForEndpoint(r result.Record) Endpoint {
	e := Endpoint{Host: r.Host, Role: r.Role, MailFor: r.MailFor}
	var reasons []string
	if r.Role == result.RoleMail {
		e.Terminator = ClassifyMail(r)
	} else {
		e.Terminator = ClassifyWeb(r)
	}
	base := r.ProbeByName(result.ProbeBaseline)
	baseOK := base != nil && base.Outcome == result.OutcomeAccepted

	switch {
	case baseOK:
		e.Reachable = tri.Yes
	case base != nil && base.Outcome == result.OutcomeRejected:
		// The server answered and refused a normal modern client.
		e.Reachable = tri.No
	default:
		e.Reachable = tri.Unknown
	}

	var pqWhy string
	e.PQ, pqWhy = hybridPQ(r, base, baseOK)
	e.TLS13 = tri.Or(definite(r.ProbeByName(result.ProbeTLS13Classic), baseOK), e.PQ)
	if baseOK && base.Version == "TLS 1.3" {
		// The browser-like handshake itself agreed TLS 1.3.
		e.TLS13 = tri.Yes
	}
	if r.Role == result.RoleMail {
		e.Encrypted, e.Legacy, e.NoFS = mailEncryption(r), tri.Unknown, tri.Unknown
		if e.Encrypted == tri.No {
			// No STARTTLS: mail arrives unencrypted, so certainly no TLS 1.3
			// and no post-quantum protection.
			e.PQ, e.TLS13 = tri.No, tri.No
		}
	} else {
		e.Encrypted = tri.Unknown
		t10, why10 := retired(r.ProbeByName(result.ProbeTLS10), baseOK)
		t11, why11 := retired(r.ProbeByName(result.ProbeTLS11), baseOK)
		e.Legacy = tri.Or(t10, t11)
		if e.Legacy == tri.Unknown {
			reasons = append(reasons, why10, why11)
		}
		e.NoFS = definite(r.ProbeByName(result.ProbeTLS12NoFS), baseOK)
	}
	// A server that refuses the baseline but accepts TLS 1.0 is reachable
	// (and outdated). Don't let "unreachable" hide that.
	if e.Reachable != tri.Yes && e.Legacy == tri.Yes {
		e.Reachable = tri.Yes
	}

	e.CertPQ, e.CertValid = tri.Unknown, tri.Unknown
	if len(r.Certs) > 0 {
		leaf := r.Certs[0]
		e.CertKey = keyLabel(leaf)
		anyPQ := false
		for _, c := range r.Certs {
			anyPQ = anyPQ || c.PostQuantum
		}
		// We can only see a post-quantum certificate if the server sends
		// one to a client that did not ask for it, so "no" here means
		// "none was sent to an ordinary client", not "none exists".
		e.CertPQ = tri.FromBool(anyPQ)
	}
	if r.Verify != nil {
		e.CertValid = tri.FromBool(r.Verify.Valid)
	}
	if e.PQ == tri.Unknown {
		reasons = append(reasons, pqWhy)
	}
	e.Unknowns = explainUnknowns(r, reasons...)
	return e
}

func mailEncryption(r result.Record) tri.State {
	// SMTP describes only the first conversation. An accepted TLS probe
	// shows STARTTLS worked, even if that first greeting failed.
	for _, p := range r.Probes {
		if p.Outcome == result.OutcomeAccepted {
			return tri.Yes
		}
	}
	if r.SMTP == nil {
		return tri.Unknown
	}
	if r.SMTP.Banner != "" && r.SMTP.Error == "" {
		return tri.FromBool(r.SMTP.STARTTLSOffered)
	}
	return tri.Unknown
}

func keyLabel(c result.CertInfo) string {
	switch c.KeyAlgorithm {
	case "RSA":
		return fmt.Sprintf("RSA-%d", c.KeyBits)
	case "ECDSA":
		return "ECDSA-" + c.Curve
	case probe.Unrecognised:
		return "unrecognised (" + c.SPKIOID + ")"
	default:
		return c.KeyAlgorithm
	}
}

// explainUnknowns lists distinct reasons for unknown results so readers
// can see "timed out" rather than a bare blank.
// extra holds reasons worked out elsewhere in assess; empty ones are ignored.
func explainUnknowns(r result.Record, extra ...string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if r.DNS.Error != "" {
		add("DNS: " + diagnostic.ForDisplay(r.DNS.Error, diagnostic.DNS))
	}
	for _, p := range r.Probes {
		if p.Outcome == result.OutcomeError || p.Outcome == result.OutcomeSkipped {
			fallback := diagnostic.Handshake
			if p.Outcome == result.OutcomeSkipped {
				fallback = "probe skipped"
			}
			add(p.Name + ": " + diagnostic.ForDisplay(p.Error, fallback))
		}
	}
	for _, s := range extra {
		add(s)
	}
	sort.Strings(out)
	return out
}
