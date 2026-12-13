package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/research"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/scan"
)

// Three scans on one date have a website alone, mail alone and finally both.
// The first two cannot supply each other's missing half, even with permission.
func TestAuthorisedMailReplay(t *testing.T) {
	list, raw, site := t.TempDir(), t.TempDir(), t.TempDir()
	write(t, filepath.Join(list, "trusts.json"), `{
		"sector":"nhs-trusts", "organisations":[{
			"id":"fixture-trust", "name":"Fixture Trust",
			"register":{"name":"Test list","url":"https://example.test/list","identifier":"T01","checked":"2025-01-01"},
			"endpoints":[{"host":"www.example.test","role":"website","source":"https://example.test/list"}],
			"mail_domains":[]
		}]
	}`)
	dir := filepath.Join(list, "evidence")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	review := orgs.MailEvidence{
		OrgID: "fixture-trust", RegisterID: "T01", Category: "shared_national", Service: "Fixture Mail",
		Source: "https://example.test/contact", Reviewed: "2025-01-01", Confidence: "documented",
		Relationship: "The trust lists a patient advice contact on Fixture Mail.",
	}
	data, err := json.Marshal([]orgs.MailEvidence{review})
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "mail.json"), string(data))

	const domain = "service.example.test"
	var ids []string
	for hour := 1; hour <= 3; hour++ {
		start := time.Date(2025, 1, 2, hour, 0, 0, 0, time.UTC)
		id := result.RunID(start)
		ids = append(ids, id)
		base := result.Record{
			Schema: result.SchemaVersion, RunID: id, StartedAt: start.Add(time.Second), OrgIDs: []string{review.OrgID},
			Probes: []result.Probe{{Name: result.ProbeBaseline, Outcome: result.OutcomeAccepted,
				Version: "TLS 1.3", KeyExchange: "X25519MLKEM768", Attempts: 1}},
		}
		web, mail := base, base
		web.Role, web.Host, web.Port = result.RoleWebsite, "www.example.test", 443
		web.HTTP = &result.HTTP{Status: 200}
		mail.Role, mail.Host, mail.Port, mail.MailFor = result.RoleMail, "mx.example.test", 25, domain
		mail.SMTP = &result.SMTP{Banner: "220 mx.example.test", STARTTLSOffered: true}
		records := [][]result.Record{{web}, {mail}, {web, mail}}[hour-1]
		meta := result.Run{
			Schema: result.SchemaVersion, RunID: id, StartedAt: start, FinishedAt: start.Add(time.Minute),
			Port25: result.Port25{Checked: true, Open: true}, Endpoints: len(records),
		}
		if _, err := scan.Write(raw, meta, records); err != nil {
			t.Fatal(err)
		}
	}
	original := hashTree(t, raw)
	validate := []string{"validate", "-orgs", list}
	build := []string{"build", "-orgs", list, "-raw", raw, "-out", site}
	read := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(site, "data", name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	replay := func() research.CoverageReport {
		t.Helper()
		for _, args := range [][]string{validate, build} {
			if err := run(t.Context(), args, io.Discard, io.Discard); err != nil {
				t.Fatal(err)
			}
		}
		var report research.CoverageReport
		if err := json.Unmarshal(read("paired-coverage.json"), &report); err != nil {
			t.Fatal(err)
		}
		return report
	}
	before := replay()
	study := read("research.json")
	scores := hashTree(t, filepath.Join(site, "data", "runs"))
	for _, r := range before.Expanded {
		if r.Added != 0 || r.Comparison.Paired != 0 {
			t.Fatalf("contact alone supplied a pair: %+v", r)
		}
	}

	const header = "org_id,register_id,evidence_sha256,service_id,mail_for_sha256,valid_from,valid_until,authority_source,attribution_source\n"
	path := filepath.Join(dir, "mail-authorisations.csv")
	permit := func(r orgs.MailEvidence) {
		t.Helper()
		write(t, path, header+fmt.Sprintf("%s,%s,%s,fixture-mail,%x,2025-01-02,2025-01-02,https://example.test/authority,https://example.test/attribution\n",
			r.OrgID, r.RegisterID, orgs.MailEvidenceDigest(r), sha256.Sum256([]byte(domain))))
	}
	permit(review)
	after := replay()
	if after.SchemaVersion != 2 || len(after.Expanded) != len(ids) || len(after.Runs) != len(ids) {
		t.Fatalf("wrong schema or run count: %+v", after)
	}
	for i, r := range after.Expanded {
		if r.RunID != ids[i] || r.Authorised != 1 || r.Comparison.Total != 1 || after.Runs[i].Comparison.NoMail != 1 {
			t.Fatalf("unexpected run or scope: %+v", r)
		}
		if i < 2 && (r.Added != 0 || r.Comparison.Paired != 0) {
			t.Errorf("paired incomplete scan %s", r.RunID)
		}
	}
	last := after.Expanded[2]
	if last.Observed != 1 || last.ObservedServices != 1 || last.SharedPairs != 0 || last.Added != 1 ||
		last.Comparison.Paired != 1 || last.Comparison.Both != 1 || last.Gap != 299 || last.StretchGap != 339 {
		t.Errorf("missing authorised pair: %+v", last)
	}
	if !reflect.DeepEqual(before.Runs, after.Runs) || !bytes.Equal(study, read("research.json")) ||
		!maps.Equal(scores, hashTree(t, filepath.Join(site, "data", "runs"))) || !maps.Equal(original, hashTree(t, raw)) {
		t.Fatal("activating the review changed the baseline, scores or saved observations")
	}

	// A well-formed digest of a different review must not authorise this one.
	published := read("paired-coverage.json")
	review.Source = "https://example.test/other-contact"
	permit(review)
	for _, args := range [][]string{validate, build} {
		if err := run(t.Context(), args, io.Discard, io.Discard); err == nil {
			t.Errorf("%s accepted an authorisation for a different review", args[0])
		}
	}
	if !bytes.Equal(published, read("paired-coverage.json")) {
		t.Fatal("invalid authorisation replaced the published report")
	}
}

func TestSupplementaryRecordIntegrity(t *testing.T) {
	start := time.Date(2025, 1, 2, 13, 0, 0, 500, time.UTC)
	run := scan.StoredRun{Run: result.Run{RunID: result.RunID(start), StartedAt: start, FinishedAt: start.Add(time.Minute), Endpoints: 1},
		Records: []result.Record{{StartedAt: start.Add(-time.Nanosecond)}}}
	approvals := []orgs.MailAuthorisation{{ValidFrom: "2025-01-02", ValidUntil: "2025-01-02"}}
	if validateSupplementaryRun(run, approvals) == nil {
		t.Fatal("accepted record before exact start")
	}
	run.Records = nil
	if validateSupplementaryRun(run, approvals) == nil {
		t.Fatal("accepted incomplete record set")
	}
	if err := validateSupplementaryRun(run, nil); err != nil {
		t.Fatalf("changed legacy path: %v", err)
	}
}
