package research

import (
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
)

// BuildCoverage reuses the research comparisons without changing their
// denominator. Supplementary evidence is never an input to a run calculation.
func BuildCoverage(runs []assess.RunSummary, build assess.BuildSource, list []orgs.Organisation, evidence []orgs.MailEvidence) CoverageReport {
	report := CoverageReport{
		SchemaVersion: 1, MethodVersion: MethodVersion, Build: build, Target: 300,
		Register: summariseRegister(list, evidence), Evidence: append([]orgs.MailEvidence{}, evidence...),
		Runs: make([]CoverageRun, 0, len(runs)),
	}
	for _, run := range runs {
		report.Runs = append(report.Runs, CoverageRun{
			RunID: run.RunID, Date: run.Date,
			Comparison: compare(run.Orgs), Sectors: sectors(run.Orgs),
			Gaps: gaps(run.Orgs), Infrastructure: dependencies(run.Orgs),
		})
	}
	return report
}
