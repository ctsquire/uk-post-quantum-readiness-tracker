package orgs

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

const testApprovalHeader = "org_id,register_id,evidence_sha256,service_id,mail_for_sha256,valid_from,valid_until,authority_source,attribution_source\n"

func approvalDir(t *testing.T, csv string) string {
	t.Helper()
	dir := evidenceDir(t, "[]")
	if err := os.WriteFile(filepath.Join(dir, "evidence", "mail-authorisations.csv"), []byte(csv), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func testApproval(t *testing.T, id string) (Organisation, MailEvidence, MailAuthorisation) {
	t.Helper()
	org := Organisation{ID: id, Sector: SectorNHSTrusts, Register: Register{Identifier: "ODS " + strings.ToUpper(id)}}
	// Trust reviews need not carry an ODS code. An approval always must.
	review := MailEvidence{
		OrgID: id, Category: "shared_national", Service: "Example Mail", Confidence: "documented",
		Reviewed: "2024-02-29", Source: "https://example.test/contact/" + id,
		Relationship: "The trust publishes a patient advice contact.",
	}
	data, err := json.Marshal(review)
	if err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	if MailEvidenceDigest(review) != digest {
		t.Fatal("the review digest must cover the exact JSON representation")
	}
	return org, review, MailAuthorisation{
		OrgID: id, RegisterID: org.Register.Identifier, EvidenceSHA256: digest,
		ServiceID: "example-mail", MailForSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("mail.example.test"))),
		ValidFrom: review.Reviewed, ValidUntil: review.Reviewed,
		AuthoritySource: "https://example.test/authority", AttributionSource: "https://example.test/attribution/" + id,
	}
}

func approvalRow(a MailAuthorisation) string {
	return strings.Join([]string{
		a.OrgID, a.RegisterID, a.EvidenceSHA256, a.ServiceID, a.MailForSHA256,
		a.ValidFrom, a.ValidUntil, a.AuthoritySource, a.AttributionSource,
	}, ",") + "\n"
}

func TestMailAuthorisationsOptional(t *testing.T) {
	org, review, _ := testApproval(t, "alpha")
	for _, dir := range []string{t.TempDir(), approvalDir(t, testApprovalHeader)} {
		got, err := LoadMailAuthorisations(dir, []Organisation{org}, []MailEvidence{review})
		if err != nil || len(got) != 0 {
			t.Fatalf("contact alone supplied an approval or blocked replay: %v, %v", got, err)
		}
	}
}

