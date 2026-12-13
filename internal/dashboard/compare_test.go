package dashboard

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
)

func TestComparisonHistory(t *testing.T) {
	entries, _, err := directory(directoryJSON)
	if err != nil {
		t.Fatal(err)
	}
	visits, err := DailyWebsites()
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 1, 4, 1, 0, 0, time.FixedZone("UTC+1", 3600))
	visits[0].Connected, visits[0].KeyExchange, visits[0].At = true, "X25519MLKEM768", at
	visits[1].Connected, visits[1].KeyExchange = true, "X25519"
	visits[2].Connected = true
	visits[4].URL += "?old"
	visits[5].ID = "different"
	const older = "2026-12-01T030000Z"
	const newer = "2026-12-02T030000Z"
	zero, two := 0, 2
	runs := []assess.RunSummary{
		{RunID: older, Orgs: []assess.Org{{ID: "bank", Level: &zero}}, WebsiteVisits: visits[:6]},
		{RunID: newer, Orgs: []assess.Org{{ID: "bank", Level: &two, AtLeast: true},
			{ID: "unknown"}, {ID: "missing", NoAddressRecords: true}}},
	}
	c := comparisonData(entries, runs)
	if !slices.Equal(c.Scans, []string{newer, older}) || len(c.History) != len(entries)+3 {
		t.Fatalf("unexpected scan order or entry count: %v, %d", c.Scans, len(c.History))
	}
	for id, want := range map[string][]string{
		"bank":    {"At least level 2", "Level 0"},
		"unknown": {"No level · Unknown", ""},
		"missing": {"No level · No address records", ""},
	} {
		if !slices.Equal(c.History[id], want) {
			t.Errorf("%s: got %q, want %q", id, c.History[id], want)
		}
	}
	const absent = "No visit recorded for this run"
	for i, want := range []string{
		"Hybrid key exchange observed · 1 Dec 2026 03:01:00 UTC",
		"Hybrid key exchange not observed on this visit",
		"Unknown · Key exchange unavailable",
		"Unknown · Could not connect",
		absent, // different source page
		absent, // different identity
	} {
		got := c.History["visit:"+entries[i].identity()]
		if !slices.Equal(got, []string{absent, want}) {
			t.Errorf("entry %d: got %q, want missing then %q", i, got, want)
		}
	}
}

func TestComparisonPublish(t *testing.T) {
	entries, _, err := allEntries()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "compare.html")
	run := assess.RunSummary{RunID: "2026-12-01T030000Z", Orgs: []assess.Org{
		{ID: "example", Name: `Example </script><script> & "test"`, Level: new(int)},
	}}
	build := func(runs ...assess.RunSummary) string {
		t.Helper()
		if err := Build(dir, runs, Options{}); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if html := build(run); strings.Contains(html, run.Orgs[0].Name) ||
		!strings.Contains(html, "Level 0") || strings.Count(html, `data-id="visit:`) != len(entries) {
		t.Fatal("expected escaped name, level zero and all website examples")
	}
	if html := build(); !strings.Contains(html, "No scans have run yet") || strings.Contains(html, "example.html") {
		t.Fatal("empty rebuild retained previous comparison")
	}
	if err := os.WriteFile(path, []byte("unrelated"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Build(dir, []assess.RunSummary{run}, Options{}); err == nil {
		t.Fatal("unexpectedly replaced unrelated compare.html")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "unrelated" {
		t.Fatalf("unrelated page changed: %q, %v", data, err)
	}
}
