package assess

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/probe"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

// Endpoint is the derived view of one raw record.
type Endpoint struct {
	Host    string      `json:"host"`
	Role    result.Role `json:"role"`
	MailFor string      `json:"mail_for,omitempty"`
	Shared  bool        `json:"shared,omitempty"`
	// Operator is copied from the organisation list: who runs this host
	// when it is not the organisation itself.
	Operator string `json:"operator,omitempty"`

	Reachable  tri.State  `json:"reachable"`  // a browser-like (or mail-server-like) handshake worked
	PQ         tri.State  `json:"pq"`         // accepts hybrid post-quantum key exchange X25519MLKEM768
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

// ForEndpoint derives an Endpoint from one record.
func ForEndpoint(r result.Record) Endpoint {
	e := Endpoint{Host: r.Host, Role: r.Role, MailFor: r.MailFor}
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

	e.PQ = definite(r.ProbeByName(result.ProbePQOnly), baseOK)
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
		e.Legacy = tri.Or(
			definite(r.ProbeByName(result.ProbeTLS10), baseOK),
			definite(r.ProbeByName(result.ProbeTLS11), baseOK),
		)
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
	e.Unknowns = explainUnknowns(r)
	return e
}

func mailEncryption(r result.Record) tri.State {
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
func explainUnknowns(r result.Record) []string {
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
		add("DNS: " + r.DNS.Error)
	}
	for _, p := range r.Probes {
		if p.Outcome == result.OutcomeError || p.Outcome == result.OutcomeSkipped {
			add(p.Name + ": " + shorten(p.Error))
		}
	}
	sort.Strings(out)
	return out
}

func shorten(s string) string {
	if len(s) > 160 {
		return s[:160] + "…"
	}
	return s
}
