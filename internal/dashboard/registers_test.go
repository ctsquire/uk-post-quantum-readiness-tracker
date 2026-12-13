package dashboard

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/registers"
)

func TestFilingMatches(t *testing.T) {
	const sector = "commodity-trading"
	report := registerReport{Registers: []sectorRegister{{
		Sector: sector,
		Decisions: map[string]string{
			"00000001": "pending", "00000002": "excluded", "00000003": "pending",
			"00000004": "pending", "00000005": "excluded", "00000006": "unresolved",
		},
		Filings: map[string]tradingReview{
			"00000001": {Name: "Trading Ltd"}, "00000002": {Name: "Holding Ltd"},
			// No filing for 3, and no decision for 7.
			"00000004": {Name: "Direct Ltd"}, "00000005": {Name: "Enrolled Ltd"},
			"00000006": {Name: "Unresolved Ltd"}, "00000007": {Name: "No decision Ltd"},
		},
	}, {Sector: "manufacturing"}}}
	entries := []directoryEntry{
		{Sector: "manufacturing", Number: "00000001", Group: "Trading"},
		{Sector: sector, Number: "00000004", Group: "Direct"},
		{Sector: sector, Key: "00000005", Source: "https://example.org/", Evidence: "https://example.org/source"},
	}
	want := []filingMatch{
		{filingKey{sector, "00000002"}, "Holding Ltd", "excluded"},
		{filingKey{sector, "00000001"}, "Trading Ltd", "pending"},
	}
	if got := report.filingMatches(entries); !slices.Equal(got, want) {
		t.Fatalf("filing matches = %+v, want %+v", got, want)
	}
}

func TestRegisterPublication(t *testing.T) {
	out := t.TempDir()
	build := assess.BuildSource{BuildCommit: "abc123", Release: "snapshot"}
	visits, err := DailyWebsites()
	if err != nil {
		t.Fatal(err)
	}
	run := assess.RunSummary{RunID: "2026-12-01T030000Z", WebsiteVisits: visits[:1]}
	if err := Build(out, []assess.RunSummary{run}, Options{Build: build}); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(out, "registers.html"))
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "filing-commodity-trading-08177676"
	if bytes.Count(page, []byte(`id="`+anchor+`"`)) != 1 {
		t.Fatal("expected one stable filing target")
	}
	for _, name := range []string{"index.html", "compare.html"} {
		search, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Count(search, []byte(`href="registers.html#`+anchor+`"`)) != 1 ||
			bytes.Contains(search, []byte(`data-number="01170825"`)) ||
			bytes.Contains(search, []byte(`data-number="00525037"`)) {
			t.Errorf("%s: missing filing link or duplicated direct entry", name)
		}
	}
	index, err := os.ReadFile(filepath.Join(out, "data", "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var idx publicIndex
	if err := json.Unmarshal(index, &idx); err != nil {
		t.Fatal(err)
	}
	if row := idx.Latest(); row == nil || row.Sample != len(visits) || row.Visits != 1 || row.Organisations != 0 {
		t.Fatalf("filing search changed measurement counts: %+v", row)
	}
	b, err := os.ReadFile(filepath.Join(out, "data", "registers.json"))
	if err != nil {
		t.Fatal(err)
	}
	var actual registerReport
	if err := json.Unmarshal(b, &actual); err != nil {
		t.Fatal(err)
	}
	sectors := orgs.Sectors()
	if len(sectors) != len(actual.Registers) || actual.Schema != 1 || actual.BuildSource != build {
		t.Fatal("incorrect register coverage or provenance")
	}
	for i, s := range sectors {
		r := actual.Registers[i]
		if err := r.validate(s.ID); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{`<section id="` + s.ID + `"`, "/tree/abc123/registers/" + s.ID + `"`, "sector/" + s.ID + ".html"} {
			if bytes.Count(page, []byte(want)) != 1 {
				t.Errorf("missing or repeated %q", want)
			}
		}
	}
}

func TestRegisterInputs(t *testing.T) {
	var counts registerCounts
	if err := json.Unmarshal([]byte(`{"pending":null}`), &counts); err == nil {
		t.Fatal("null is not zero")
	}
	if _, err := loadRegisters(fstest.MapFS{}, assess.BuildSource{}); err == nil {
		t.Fatal("accepted a missing set of registers")
	}
	for _, mutate := range []func(*sectorRegister){
		func(r *sectorRegister) { r.Sector = "unrecognised" },
		func(r *sectorRegister) { r.Sources[0].URL = "file:///test" },
		func(r *sectorRegister) { r.AsOf = "2026-02-30" },
		func(r *sectorRegister) { r.Counts["pending"] = -1 },
		func(r *sectorRegister) { delete(r.Counts, "excluded") },
		func(r *sectorRegister) { r.Counts["candidates"]++ },
	} {
		report, err := loadRegisters(registers.Snapshots, assess.BuildSource{})
		if err != nil {
			t.Fatal(err)
		}
		r := report.Registers[0]
		id := r.Sector
		mutate(&r)
		if err := r.validate(id); err == nil {
			t.Fatal("accepted inconsistent register evidence")
		}
	}
}
