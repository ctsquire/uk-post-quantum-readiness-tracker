package dashboard

import (
	"encoding/csv"
	"io"
	"strconv"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/research"
)

// writePairedCSV keeps each run's overall comparison and its sectors together.
// Only the overall row has a target. Current contact reviews stay in the JSON.
func writePairedCSV(w io.Writer, report research.CoverageReport) error {
	out := csv.NewWriter(w)
	if err := out.Write([]string{
		"schema_version", "method_version", "run_id", "date", "release", "build_commit", "org_list_commit", "raw_commit",
		"sector", "total", "website_conclusive", "mail_conclusive", "paired", "no_mail", "inconclusive", "target", "gap",
	}); err != nil {
		return err
	}
	b := report.Build
	for _, run := range report.Runs {
		writeRow := func(sector string, c research.Comparison, target, gap string) error {
			return out.Write([]string{
				strconv.Itoa(report.SchemaVersion), csvText(report.MethodVersion), csvText(run.RunID), csvText(run.Date),
				csvText(b.Release), csvText(b.BuildCommit), csvText(b.OrgListCommit), csvText(b.RawCommit),
				csvText(sector), strconv.Itoa(c.Total), strconv.Itoa(c.Website.Yes + c.Website.No),
				strconv.Itoa(c.Mail.Yes + c.Mail.No), strconv.Itoa(c.Paired), strconv.Itoa(c.NoMail),
				strconv.Itoa(c.Inconclusive), target, gap,
			})
		}
		gap := max(0, report.Target-run.Comparison.Paired)
		if err := writeRow("all", run.Comparison, strconv.Itoa(report.Target), strconv.Itoa(gap)); err != nil {
			return err
		}
		for _, sector := range run.Sectors {
			if err := writeRow(sector.ID, sector.Comparison, "", ""); err != nil {
				return err
			}
		}
	}
	out.Flush()
	return out.Error()
}
