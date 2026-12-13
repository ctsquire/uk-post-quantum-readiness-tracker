package dashboard

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/research"
)

func pairedRows(t *testing.T, report research.CoverageReport) [][]string {
	t.Helper()
	var buf bytes.Buffer
	if err := writePairedCSV(&buf, report); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestWritePairedCSV(t *testing.T) {
	header := []string{
		"schema_version", "method_version", "run_id", "date", "release", "build_commit", "org_list_commit", "raw_commit",
		"sector", "total", "website_conclusive", "mail_conclusive", "paired", "no_mail", "inconclusive", "target", "gap",
		"expanded_paired", "added", "expanded_gap", "stretch_gap",
	}
	if rows := pairedRows(t, research.CoverageReport{}); len(rows) != 1 || !slices.Equal(rows[0], header) {
		t.Fatalf("empty history should retain only the header, got %q", rows)
	}

	// Two runs on one date reach different totals. Expanded sectors are
	// deliberately reversed so joining them by position would fail the test.
	first := research.Comparison{
		Total: 5, Paired: 1, NoMail: 2, Inconclusive: 2,
		Website: research.Counts{Yes: 2, No: 2, Unknown: 1}, Mail: research.Counts{Yes: 1, No: 1, Unknown: 1},
	}
	second := research.Comparison{
		Total: 5, Paired: 3, NoMail: 2,
		Website: research.Counts{Yes: 3, No: 2}, Mail: research.Counts{No: 3},
	}
	bank := research.Sector{ID: "bank", Comparison: research.Comparison{
		Total: 1, NoMail: 1, Website: research.Counts{Yes: 1},
	}}
	sectors := func(c research.Comparison) []research.Sector {
		c.Total--
		c.NoMail--
		c.Website.Yes--
		return []research.Sector{bank, {ID: "health", Comparison: c}}
	}
	report := research.CoverageReport{
		SchemaVersion: 2, MethodVersion: "test", Target: 3, StretchTarget: 4,
		Build: assess.BuildSource{Release: "v1,dev", BuildCommit: "build", OrgListCommit: "list", RawCommit: "raw"},
		Runs: []research.CoverageRun{
			{RunID: "early", Date: "2026-12-13", Comparison: first, Sectors: sectors(first)},
			{RunID: "late", Date: "2026-12-13", Comparison: second, Sectors: sectors(second)},
		},
		Expanded: []research.ExpandedRun{
			{RunID: "early", Comparison: research.Comparison{Paired: 2}, Added: 1, Gap: 1, StretchGap: 2,
				Sectors: []research.Sector{{ID: "health", Comparison: research.Comparison{Paired: 2}}, bank}},
			{RunID: "late", Comparison: research.Comparison{Paired: 4}, Added: 1,
				Sectors: []research.Sector{{ID: "health", Comparison: research.Comparison{Paired: 4}}, bank}},
		},
	}
	want := [][]string{
		header,
		{"2", "test", "early", "2026-12-13", "v1,dev", "build", "list", "raw", "all", "5", "4", "2", "1", "2", "2", "3", "2", "2", "1", "1", "2"},
		{"2", "test", "early", "2026-12-13", "v1,dev", "build", "list", "raw", "bank", "1", "1", "0", "0", "1", "0", "", "", "0", "0", "", ""},
		{"2", "test", "early", "2026-12-13", "v1,dev", "build", "list", "raw", "health", "4", "3", "2", "1", "1", "2", "", "", "2", "1", "", ""},
		{"2", "test", "late", "2026-12-13", "v1,dev", "build", "list", "raw", "all", "5", "5", "3", "3", "2", "0", "3", "0", "4", "1", "0", "0"},
		{"2", "test", "late", "2026-12-13", "v1,dev", "build", "list", "raw", "bank", "1", "1", "0", "0", "1", "0", "", "", "0", "0", "", ""},
		{"2", "test", "late", "2026-12-13", "v1,dev", "build", "list", "raw", "health", "4", "4", "3", "3", "1", "0", "", "", "4", "1", "", ""},
	}
	if rows := pairedRows(t, report); !slices.EqualFunc(rows, want, slices.Equal[[]string]) {
		t.Fatalf("CSV rows = %q, want %q", rows, want)
	}
}

func TestWritePairedCSVRejectsMismatchedEvidence(t *testing.T) {
	for name, expanded := range map[string][]research.ExpandedRun{
		"missing run":    nil,
		"other run":      {{RunID: "late", Sectors: []research.Sector{{ID: "health"}}}},
		"missing sector": {{RunID: "early"}},
		"other sector":   {{RunID: "early", Sectors: []research.Sector{{ID: "bank"}}}},
	} {
		t.Run(name, func(t *testing.T) {
			report := research.CoverageReport{
				Runs:     []research.CoverageRun{{RunID: "early", Sectors: []research.Sector{{ID: "health"}}}},
				Expanded: expanded,
			}
			if err := writePairedCSV(io.Discard, report); err == nil {
				t.Fatal("accepted mismatched expanded comparisons")
			}
		})
	}
}

func TestWritePairedCSVLiteralText(t *testing.T) {
	report := research.CoverageReport{
		Build:    assess.BuildSource{Release: " +1"},
		Runs:     []research.CoverageRun{{RunID: "=1", Sectors: []research.Sector{{ID: "@name"}}}},
		Expanded: []research.ExpandedRun{{RunID: "=1", Sectors: []research.Sector{{ID: "@name"}}}},
	}
	row := pairedRows(t, report)[2]
	if row[2] != "'=1" || row[4] != "' +1" || row[8] != "'@name" {
		t.Fatalf("unexpected spreadsheet text %q", row)
	}
}

func TestWritePairedCSVFlushError(t *testing.T) {
	r, w := io.Pipe()
	_ = r.Close()
	defer func() { _ = w.Close() }()
	if err := writePairedCSV(w, research.CoverageReport{}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("expected a closed pipe error, got %v", err)
	}
}
