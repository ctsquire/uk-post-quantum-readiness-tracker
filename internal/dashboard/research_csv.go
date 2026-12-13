package dashboard

import (
	"encoding/csv"
	"io"
	"strconv"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/research"
)

// writeResearchCSV writes one organisation-level comparison per run, in report order.
// Absent provenance stays blank, distinct from a measured count of zero.
func writeResearchCSV(w io.Writer, report research.Report) error {
	out := csv.NewWriter(w)
	if err := out.Write([]string{
		"method_version", "run_id", "date", "finished_at",
		"scanner_version", "scan_org_list_commit", "release", "build_commit", "org_list_commit", "raw_commit",
		"total", "paired", "both", "website_only", "mail_only", "neither", "no_mail", "inconclusive", "both_all_mail",
		"website_yes", "website_no", "website_unknown", "mail_yes", "mail_no", "mail_unknown",
	}); err != nil {
		return err
	}
	b := report.Build
	for _, run := range report.Runs {
		finished := ""
		if !run.FinishedAt.IsZero() {
			finished = run.FinishedAt.Format(time.RFC3339Nano)
		}
		c := run.Comparison
		if err := out.Write([]string{
			csvText(report.MethodVersion), csvText(run.RunID), csvText(run.Date), finished,
			csvText(run.ScannerVersion), csvText(run.ScanOrgListCommit),
			csvText(b.Release), csvText(b.BuildCommit), csvText(b.OrgListCommit), csvText(b.RawCommit),
			strconv.Itoa(c.Total), strconv.Itoa(c.Paired), strconv.Itoa(c.Both), strconv.Itoa(c.WebsiteOnly),
			strconv.Itoa(c.MailOnly), strconv.Itoa(c.Neither), strconv.Itoa(c.NoMail), strconv.Itoa(c.Inconclusive),
			strconv.Itoa(c.BothAllMail), strconv.Itoa(c.Website.Yes), strconv.Itoa(c.Website.No),
			strconv.Itoa(c.Website.Unknown), strconv.Itoa(c.Mail.Yes), strconv.Itoa(c.Mail.No), strconv.Itoa(c.Mail.Unknown),
		}); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}
