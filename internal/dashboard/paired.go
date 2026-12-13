package dashboard

import (
	_ "embed"
	"html/template"
	"path/filepath"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/research"
)

//go:embed paired.html.tmpl
var pairedTemplate string

//go:embed paired_history.html.tmpl
var pairedHistory string

//go:embed paired_expanded.html.tmpl
var pairedExpanded string

type pairedPage struct {
	Report              research.CoverageReport
	Latest              *research.CoverageRun
	Expanded            *research.ExpandedRun
	Opt                 Options
	CanonicalURL        string
	Names               map[string]string
	Specific, Published int
}

func writePairedCoverage(outDir string, report research.CoverageReport, opt Options) error {
	const name = "paired-coverage.html"
	names := make(map[string]string, len(opt.Register))
	for _, o := range opt.Register {
		names[o.ID] = o.Name
	}
	opt.Register = nil
	p := pairedPage{Report: report, Opt: opt, CanonicalURL: siteURL + name, Names: names}
	for _, review := range report.Evidence {
		switch review.Category {
		case "organisation_specific":
			p.Specific++
		case "published_contact":
			p.Published++
		}
	}
	if n := len(report.Runs); n > 0 {
		p.Latest = &report.Runs[n-1]
		if len(report.Expanded) == n && report.Expanded[n-1].RunID == p.Latest.RunID {
			p.Expanded = &report.Expanded[n-1]
		}
	}
	t, err := template.New("paired").Funcs(researchFuncs).Funcs(template.FuncMap{
		"recentCoverage": func(runs []research.CoverageRun) []research.CoverageRun {
			return runs[max(0, len(runs)-7):]
		},
		"gap":      func(target, count int) int { return max(0, target-count) },
		"category": mailCategory,
	}).Parse(withDashboardStyles(pairedTemplate) + pairedHistory + pairedExpanded)
	if err != nil {
		return err
	}
	return writeHTML(filepath.Join(outDir, name), t, p)
}

func mailCategory(category string) string {
	switch category {
	case "shared_national":
		return "Shared national platform"
	case "commercial":
		return "Commercially hosted"
	case "group":
		return "Group contact"
	case "organisation_specific":
		return "Organisation-specific"
	case "published_contact":
		return "Published contact only"
	default:
		return "Unverified"
	}
}
