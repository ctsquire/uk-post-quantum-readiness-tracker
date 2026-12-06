package probe

import (
	"context"
	"crypto/tls"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/testpki"
)

func TestNegotiatedGroups(t *testing.T) {
	cert, pool := testpki.Cert(t, "ecdsa", testHost)
	for _, tc := range []struct {
		name  string
		group tls.CurveID
		probe string
	}{
		{"classical", tls.X25519, ""},
		{"x25519 hybrid", tls.X25519MLKEM768, result.ProbePQOnly},
		{"p256 hybrid", tls.SecP256r1MLKEM768, result.ProbePQP256},
		{"p384 hybrid", tls.SecP384r1MLKEM1024, result.ProbePQP384},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &tls.Config{Certificates: []tls.Certificate{cert}, ClientCAs: pool, MinVersion: tls.VersionTLS13, CurvePreferences: []tls.CurveID{tc.group}}
			ip, port := tlsServer(t, cfg)
			out := newProber(t, cfg).Run(context.Background(), Target{Host: testHost, IP: ip, Port: port}, WebSpecs(), nil)
			baseline := out.Probes[0]
			if baseline.Outcome != result.OutcomeAccepted || baseline.KeyExchange != tc.group.String() {
				t.Fatalf("baseline = %+v, want %s", baseline, tc.group)
			}
			for _, p := range out.Probes {
				if p.Name == tc.probe && (p.Outcome != result.OutcomeAccepted || p.KeyExchange != tc.group.String()) {
					t.Errorf("hybrid probe = %+v", p)
				}
				if p.Outcome != result.OutcomeAccepted && p.KeyExchange != "" {
					t.Errorf("unsuccessful probe reports group: %+v", p)
				}
			}
		})
	}
}
