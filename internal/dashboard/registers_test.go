package dashboard

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/registers"
)

func TestRegisterPublication(t *testing.T) {
	out := t.TempDir()
	if err := os.Mkdir(filepath.Join(out, "data"), 0o750); err != nil {
		t.Fatal(err)
	}
	build := assess.BuildSource{BuildCommit: "abc123", Release: "snapshot"}
	report, err := loadRegisters(registers.Snapshots, build)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeRegisters(out, report); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(out, "registers.html"))
	if err != nil {
		t.Fatal(err)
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
