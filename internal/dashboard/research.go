package dashboard

import (
	_ "embed"
	"fmt"
	"html/template"
	"path/filepath"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/research"
)

//go:embed research.html.tmpl
var researchTemplate string

//go:embed research_providers.html.tmpl
var researchProviders string

//go:embed research_history.html.tmpl
var researchHistory string

//go:embed research_methods.html.tmpl
var researchMethods string

type researchPage struct {
	Report       research.Report
	Latest       *research.Run
	Opt          Options
	CanonicalURL string
	HasBrief     bool
}

func writeResearch(outDir string, report research.Report, opt Options) error {
	p := researchPage{Report: report, Opt: opt, CanonicalURL: siteURL + "research.html"}
	for _, run := range report.Runs {
		if run.RunID == briefRun {
			p.HasBrief = true
			break
		}
	}
	if n := len(report.Runs); n > 0 {
		p.Latest = &report.Runs[n-1]
	}
	t, err := template.New("research").Funcs(researchFuncs).Parse(
		withDashboardStyles(researchTemplate) + researchProviders + researchHistory + researchMethods)
	if err != nil {
		return err
	}
	return writeHTML(filepath.Join(outDir, "research.html"), t, p)
}

// Bars are decorative. Show a dash in the accompanying text when the
// denominator is zero so that missing evidence never looks like a zero rate.
func researchWidth(n, total int) float64 {
	if total == 0 {
		return 0
	}
	return 100 * float64(n) / float64(total)
}

var researchFuncs = template.FuncMap{
	"sectorName": funcs["sector"],
	"serviceName": func(protocol string) string {
		switch protocol {
		case research.HTTPS:
			return "Main websites"
		case research.SMTP:
			return "Incoming email"
		}
		return protocol
	},
	"recent": func(runs []research.Run) []research.Run {
		return runs[max(0, len(runs)-5):]
	},
	"add":   func(a, b int) int { return a + b },
	"known": func(c research.Counts) int { return c.Yes + c.No },
	"total": func(c research.Counts) int { return c.Yes + c.No + c.Unknown },
	"width": researchWidth,
	"pct": func(n, total int) string {
		if total == 0 {
			return "—"
		}
		return fmt.Sprintf("%.1f%%", researchWidth(n, total))
	},
	"hhi": func(v *float64) string {
		if v == nil {
			return "—"
		}
		return fmt.Sprintf("%.0f", *v)
	},
}
