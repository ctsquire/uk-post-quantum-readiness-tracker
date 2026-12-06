package assess

import (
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
