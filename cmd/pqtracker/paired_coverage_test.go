package main

import (
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/research"
)

// Replay the same observations before and after adding a reviewed contact.
// Only the evidence summary may change. Neither run measured that service.
func TestPairedCoverageReplay(t *testing.T) {
	list, raw, site := t.TempDir(), t.TempDir(), t.TempDir()
	meta := researchFixture(t, list, raw)
	original := hashTree(t, raw)
	read := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(site, path))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	build := func(history string) research.CoverageReport {
		t.Helper()
		args := []string{"build", "-orgs", list, "-raw", history, "-out", site, "-raw-commit", "history"}
		if err := run(t.Context(), args, io.Discard, io.Discard); err != nil {
			t.Fatal(err)
		}
		var report research.CoverageReport
		if err := json.Unmarshal(read("data/paired-coverage.json"), &report); err != nil {
			t.Fatal(err)
		}
		if report.Build.RawCommit != "history" || report.MethodVersion != research.MethodVersion || report.Target != 300 {
			t.Fatalf("unexpected coverage metadata: %+v", report)
		}
		return report
	}

	before := build(raw)
	if before.Register.Missing != 1 || before.Register.InScope != 1 || len(before.Runs) != 2 {
		t.Fatalf("legacy register or history lost: %+v", before)
	}
	scores := hashTree(t, filepath.Join(site, "data", "runs"))
	study := read("data/research.json")
	evidence := filepath.Join(list, "evidence")
	if err := os.Mkdir(evidence, 0o750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(evidence, "mail.json")
	write(t, path, `[{
		"org_id":"department-for-work-pensions", "category":"shared_national",
		"service":"Example Mail", "source":"https://example.test/contact",
		"reviewed":"2025-12-03", "confidence":"documented",
		"relationship":"The department publishes a contact on the shared service."
	}]`)
	validate := []string{"validate", "-orgs", list}
	if err := run(t.Context(), validate, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	after := build(raw)
	if after.Register.Documented != 1 || after.Register.Missing != 0 || after.Register.InScope != 1 ||
		len(after.Evidence) != 1 || after.Evidence[0].Service != "Example Mail" {
		t.Fatalf("reviewed contact lost or added to scope: %+v", after)
	}
	if !reflect.DeepEqual(before.Runs, after.Runs) || !maps.Equal(scores, hashTree(t, filepath.Join(site, "data", "runs"))) ||
		!bytes.Equal(study, read("data/research.json")) || !maps.Equal(original, hashTree(t, raw)) {
		t.Fatal("adding a contact changed historical measurements, research or assessments")
	}
	old, latest := after.Runs[0], after.Runs[1]
	if old.RunID != researchOldID || old.Comparison.Paired != 0 || old.Gaps.MailOnly != 1 ||
		latest.RunID != meta.RunID || latest.Comparison.Paired != 1 || latest.Comparison.NoMail != 1 ||
		latest.Comparison.Both != 1 || latest.Comparison.BothAllMail != 0 {
		t.Fatalf("same-day scans must stay separate: %+v", after.Runs)
	}

	empty := build(t.TempDir())
	if empty.Runs == nil || len(empty.Runs) != 0 || !reflect.DeepEqual(after.Register, empty.Register) {
		t.Fatalf("empty build must retain the register alone: %+v", empty)
	}
	for _, name := range []string{"paired-coverage.html", "data/paired-coverage.csv"} {
		if b := read(name); len(b) == 0 || bytes.Contains(b, []byte(meta.RunID)) {
			t.Errorf("missing or stale output after empty build: %s", name)
		}
	}

	published := read("data/paired-coverage.json")
	write(t, path, `[{}]`)
	for _, args := range [][]string{validate, {"build", "-orgs", list, "-raw", raw, "-out", site}} {
		if err := run(t.Context(), args, io.Discard, io.Discard); err == nil {
			t.Errorf("%s accepted malformed evidence", args[0])
		}
	}
	if !bytes.Equal(published, read("data/paired-coverage.json")) {
		t.Fatal("invalid evidence replaced the preceding publication")
	}
}
