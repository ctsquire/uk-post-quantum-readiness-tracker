package probe

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/hex"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// pqSignatureOIDs maps the object identifiers (OIDs) of NIST's post-quantum
// signature algorithms (FIPS 204 ML-DSA and FIPS 205 SLH-DSA) to names.
// An OID is the fixed numeric label a certificate uses to say which
// algorithm its key belongs to.
var pqSignatureOIDs = map[string]string{
	"2.16.840.1.101.3.4.3.17": "ML-DSA-44",
	"2.16.840.1.101.3.4.3.18": "ML-DSA-65",
	"2.16.840.1.101.3.4.3.19": "ML-DSA-87",
	"2.16.840.1.101.3.4.3.20": "SLH-DSA-SHA2-128s",
	"2.16.840.1.101.3.4.3.21": "SLH-DSA-SHA2-128f",
	"2.16.840.1.101.3.4.3.22": "SLH-DSA-SHA2-192s",
	"2.16.840.1.101.3.4.3.23": "SLH-DSA-SHA2-192f",
	"2.16.840.1.101.3.4.3.24": "SLH-DSA-SHA2-256s",
	"2.16.840.1.101.3.4.3.25": "SLH-DSA-SHA2-256f",
	"2.16.840.1.101.3.4.3.26": "SLH-DSA-SHAKE-128s",
	"2.16.840.1.101.3.4.3.27": "SLH-DSA-SHAKE-128f",
	"2.16.840.1.101.3.4.3.28": "SLH-DSA-SHAKE-192s",
	"2.16.840.1.101.3.4.3.29": "SLH-DSA-SHAKE-192f",
	"2.16.840.1.101.3.4.3.30": "SLH-DSA-SHAKE-256s",
	"2.16.840.1.101.3.4.3.31": "SLH-DSA-SHAKE-256f",
}

// Unrecognised is the key algorithm name for keys we cannot identify. These
// are flagged for a human to look at rather than guessed.
const Unrecognised = "unrecognised"

type spki struct {
	Algorithm pkix.AlgorithmIdentifier
	PublicKey asn1.BitString
}

// SPKIAlgorithmOID reads the algorithm OID straight from a DER-encoded
// SubjectPublicKeyInfo, so it works even for algorithms Go cannot parse.
func SPKIAlgorithmOID(der []byte) (string, error) {
	var s spki
	if _, err := asn1.Unmarshal(der, &s); err != nil {
		return "", err
	}
	return s.Algorithm.Algorithm.String(), nil
}

// DescribeChain summarises each certificate the server sent, leaf first.
// Certificates that fail to parse are skipped (and therefore absent), which
// the assessment treats as unknown rather than as "classical".
func DescribeChain(raw [][]byte) []result.CertInfo {
	out := make([]result.CertInfo, 0, len(raw))
	for i, der := range raw {
		c, err := x509.ParseCertificate(der)
		if err != nil {
			continue
		}
		sum := sha256.Sum256(der)
		info := result.CertInfo{
			Position:           i,
			Subject:            c.Subject.CommonName,
			Issuer:             issuerName(c),
			SignatureAlgorithm: c.SignatureAlgorithm.String(),
			NotBefore:          c.NotBefore.UTC(),
			NotAfter:           c.NotAfter.UTC(),
			SHA256:             hex.EncodeToString(sum[:]),
		}
		info.SPKIOID, _ = SPKIAlgorithmOID(c.RawSubjectPublicKeyInfo)
		describeKey(c, &info)
		out = append(out, info)
	}
	return out
}

func describeKey(c *x509.Certificate, info *result.CertInfo) {
	switch k := c.PublicKey.(type) {
	case *rsa.PublicKey:
		info.KeyAlgorithm = "RSA"
		info.KeyBits = k.N.BitLen()
	case *ecdsa.PublicKey:
		info.KeyAlgorithm = "ECDSA"
		info.Curve = k.Curve.Params().Name
		info.KeyBits = k.Curve.Params().BitSize
	case ed25519.PublicKey:
		info.KeyAlgorithm = "Ed25519"
		info.KeyBits = 256
	default:
		if name, ok := pqSignatureOIDs[info.SPKIOID]; ok {
			info.KeyAlgorithm = name
			info.PostQuantum = true
			return
		}
		info.KeyAlgorithm = Unrecognised
	}
}

func issuerName(c *x509.Certificate) string {
	if len(c.Issuer.Organization) > 0 {
		return c.Issuer.Organization[0]
	}
	return c.Issuer.CommonName
}

// VerifyChain checks the chain against trusted roots (nil means the
// operating system's) for the given host name.
func VerifyChain(raw [][]byte, host string, roots *x509.CertPool, now time.Time) *result.CertVerify {
	certs := make([]*x509.Certificate, 0, len(raw))
	for _, der := range raw {
		c, err := x509.ParseCertificate(der)
		if err != nil {
			return &result.CertVerify{Valid: false, Error: "parse: " + err.Error()}
		}
		certs = append(certs, c)
	}
	if len(certs) == 0 {
		return nil
	}
	inter := x509.NewCertPool()
	for _, c := range certs[1:] {
		inter.AddCert(c)
	}
	_, err := certs[0].Verify(x509.VerifyOptions{
		DNSName: host, Roots: roots, Intermediates: inter, CurrentTime: now,
	})
	if err != nil {
		return &result.CertVerify{Valid: false, Error: err.Error()}
	}
	return &result.CertVerify{Valid: true}
}
