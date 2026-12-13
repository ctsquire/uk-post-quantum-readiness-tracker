package dashboard

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/research"
)

func researchRows(t *testing.T, report research.Report) [][]string {
	t.Helper()
	var buf bytes.Buffer
	if err := writeResearchCSV(&buf, report); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestWriteResearchCSV(t *testing.T) {
	header := []string{
		"method_version", "run_id", "date", "finished_at",
		"scanner_version", "scan_org_list_commit", "release", "build_commit", "org_list_commit", "raw_commit",
		"total", "paired", "both", "website_only", "mail_only", "neither", "no_mail", "inconclusive", "both_all_mail",
		"website_yes", "website_no", "website_unknown", "mail_yes", "mail_no", "mail_unknown",
	}
	if rows := researchRows(t, research.Report{}); len(rows) != 1 || !slices.Equal(rows[0], header) {
		t.Fatalf("empty history should retain only the header, got %q", rows)
	}
	report := research.Report{
		MethodVersion: "test-version",
		Build: assess.BuildSource{
			Release: "release,1", BuildCommit: "build", OrgListCommit: "current", RawCommit: "raw",
		},
		Runs: []research.Run{
			{RunID: "early", Date: "2026-12-13", Comparison: research.Comparison{
				Total: 1, NoMail: 1, Website: research.Counts{Yes: 1},
			}},
			{
				RunID: "late", Date: "2026-12-13", FinishedAt: time.Date(2026, 12, 13, 9, 8, 7, 123, time.UTC),
				ScanSource: assess.ScanSource{ScannerVersion: "v2", ScanOrgListCommit: "original"},
				Comparison: research.Comparison{
					Total: 36, Paired: 22, Both: 5, WebsiteOnly: 7, MailOnly: 2, Neither: 8,
					NoMail: 11, Inconclusive: 3, BothAllMail: 4,
					Website: research.Counts{Yes: 16, No: 14, Unknown: 6}, Mail: research.Counts{Yes: 7, No: 15, Unknown: 3},
				},
			},
		},
	}
	want := [][]string{
		header,
		{"test-version", "early", "2026-12-13", "", "", "", "release,1", "build", "current", "raw",
			"1", "0", "0", "0", "0", "0", "1", "0", "0", "1", "0", "0", "0", "0", "0"},
		{"test-version", "late", "2026-12-13", "2026-12-13T09:08:07.000000123Z", "v2", "original", "release,1", "build", "current", "raw",
			"36", "22", "5", "7", "2", "8", "11", "3", "4", "16", "14", "6", "7", "15", "3"},
	}
	if rows := researchRows(t, report); !slices.EqualFunc(rows, want, slices.Equal[[]string]) {
		t.Fatalf("CSV rows = %q, want %q", rows, want)
	}
}

func TestWriteResearchCSVLiteralText(t *testing.T) {
	report := research.Report{
		MethodVersion: "1",
		Build:         assess.BuildSource{Release: " +1", BuildCommit: "\t-sum", OrgListCommit: "@value"},
		Runs:          []research.Run{{RunID: "\uFEFF=1", ScanSource: assess.ScanSource{ScannerVersion: "  safe"}}},
	}
	want := []string{"1", "'\uFEFF=1", "", "", "  safe", "", "' +1", "'\t-sum", "'@value", ""}
	if row := researchRows(t, report)[1]; !slices.Equal(row[:len(want)], want) {
		t.Fatalf("unexpected metadata %q", row)
	}
}

func TestWriteResearchCSVFlushError(t *testing.T) {
	r, w := io.Pipe()
	_ = r.Close()
	defer func() { _ = w.Close() }()
	if err := writeResearchCSV(w, research.Report{}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("expected a closed pipe error, got %v", err)
	}
}
