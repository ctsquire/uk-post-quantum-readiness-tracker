package dashboard

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
)

func TestPublicIndexRetainsBothDenominators(t *testing.T) {
	visits, err := DailyWebsites()
	if err != nil {
		t.Fatal(err)
	}
	total := len(visits)
	visits[0].Connected, visits[0].KeyExchange = true, "X25519MLKEM768"
	visits[1].Connected, visits[1].KeyExchange = true, "X25519"
	visits[2].Connected = true
	visits[4].URL += "?changed"
	visits[5].ID = "superseded"
	one, two, four := 1, 2, 4
	orgs := []assess.Org{
		{ID: "first", Level: &one, AtLeast: true},
		{ID: "second", Level: &two, AtLeast: true},
		{ID: "third", Level: &four},
		{ID: "fourth"},
	}
	runs := []assess.RunSummary{
		{RunID: "2026-01-01T030000Z", Date: "2026-01-01", Orgs: orgs},
		{RunID: "2026-01-02T030000Z", Date: "2026-01-02", Orgs: orgs, WebsiteVisits: visits[:6]},
	}
	dir := t.TempDir()
	for _, history := range [][]assess.RunSummary{runs, nil} {
		if err := Build(dir, history, Options{Build: assess.BuildSource{Release: "test"}}); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(dir, "data", "index.json"))
		if err != nil {
			t.Fatal(err)
		}
		var idx publicIndex
		if err := json.Unmarshal(b, &idx); err != nil {
			t.Fatal(err)
		}
		if idx.SchemaVersion != 1 || idx.Release != "test" || idx.AssessmentSectors != 3 || idx.WebsiteSectors != 12 || idx.Runs == nil || len(idx.Runs) != len(history) {
			t.Fatalf("unexpected index: %+v", idx)
		}
		if len(history) == 0 {
			if idx.Latest() != nil {
				t.Fatal("empty build still has data")
			}
			continue
		}
		old, row := idx.Runs[0], idx.Latest()
		if old.Visits != 0 || old.Sample != total || row.Organisations != 4 || row.Exact != 1 || row.Minimum != 2 || row.Unknown != 1 || row.Level2OrHigher != 2 ||
			row.Sample != total || row.Visits != 4 || row.Hybrid != 1 || row.Other != 1 || row.Inconclusive != 2 {
			t.Fatalf("unexpected rows %+v", idx.Runs)
		}
	}
}

func TestPublicIndexPreservesUnrelatedData(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "data"), 0o750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "data", "index.json")
	if err := os.WriteFile(path, []byte("unrelated"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Build(dir, nil, Options{}); err == nil {
		t.Fatal("accepted unrelated data/index.json")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "unrelated" {
		t.Fatal("changed caller's data")
	}
}
