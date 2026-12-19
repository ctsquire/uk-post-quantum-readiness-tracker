package dashboard

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"slices"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

//go:embed compare.html.tmpl
var compareTmpl string

// Keep one short label per run for each selectable entry. The browser can
// display any selection offline without loading all the endpoint records.
type comparison struct {
	Latest         *assess.RunSummary
	Directory      []directoryEntry
	Filings        []filingMatch
	Sectors        []sectorOption
	CanonicalURL   string
	HistoryVersion string
	Scans          []string
	History        map[string][]string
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
	var counts visitCounts
	return (visitRecord{Visit: &v, Status: counts.add(&v)}).Outcome()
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

func writeComparison(outDir string, c comparison) error {
	// A sibling classic script also works on file://, where fetch may be
	// blocked. Version it by content to keep cached history and labels in sync.
	if c.Latest != nil {
		payload, err := json.Marshal(c.History)
		if err != nil {
			return err
		}
		c.HistoryVersion = fmt.Sprintf("%x", sha256.Sum256(payload))
		script := []byte(fmt.Sprintf("const comparisonVersion = %q;\nconst comparisonHistory = ", c.HistoryVersion))
		script = append(script, payload...)
		script = append(script, ';', '\n')
		if err := os.WriteFile(filepath.Join(outDir, "comparison-history.js"), script, 0o644); err != nil { //nolint:gosec // public history
			return err
		}
	}
	t, err := template.New("compare").Funcs(funcs).Funcs(template.FuncMap{
		"comparisonLevel": comparisonLevel,
		"visitID":         directoryEntry.identity,
	}).Parse(compareTmpl + attributionTmpl + filingsTemplate)
	if err != nil {
		return err
	}
	return writeHTML(filepath.Join(outDir, "compare.html"), t, c)
}
