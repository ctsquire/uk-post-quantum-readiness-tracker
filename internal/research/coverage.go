package research

import (
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// BuildCoverage reuses the research comparisons without changing their
// denominator. The second series uses only independently authorised, same-run records.
func BuildCoverage(runs []assess.RunSummary, build assess.BuildSource, list []orgs.Organisation, evidence []orgs.MailEvidence, approvals []orgs.MailAuthorisation, records map[string][]result.Record) CoverageReport {
	report := CoverageReport{
		SchemaVersion: 2, MethodVersion: MethodVersion, Build: build, Target: 300, StretchTarget: 340,
		Expanded: make([]ExpandedRun, 0, len(runs)),
		Register: summariseRegister(list, evidence), Evidence: append([]orgs.MailEvidence{}, evidence...),
		Runs: make([]CoverageRun, 0, len(runs)),
	}
	for _, run := range runs {
		base := CoverageRun{
			RunID: run.RunID, Date: run.Date,
			Comparison: compare(run.Orgs), Sectors: sectors(run.Orgs),
			Causes: causes(run.Orgs), Gaps: gaps(run.Orgs), Infrastructure: dependencies(run.Orgs),
		}
		report.Runs = append(report.Runs, base)
		expanded := expand(run, base, approvals, records[run.RunID])
		expanded.Gap = max(0, report.Target-expanded.Comparison.Paired)
		expanded.StretchGap = max(0, report.StretchTarget-expanded.Comparison.Paired)
		report.Expanded = append(report.Expanded, expanded)
	}
	return report
}
