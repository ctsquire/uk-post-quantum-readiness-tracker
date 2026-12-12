package dashboard

import (
	_ "embed"
	"fmt"
	"html/template"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

//go:embed compare.html.tmpl
var compareTmpl string

// Keep one short label per run for each selectable entry. The browser can
// display any selection offline without loading all the endpoint records.
type comparison struct {
	Latest       *assess.RunSummary
	Directory    []directoryEntry
	CanonicalURL string
	Scans        []string
	History      map[string][]string
}

func comparisonLevel(o assess.Org) string {
	switch {
	case o.NoAddressRecords:
		return "No level · No address records"
	case o.Level == nil:
		return "No level · Unknown"
	case o.AtLeast:
		return fmt.Sprintf("At least level %d", *o.Level)
	default:
		return fmt.Sprintf("Level %d", *o.Level)
	}
}

func comparisonVisit(v result.WebsiteVisit) string {
	switch {
	case !v.Connected:
		return "Unknown · Could not connect"
	case strings.TrimSpace(v.KeyExchange) == "":
		return "Unknown · Key exchange unavailable"
	case assess.HybridKeyExchange(v.KeyExchange):
		return "Hybrid key exchange observed"
	default:
		return "Hybrid key exchange not observed on this visit"
	}
}

func comparisonData(entries []directoryEntry, runs []assess.RunSummary) comparison {
	c := comparison{Directory: entries, CanonicalURL: siteURL + "compare.html", History: make(map[string][]string)}
	if len(runs) == 0 {
		return c
	}
	c.Latest = &runs[len(runs)-1]
	for _, o := range c.Latest.Orgs {
		c.History[o.ID] = make([]string, len(runs))
	}
	for _, entry := range entries {
		c.History["visit:"+entry.identity()] = make([]string, len(runs))
	}
	for i, run := range slices.Backward(runs) {
		col := len(runs) - 1 - i
		c.Scans = append(c.Scans, run.RunID)
		for _, o := range run.Orgs {
			if labels := c.History[o.ID]; labels != nil {
				labels[col] = comparisonLevel(o)
			}
		}
		visits := make(map[string]result.WebsiteVisit, len(run.WebsiteVisits))
		for _, v := range run.WebsiteVisits {
			visits[v.ID] = v
		}
		for _, entry := range entries {
			// A different source page for the same ID is out of scope.
			id := entry.identity()
			label := "No visit recorded for this run"
			if v, ok := visits[id]; ok && v.URL == entry.Source {
				label = comparisonVisit(v)
				if !v.At.IsZero() {
					label += " · " + v.At.UTC().Format("2 Jan 2006 15:04:05 UTC")
				}
			}
			c.History["visit:"+id][col] = label
		}
	}
	return c
}

func writeComparison(outDir string, entries []directoryEntry, runs []assess.RunSummary) error {
	style := strings.SplitN(strings.SplitN(indexTmpl, "<style>", 2)[1], "</style>", 2)[0]
	t, err := template.New("compare").Funcs(funcs).Funcs(template.FuncMap{
		"comparisonLevel": comparisonLevel,
		"visitID":         directoryEntry.identity,
	}).Parse(strings.Replace(compareTmpl, "/* DASHBOARD STYLES */", style, 1) + attributionTmpl)
	if err != nil {
		return err
	}
	return writeHTML(filepath.Join(outDir, "compare.html"), t, comparisonData(entries, runs))
}
