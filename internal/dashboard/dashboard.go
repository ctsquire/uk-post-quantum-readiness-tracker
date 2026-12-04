// Package dashboard builds the static website from assessed runs. The page
// is plain HTML and CSS with a few lines of script for tooltips; it loads
// nothing from other sites.
package dashboard

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

//go:embed index.html.tmpl
var indexTmpl string

// SectorNames are display names for sector ids.
var SectorNames = map[string]string{
	orgs.SectorBanks:      "Banks and building societies",
	orgs.SectorCentralGov: "Central government departments",
	orgs.SectorNHSTrusts:  "NHS trusts",
	"all":                 "All organisations",
}

var sectorOrder = []string{orgs.SectorBanks, orgs.SectorCentralGov, orgs.SectorNHSTrusts, "all"}

// Options configure links shown on the page.
type Options struct {
	RepoURL string
}

type segment struct {
	Level   int
	Label   string
	Count   int
	Percent float64
}

type sectorBar struct {
	Name     string
	Total    int
	Segments []segment
}

type page struct {
	Opt      Options
	Latest   *assess.RunSummary
	History  []assess.RunSummary
	Bars     []sectorBar
	Levels   []string
	OrgCount int
}

// Build writes index.html and JSON data files into outDir.
func Build(outDir string, runs []assess.RunSummary, opt Options) error {
	if err := os.MkdirAll(filepath.Join(outDir, "data", "runs"), 0o750); err != nil {
		return err
	}
	p := page{Opt: opt, History: runs, Levels: assess.LevelNames}
	if len(runs) > 0 {
		latest := runs[len(runs)-1]
		p.Latest = &latest
		p.OrgCount = len(latest.Orgs)
		p.Bars = bars(latest)
		if err := writeJSON(filepath.Join(outDir, "data", "latest.json"), latest); err != nil {
			return err
		}
	}
	for _, r := range runs {
		if err := writeJSON(filepath.Join(outDir, "data", "runs", r.RunID+".json"), r); err != nil {
			return err
		}
	}
	type histRow struct {
		RunID  string `json:"run_id"`
		Date   string `json:"date"`
		Counts [6]int `json:"level_counts_all"`
	}
	hist := make([]histRow, 0, len(runs))
	for _, r := range runs {
		hist = append(hist, histRow{RunID: r.RunID, Date: r.Date, Counts: r.Counts["all"]})
	}
	if err := writeJSON(filepath.Join(outDir, "data", "history.json"), hist); err != nil {
		return err
	}

	t, err := template.New("index").Funcs(funcs).Parse(indexTmpl)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, p); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(outDir, "index.html"), buf.Bytes(), 0o644) //nolint:gosec // public site
}

func bars(s assess.RunSummary) []sectorBar {
	var out []sectorBar
	for _, sec := range sectorOrder {
		c, ok := s.Counts[sec]
		if !ok {
			continue
		}
		total := 0
		for _, n := range c {
			total += n
		}
		b := sectorBar{Name: SectorNames[sec], Total: total}
		for lvl := 0; lvl <= assess.LevelUnknown; lvl++ {
			label := "No level (couldn't measure)"
			if lvl < assess.LevelUnknown {
				label = fmt.Sprintf("Level %d: %s", lvl, assess.LevelNames[lvl])
			}
			pct := 0.0
			if total > 0 {
				pct = 100 * float64(c[lvl]) / float64(total)
			}
			b.Segments = append(b.Segments, segment{Level: lvl, Label: label, Count: c[lvl], Percent: pct})
		}
		out = append(out, b)
	}
	return out
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644) //nolint:gosec // public data
}

var funcs = template.FuncMap{
	"sector": func(id string) string {
		if n, ok := SectorNames[id]; ok {
			return n
		}
		return id
	},
	"tri": func(s tri.State) string {
		switch s {
		case tri.Yes:
			return "Yes"
		case tri.No:
			return "No"
		case tri.Unknown:
			return "Unknown"
		default:
			return "Unknown"
		}
	},
	"triClass": func(s tri.State) string { return "t-" + s.String() },
	"level": func(o assess.Org) string {
		if o.Level == nil {
			return "No level"
		}
		s := fmt.Sprintf("%d", *o.Level)
		if o.AtLeast {
			s = "≥ " + s
		}
		return s
	},
	"levelNum": func(o assess.Org) int {
		if o.Level == nil {
			return assess.LevelUnknown
		}
		return *o.Level
	},
	"levelName": func(o assess.Org) string {
		if o.Level == nil {
			return "Couldn't measure"
		}
		return assess.LevelNames[*o.Level]
	},
	"pct":  func(f float64) string { return fmt.Sprintf("%.4g", f) },
	"join": strings.Join,
	"pctOf": func(n, total int) string {
		if total == 0 {
			return "0"
		}
		return fmt.Sprintf("%.0f", 100*float64(n)/float64(total))
	},
	"add":   func(a, b int) int { return a + b },
	"webPQ": func(e assess.EdgeStats) int { return e.PQViaCDN + e.PQPlatform + e.PQOwn + e.PQUnknownWho },
	// sitePlatform says when the main website is not the organisation's
	// own: "shared platform" only if it really is shared between listed
	// organisations, otherwise who the list says runs it.
	"sitePlatform": func(o assess.Org) string {
		for _, e := range o.Endpoints {
			if e.Role != "website" {
				continue
			}
			switch {
			case e.Shared:
				return "shared platform"
			case e.Operator != "":
				return "run by " + e.Operator
			}
		}
		return ""
	},
	"siteCDN": func(o assess.Org) string {
		for _, e := range o.Endpoints {
			if e.Role == "website" && e.Terminator.Kind == assess.KindCDN {
				return e.Terminator.Provider
			}
		}
		return ""
	},
}
