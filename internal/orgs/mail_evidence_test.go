package orgs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func evidenceDir(t *testing.T, data string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "evidence"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "evidence", "mail.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestMailEvidenceOptional(t *testing.T) {
	for _, dir := range []string{t.TempDir(), evidenceDir(t, "[]")} {
		got, err := LoadMailEvidence(dir, nil)
		if err != nil || len(got) != 0 {
			t.Fatalf("empty or legacy register: got %v, %v", got, err)
		}
	}
}

func TestMailEvidenceRelationships(t *testing.T) {
	var list []Organisation
	var want []MailEvidence
	for _, row := range []struct{ id, category, service, confidence string }{
		{"a", "shared_national", "NHSmail", "documented"},
		{"b", "shared_national", "NHSmail", "documented"},
		{"c", "organisation_specific", "", "documented"},
		{"d", "commercial", "Example Mail", "documented"},
		{"e", "group", "Example Group", "documented"},
		{"f", "unverified", "", "indirect"},
	} {
		list = append(list, Organisation{ID: row.id, Sector: SectorNHSTrusts})
		want = append(want, MailEvidence{
			OrgID: row.id, Category: row.category, Service: row.service, Confidence: row.confidence,
			Source: "https://example.test/contact/" + row.id, Reviewed: "2024-02-29",
			Relationship: "The service lists a contact for patient advice.",
		})
	}
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := LoadMailEvidence(evidenceDir(t, string(data)), list)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("evidence lost or conflated: got %v, %v", got, err)
	}
	for _, org := range list {
		if len(org.MailDomains) != 0 {
			t.Errorf("review added a mail domain for %s", org.ID)
		}
	}
}

func TestMailEvidenceRejectsInvalidReview(t *testing.T) {
	list := []Organisation{
		{ID: "a", Sector: SectorNHSTrusts},
		{ID: "b", Sector: SectorNHSTrusts},
		{ID: "listed", MailDomains: []Domain{{Domain: "listed.test"}}},
		{ID: "monzo-bank", MailDomains: []Domain{{Domain: "monzo.com"}}},
	}
	const a = `{"org_id":"a","category":"shared_national","service":"NHSmail",
		"confidence":"documented","reviewed":"2024-02-29",
		"source":"https://example.test/contact","relationship":"The trust lists a contact."}`
	replace := func(old, replacement string) string {
		return strings.Replace(a, old, replacement, 1)
	}
	b := replace(`"a"`, `"b"`)
	if got, err := LoadMailEvidence(evidenceDir(t, "["+a+","+b+"]"), list); err != nil || len(got) != 2 {
		t.Fatalf("invalid starting fixture: got %v, %v", got, err)
	}
	for name, row := range map[string]string{
		"unknown organisation":       replace(`"a"`, `"unknown"`),
		"listed":                     replace(`"a"`, `"listed"`),
		"reference only":             replace(`"a"`, `"monzo-bank"`),
		"duplicate":                  a + "," + a,
		"unsorted":                   b + "," + a,
		"unknown field":              replace("{", `{"mail_domains":[],`),
		"duplicate key":              replace("{", `{"org_id":"b",`),
		"case variant":               replace("{", `{"ORG_ID":"b",`),
		"non-string value":           replace(`"NHSmail"`, `["NHSmail"]`),
		"null row":                   "null",
		"unknown category":           replace("shared_national", "missing"),
		"shared without service":     replace(`"service":"NHSmail",`, ""),
		"group without service":      replace(`"shared_national","service":"NHSmail"`, `"group"`),
		"commercial without service": replace(`"shared_national","service":"NHSmail"`, `"commercial"`),
		"padded service":             replace("NHSmail", " NHSmail"),
		"unknown confidence":         replace("documented", "certain"),
		"unverified but documented":  replace("shared_national", "unverified"),
		"shared but indirect":        replace("documented", "indirect"),
		"invalid date":               replace("2024-02-29", "2023-02-29"),
		"future date":                replace("2024-02-29", "9999-12-31"),
		"no source":                  replace("https://example.test/contact", ""),
		"insecure":                   replace("https:", "http:"),
		"credentials":                replace("example.test", "user@example.test"),
		"no hostname":                replace("example.test", ""),
		"empty relationship":         replace("The trust lists a contact.", " "),
		"mailbox":                    replace("a contact", "person@example.test"),
		"trailing data":              a + "] [",
	} {
		if _, err := LoadMailEvidence(evidenceDir(t, "["+row+"]"), list); err == nil {
			t.Errorf("%s: accepted invalid review", name)
		}
	}
	for _, data := range []string{"", "null", a, "["} {
		if _, err := LoadMailEvidence(evidenceDir(t, data), list); err == nil {
			t.Errorf("accepted invalid evidence file %q", data)
		}
	}
}

func TestBankMailReviewFollowsRegisteredEntity(t *testing.T) {
	const valid = `[{"org_id":"bank","register_id":"FRN 123456","category":"published_contact",
		"source":"https://example.test/contact","identity_source":"https://example.test/legal",
		"reviewed":"2025-10-15","confidence":"documented",
		"relationship":"The savings brand directs complaints to the bank by email."}]`
	list := []Organisation{{ID: "bank", Sector: SectorBanks, Register: Register{Identifier: "FRN 123456"}}}
	dir := evidenceDir(t, valid)
	got, err := LoadMailEvidence(dir, list)
	if err != nil || len(got) != 1 || got[0].IdentitySource != "https://example.test/legal" || got[0].RegisterID != list[0].Register.Identifier {
		t.Fatalf("bank attribution not preserved: %+v, %v", got, err)
	}
	for name, data := range map[string]string{
		"missing firm number":     strings.Replace(valid, `"register_id":"FRN 123456",`, "", 1),
		"duplicate source":        strings.Replace(valid, "/legal", "/contact", 1),
		"invalid identity source": strings.Replace(valid, "https://example.test/legal", "http://example.test/legal", 1),
		"unsupported service":     strings.Replace(valid, `"source":`, `"service":"Unproven","source":`, 1),
		"indirect":                strings.Replace(valid, "documented", "indirect", 1),
	} {
		if _, err := LoadMailEvidence(evidenceDir(t, data), list); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	// A transfer can leave the brand and contact page in place.
	list[0].Register.Identifier = "FRN 654321"
	if _, err := LoadMailEvidence(dir, list); err == nil {
		t.Error("review transferred to another firm without an identity check")
	}
}
