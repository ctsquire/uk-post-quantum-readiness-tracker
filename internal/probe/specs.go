package probe

import (
	"crypto/tls"
	"strings"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// classicalCurves are the pre-quantum key exchanges browsers also offer.
var classicalCurves = []tls.CurveID{tls.X25519, tls.CurveP256, tls.CurveP384}

// WebSpecs is the full probe set for HTTPS endpoints, in the order run.
// The browser-like baseline runs first: later probes are only interpreted
// when we know the server is reachable and speaks modern TLS to a normal
// client (see assess).
func WebSpecs() []Spec {
	return []Spec{
		baselineSpec(),
		pqOnlySpec(),
		hybridSpec(result.ProbePQP256, tls.SecP256r1MLKEM768),
		hybridSpec(result.ProbePQP384, tls.SecP384r1MLKEM1024),
		tls13ClassicalSpec(),
		{Name: result.ProbeTLS12FS, Config: func(sn string) *tls.Config {
			return &tls.Config{ //nolint:gosec // deliberately TLS 1.2 only: this probe measures TLS 1.2 support
				ServerName: sn, MinVersion: tls.VersionTLS12, MaxVersion: tls.VersionTLS12,
				CipherSuites: forwardSecretSuites(), CurvePreferences: classicalCurves,
			}
		}},
		{Name: result.ProbeTLS12NoFS, Config: func(sn string) *tls.Config {
			return &tls.Config{ //nolint:gosec // deliberately weak: this probe detects servers that accept no forward secrecy
				ServerName: sn, MinVersion: tls.VersionTLS12, MaxVersion: tls.VersionTLS12,
				CipherSuites: rsaKeyExchangeSuites(),
			}
		}},
		legacySpec(result.ProbeTLS11, tls.VersionTLS11),
		legacySpec(result.ProbeTLS10, tls.VersionTLS10),
	}
}

// MailSpecs is a shorter set for mail servers. Each probe needs a separate
// SMTP conversation, so we ask only what the levels need.
func MailSpecs() []Spec {
	return []Spec{baselineSpec(), pqOnlySpec(), hybridSpec(result.ProbePQP256, tls.SecP256r1MLKEM768), hybridSpec(result.ProbePQP384, tls.SecP384r1MLKEM1024), tls13ClassicalSpec()}
}

// baselineSpec is what a current browser offers: TLS 1.2 or 1.3, with the
// Go's default hybrid post-quantum groups and classical fallbacks.
func baselineSpec() Spec {
	return Spec{Name: result.ProbeBaseline, Config: func(sn string) *tls.Config {
		return &tls.Config{ServerName: sn, MinVersion: tls.VersionTLS12, MaxVersion: tls.VersionTLS13}
	}}
}

// pqOnlySpec offers TLS 1.3 with X25519MLKEM768 as the only key exchange.
// If the handshake completes, the server can definitely do it.
func pqOnlySpec() Spec {
	return Spec{Name: result.ProbePQOnly, Config: func(sn string) *tls.Config {
		return &tls.Config{
			ServerName: sn, MinVersion: tls.VersionTLS13, MaxVersion: tls.VersionTLS13,
			CurvePreferences: []tls.CurveID{tls.X25519MLKEM768},
		}
	}}
}

// hybridSpec offers one hybrid group so acceptance identifies that group.
func hybridSpec(name string, group tls.CurveID) Spec {
	return Spec{Name: name, Config: func(sn string) *tls.Config {
		return &tls.Config{ServerName: sn, MinVersion: tls.VersionTLS13, MaxVersion: tls.VersionTLS13, CurvePreferences: []tls.CurveID{group}}
	}}
}

// tls13ClassicalSpec offers TLS 1.3 with classical key exchange only, to
// confirm TLS 1.3 support independently of post-quantum support.
func tls13ClassicalSpec() Spec {
	return Spec{Name: result.ProbeTLS13Classic, Config: func(sn string) *tls.Config {
		return &tls.Config{
			ServerName: sn, MinVersion: tls.VersionTLS13, MaxVersion: tls.VersionTLS13,
			CurvePreferences: classicalCurves,
		}
	}}
}

func legacySpec(name string, version uint16) Spec {
	return Spec{Name: name, Config: func(sn string) *tls.Config {
		return &tls.Config{ //nolint:gosec // deliberately old: this probe detects servers still accepting TLS 1.0/1.1
			ServerName: sn, MinVersion: version, MaxVersion: version,
			CipherSuites: allTLS12Suites(), CurvePreferences: classicalCurves,
		}
	}}
}

// forwardSecretSuites are TLS 1.2 suites using ephemeral (EC)DHE key exchange.
func forwardSecretSuites() []uint16 {
	var ids []uint16
	for _, s := range tls.CipherSuites() {
		if strings.HasPrefix(s.Name, "TLS_ECDHE_") && supportsTLS12(s) {
			ids = append(ids, s.ID)
		}
	}
	return ids
}

// rsaKeyExchangeSuites are TLS 1.2 suites where the session key is sent
// encrypted to the certificate's RSA key: no forward secrecy.
func rsaKeyExchangeSuites() []uint16 {
	var ids []uint16
	for _, list := range [][]*tls.CipherSuite{tls.CipherSuites(), tls.InsecureCipherSuites()} {
		for _, s := range list {
			if strings.HasPrefix(s.Name, "TLS_RSA_") && supportsTLS12(s) {
				ids = append(ids, s.ID)
			}
		}
	}
	return ids
}

// allTLS12Suites includes old and insecure suites, because a server that
// only accepts TLS 1.0 with an old cipher is exactly what we need to see.
func allTLS12Suites() []uint16 {
	var ids []uint16
	for _, list := range [][]*tls.CipherSuite{tls.CipherSuites(), tls.InsecureCipherSuites()} {
		for _, s := range list {
			if !strings.HasPrefix(s.Name, "TLS_AES_") && !strings.HasPrefix(s.Name, "TLS_CHACHA20_") {
				ids = append(ids, s.ID)
			}
		}
	}
	return ids
}

func supportsTLS12(s *tls.CipherSuite) bool {
	for _, v := range s.SupportedVersions {
		if v == tls.VersionTLS12 {
			return true
		}
	}
	return false
}