func TestMailAuthorisationsSharedService(t *testing.T) {
	oa, ra, a := testApproval(t, "alpha")
	ob, rb, b := testApproval(t, "beta")
	rb.Service = "EXAMPLE MAIL"
	b.EvidenceSHA256 = MailEvidenceDigest(rb)
	list := []Organisation{oa, ob}
	reviews := []MailEvidence{ra, rb}
	rowA, rowB := approvalRow(a), approvalRow(b)
	valid := testApprovalHeader + rowA + rowB
	got, err := LoadMailAuthorisations(approvalDir(t, valid), list, reviews)
	if err != nil || !slices.Equal(got, []MailAuthorisation{a, b}) {
		t.Fatalf("two trusts on a shared service with one-day approvals: %v, %v", got, err)
	}
	if len(list[0].MailDomains)+len(list[1].MailDomains) != 0 {
		t.Fatal("authorisation changed collection scope")
	}
	other := strings.Repeat("a", 64)
	for name, csv := range map[string]string{
		"empty file":                   "",
		"wrong header":                 strings.Replace(valid, "register_id", "register", 1),
		"short row":                    testApprovalHeader + "alpha,ODS ALPHA\n",
		"extra column":                 strings.TrimSuffix(valid, "\n") + ",extra\n",
		"malformed CSV":                valid + "\"",
		"duplicate":                    valid + rowB,
		"unsorted":                     testApprovalHeader + rowB + rowA,
		"one service with two digests": strings.Replace(valid, a.MailForSHA256, other, 1),
		"one digest with two services": strings.Replace(valid, a.ServiceID, "other", 1),
		"split shared platform":        strings.NewReplacer(a.MailForSHA256, other, a.ServiceID, "other").Replace(testApprovalHeader+rowA) + rowB,
	} {
		if _, err := LoadMailAuthorisations(approvalDir(t, csv), list, reviews); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestMailAuthorisationsRejectInvalidFields(t *testing.T) {
	org, review, approval := testApproval(t, "alpha")
	for name, mutate := range map[string]func(*MailAuthorisation){
		"unknown organisation":     func(a *MailAuthorisation) { a.OrgID = "missing" },
		"no register identifier":   func(a *MailAuthorisation) { a.RegisterID = "" },
		"wrong trust":              func(a *MailAuthorisation) { a.RegisterID = "ODS BETA" },
		"padded identifier":        func(a *MailAuthorisation) { a.RegisterID += " " },
		"review digest mismatch":   func(a *MailAuthorisation) { a.EvidenceSHA256 = strings.Repeat("0", 64) },
		"uppercase review digest":  func(a *MailAuthorisation) { a.EvidenceSHA256 = strings.ToUpper(a.EvidenceSHA256) },
		"uppercase service digest": func(a *MailAuthorisation) { a.MailForSHA256 = strings.ToUpper(a.MailForSHA256) },
		"short digest":             func(a *MailAuthorisation) { a.MailForSHA256 = "abc" },
		"non-hex digest":           func(a *MailAuthorisation) { a.MailForSHA256 = strings.Repeat("z", 64) },
		"invalid service slug":     func(a *MailAuthorisation) { a.ServiceID = "Test service" },
		"before review":            func(a *MailAuthorisation) { a.ValidFrom = "2024-02-28" },
		"reversed dates":           func(a *MailAuthorisation) { a.ValidUntil = "2024-02-28" },
		"invalid start":            func(a *MailAuthorisation) { a.ValidFrom = "2024-02-30" },
		"missing end":              func(a *MailAuthorisation) { a.ValidUntil = "" },
		"insecure authority":       func(a *MailAuthorisation) { a.AuthoritySource = "http://example.test/authority" },
		"missing attribution":      func(a *MailAuthorisation) { a.AttributionSource = "" },
		"contact as authority":     func(a *MailAuthorisation) { a.AuthoritySource = review.Source },
		"contact as attribution":   func(a *MailAuthorisation) { a.AttributionSource = review.Source + "#contact" },
		"tracking parameter":       func(a *MailAuthorisation) { a.AuthoritySource = review.Source + "?tracking=1" },
		"one source twice":         func(a *MailAuthorisation) { a.AttributionSource = a.AuthoritySource + "#second" },
	} {
		row := approval
		mutate(&row)
		dir := approvalDir(t, testApprovalHeader+approvalRow(row))
		if _, err := LoadMailAuthorisations(dir, []Organisation{org}, []MailEvidence{review}); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestMailAuthorisationsRecheckEligibility(t *testing.T) {
	org, review, a := testApproval(t, "alpha")
	dir := approvalDir(t, testApprovalHeader+approvalRow(a))
	if _, err := LoadMailAuthorisations(dir, []Organisation{org}, nil); err == nil {
		t.Error("accepted missing review")
	}
	if _, err := LoadMailAuthorisations(dir, []Organisation{org}, []MailEvidence{review, review}); err == nil {
		t.Error("accepted duplicate review")
	}
	changed := review
	changed.Relationship = "The trust has changed its contact arrangements."
	if _, err := LoadMailAuthorisations(dir, []Organisation{org}, []MailEvidence{changed}); err == nil {
		t.Error("approval survived a change to the reviewed relationship")
	}
	changed.Category, changed.Confidence = "unverified", "indirect"
	a.EvidenceSHA256 = MailEvidenceDigest(changed)
	indirect := approvalDir(t, testApprovalHeader+approvalRow(a))
	if _, err := LoadMailAuthorisations(indirect, []Organisation{org}, []MailEvidence{changed}); err == nil {
		t.Error("a matching digest cannot establish a documented relationship")
	}
	org.MailDomains = []Domain{{Domain: "listed.example.test", Source: review.Source}}
	if _, err := LoadMailAuthorisations(dir, []Organisation{org}, []MailEvidence{review}); err == nil {
		t.Error("accepted mail already in scope")
	}
	original := referenceOnly
	referenceOnly = map[string]map[result.Role][]string{org.ID: {result.RoleMail: {org.MailDomains[0].Domain}}}
	t.Cleanup(func() { referenceOnly = original })
	if _, err := LoadMailAuthorisations(dir, []Organisation{org}, []MailEvidence{review}); err == nil {
		t.Error("accepted reference-only mail")
	}
	filtered, _ := org.Inventory()
	if _, err := LoadMailAuthorisations(dir, []Organisation{filtered}, []MailEvidence{review}); err == nil {
		t.Error("filtered inventory bypassed the reference-only exclusion")
	}
}
