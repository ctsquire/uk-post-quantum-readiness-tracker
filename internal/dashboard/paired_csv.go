package dashboard

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/research"
)

// writePairedCSV keeps each run's overall comparison and its sectors together.
// Only the overall row has a target. Current contact reviews stay in the JSON.
func writePairedCSV(w io.Writer, report research.CoverageReport) error {
	if len(report.Expanded) != len(report.Runs) {
		return fmt.Errorf("paired coverage has %d runs and %d expanded comparisons", len(report.Runs), len(report.Expanded))
	}
	out := csv.NewWriter(w)
	if err := out.Write([]string{
		"schema_version", "method_version", "run_id", "date", "release", "build_commit", "org_list_commit", "raw_commit",
		"sector", "total", "website_conclusive", "mail_conclusive", "paired", "no_mail", "inconclusive", "target", "gap",
		"expanded_paired", "added", "expanded_gap", "stretch_gap",
	}); err != nil {
		return err
	}
	b := report.Build
	for i, run := range report.Runs {
		expanded := report.Expanded[i]
		if run.RunID != expanded.RunID || len(run.Sectors) != len(expanded.Sectors) {
			return fmt.Errorf("expanded comparison does not match run %q", run.RunID)
		}
		writeRow := func(sector string, c research.Comparison, expandedPaired int) error {
			var target, gap, expandedGap, stretchGap string
			if sector == "all" {
				target = strconv.Itoa(report.Target)
				gap = strconv.Itoa(max(0, report.Target-c.Paired))
				expandedGap = strconv.Itoa(expanded.Gap)
				stretchGap = strconv.Itoa(expanded.StretchGap)
			}
			return out.Write([]string{
				strconv.Itoa(report.SchemaVersion), csvText(report.MethodVersion), csvText(run.RunID), csvText(run.Date),
				csvText(b.Release), csvText(b.BuildCommit), csvText(b.OrgListCommit), csvText(b.RawCommit),
				csvText(sector), strconv.Itoa(c.Total), strconv.Itoa(c.Website.Yes + c.Website.No),
				strconv.Itoa(c.Mail.Yes + c.Mail.No), strconv.Itoa(c.Paired), strconv.Itoa(c.NoMail),
				strconv.Itoa(c.Inconclusive), target, gap,
				strconv.Itoa(expandedPaired), strconv.Itoa(expandedPaired - c.Paired), expandedGap, stretchGap,
			})
		}
		if err := writeRow("all", run.Comparison, expanded.Comparison.Paired); err != nil {
			return err
		}
		paired := make(map[string]int, len(expanded.Sectors))
		for _, sector := range expanded.Sectors {
			paired[sector.ID] = sector.Comparison.Paired
		}
		for _, sector := range run.Sectors {
			n, ok := paired[sector.ID]
			if !ok {
				return fmt.Errorf("no expanded comparison for sector %q in run %q", sector.ID, run.RunID)
			}
			if err := writeRow(sector.ID, sector.Comparison, n); err != nil {
				return err
			}
		}
	}
	out.Flush()
	return out.Error()
}
