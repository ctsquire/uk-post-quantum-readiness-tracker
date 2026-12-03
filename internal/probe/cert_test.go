package probe

import (
	"crypto/x509/pkix"
	"encoding/asn1"
	"strings"
	"testing"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/testpki"
)

func TestSPKIAlgorithmOIDRecognisesMLDSA(t *testing.T) {
	// A SubjectPublicKeyInfo for ML-DSA-65 with a dummy key. Go cannot parse
	// the key, but we must still recognise the algorithm.
	der, err := asn1.Marshal(spki{
		Algorithm: pkix.AlgorithmIdentifier{Algorithm: asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 3, 18}},
		PublicKey: asn1.BitString{Bytes: make([]byte, 32), BitLength: 256},
	})
	if err != nil {
		t.Fatal(err)
	}
	oid, err := SPKIAlgorithmOID(der)
	if err != nil {
		t.Fatal(err)
	}
	if name := pqSignatureOIDs[oid]; name != "ML-DSA-65" {
		t.Fatalf("oid %s mapped to %q", oid, name)
	}
}

func TestDescribeChain(t *testing.T) {
	rsaCert, _ := testpki.Cert(t, "rsa", "a.test")
	ecCert, pool := testpki.Cert(t, "ecdsa", "b.test")
	infos := DescribeChain([][]byte{rsaCert.Certificate[0], ecCert.Certificate[0], []byte("junk")})
	if len(infos) != 2 {
		t.Fatalf("want 2 parsed certs, got %d", len(infos))
	}
	if infos[0].KeyAlgorithm != "RSA" || infos[0].KeyBits != 2048 || infos[0].PostQuantum {
		t.Errorf("rsa: %+v", infos[0])
	}
	if infos[1].KeyAlgorithm != "ECDSA" || infos[1].Curve != "P-256" || infos[1].SPKIOID != "1.2.840.10045.2.1" {
		t.Errorf("ecdsa: %+v", infos[1])
	}
	v := VerifyChain([][]byte{ecCert.Certificate[0]}, "b.test", pool, time.Now())
	if !v.Valid {
		t.Errorf("should verify: %+v", v)
	}
	v = VerifyChain([][]byte{ecCert.Certificate[0]}, "wrong.test", pool, time.Now())
	if v.Valid || !strings.Contains(v.Error, "wrong.test") {
		t.Errorf("should fail for wrong name: %+v", v)
	}
}
