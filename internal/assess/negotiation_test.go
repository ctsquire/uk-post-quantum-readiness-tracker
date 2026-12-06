package assess

import (
	"strings"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

func TestHybridEvidenceAndOlderRecords(t *testing.T) {
	for _, tc := range []struct {
		name   string
		probes []result.Probe
		want   tri.State
	}{
		{"old refusal cannot rule out other groups", []result.Probe{{Name: result.ProbePQOnly, Outcome: result.OutcomeRejected}}, tri.Unknown},
		{"all rejected", []result.Probe{{Name: result.ProbePQOnly, Outcome: result.OutcomeRejected}, {Name: result.ProbePQP256, Outcome: result.OutcomeRejected}, {Name: result.ProbePQP384, Outcome: result.OutcomeRejected}}, tri.No},
		{"alternative accepted", []result.Probe{{Name: result.ProbePQOnly, Outcome: result.OutcomeRejected}, {Name: result.ProbePQP256, Outcome: result.OutcomeAccepted}}, tri.Yes},
		{"baseline negotiated hybrid", []result.Probe{{Name: result.ProbeBaseline, Outcome: result.OutcomeAccepted, KeyExchange: "SecP384r1MLKEM1024"}}, tri.Yes},
		{"failed baseline is not evidence", []result.Probe{{Name: result.ProbeBaseline, Outcome: result.OutcomeError, KeyExchange: "X25519MLKEM768"}}, tri.Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ForEndpoint(result.Record{Probes: tc.probes}).PQ; got != tc.want {
				t.Errorf("PQ = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestHybridUnexpectedMessage(t *testing.T) {
	const alert = "unexpected_message"
	rejected := result.Probe{Name: result.ProbePQP256, Outcome: result.OutcomeRejected, Alert: "handshake_failure"}
	ambiguous := result.Probe{Name: result.ProbePQP256, Outcome: result.OutcomeRejected, Alert: alert}
	accepted := result.Probe{Name: result.ProbePQP256, Outcome: result.OutcomeAccepted}
	for _, tc := range []struct {
		name          string
		baselineGroup string
		p256          result.Probe
		want          tri.State
	}{
		{"three ambiguous alerts", "X25519", ambiguous, tri.Unknown},
		{"ambiguous and definite refusals", "X25519", rejected, tri.Unknown},
		{"successful hybrid-only probe", "X25519", accepted, tri.Yes},
		{"successful hybrid baseline", "X25519MLKEM768", ambiguous, tri.Yes},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := result.Record{Role: result.RoleMail, Probes: []result.Probe{
				{Name: result.ProbeBaseline, Outcome: result.OutcomeAccepted, Version: "TLS 1.3", KeyExchange: tc.baselineGroup},
				{Name: result.ProbePQOnly, Outcome: result.OutcomeRejected, Alert: alert},
				tc.p256,
				{Name: result.ProbePQP384, Outcome: result.OutcomeRejected, Alert: alert},
			}}
			e := ForEndpoint(r)
			if e.PQ != tc.want || e.TLS13 != tri.Yes {
				t.Errorf("PQ = %s, want %s; TLS 1.3 = %s, want yes", e.PQ, tc.want, e.TLS13)
			}
			if strings.Contains(strings.Join(e.Unknowns, " "), alert) != (tc.want == tri.Unknown) {
				t.Errorf("unexpected reasons for PQ = %s: %v", e.PQ, e.Unknowns)
			}
		})
	}
}
