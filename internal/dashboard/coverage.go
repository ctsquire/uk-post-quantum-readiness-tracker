package dashboard

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"path/filepath"
	"sort"
	"time"

	registers "github.com/ctsquire/uk-post-quantum-readiness-tracker/data/coverage"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
)

//go:embed coverage.html.tmpl
var coverageTemplate string

type coverageMember struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	TrackerID string `json:"tracker_id,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

type cohort struct {
	Sector     string           `json:"sector"`
	Nation     string           `json:"nation"`
	Scope      string           `json:"scope"`
	AsOf       string           `json:"as_of"`
	Source     string           `json:"source"`
	Bounded    bool             `json:"complete"`
	Note       string           `json:"note"`
	Members    []coverageMember `json:"members"`
	ReviewBy   string           `json:"review_by"`
	Eligible   *int             `json:"eligible"`
	Included   int              `json:"included"`
	Assessed   int              `json:"assessed"`
	Websites   int              `json:"website"`
	Excluded   int              `json:"excluded"`
	Pending    int              `json:"pending"`
	Exact      int              `json:"exact"`
	Minimum    int              `json:"minimum"`
	Unknown    int              `json:"unknown"`
	Visits     int              `json:"recorded"`
	Conclusive int              `json:"conclusive"`
}

type coverageReport struct {
	assess.BuildSource
	Schema    int      `json:"schema_version"`
	Collected bool     `json:"visits_collected"`
	RunID     string   `json:"run_id,omitempty"`
	Cohorts   []cohort `json:"cohorts"`
}

func (c *cohort) count(levels map[string]string, outcomes map[string]string) error {
	day, err := time.Parse(time.DateOnly, c.AsOf)
	if err != nil {
		return err
	}
	c.ReviewBy = day.AddDate(0, 0, 90).Format(time.DateOnly)
	for _, m := range c.Members {
		switch m.Status {
		case "excluded":
			c.Excluded++
		case "pending":
			c.Pending++
		case "assessed":
			c.Assessed++
			switch levels[m.TrackerID] {
			case "exact":
				c.Exact++
			case "minimum":
				c.Minimum++
			default:
				c.Unknown++
			}
		case "website":
			c.Websites++
			switch outcomes[m.TrackerID] {
			case "hybrid", "non_hybrid":
				c.Conclusive++
				c.Visits++
			case "unknown":
				c.Visits++
			}
		default:
			return fmt.Errorf("invalid membership status %q", m.Status)
		}
	}
	c.Included = c.Assessed + c.Websites
	if c.Bounded {
		eligible := c.Included + c.Pending
		c.Eligible = &eligible
	}
	return nil
}

func writeCoverage(out string, p page) error {
	report := coverageReport{BuildSource: p.Opt.Build, Schema: 1}
	levels, outcomes := map[string]string{}, map[string]string{}
	if p.Latest != nil {
		report.RunID = p.Latest.RunID
		report.Collected = len(p.Latest.WebsiteVisits) > 0
		for _, o := range p.Latest.Orgs {
			if o.Level != nil {
				levels[o.ID] = "exact"
				if o.AtLeast {
					levels[o.ID] = "minimum"
				}
			}
		}
		for _, e := range p.Directory {
			outcomes[e.ID] = e.Latest.Status
		}
	}
	files, err := registers.Files.ReadDir(".")
	if err != nil {
		return err
	}
	for _, f := range files {
		data, err := registers.Files.ReadFile(f.Name())
		if err != nil {
			return err
		}
		var snapshot coverageReport
		if err := json.Unmarshal(data, &snapshot); err != nil {
			return err
		}
		if snapshot.Schema != 1 || len(snapshot.Cohorts) == 0 {
			return fmt.Errorf("invalid coverage snapshot %s", f.Name())
		}
		for _, c := range snapshot.Cohorts {
			if err := c.count(levels, outcomes); err != nil {
				return err
			}
			report.Cohorts = append(report.Cohorts, c)
		}
	}
	sort.SliceStable(report.Cohorts, func(i, j int) bool {
		a, b := report.Cohorts[i], report.Cohorts[j]
		if a.Sector != b.Sector {
			return a.Sector < b.Sector
		}
		return a.Nation < b.Nation
	})
	if err := writeJSON(filepath.Join(out, "data", "coverage.json"), report); err != nil {
		return err
	}
	for _, cohort := range report.Cohorts {
		sortByName(cohort.Members, func(m coverageMember) string { return m.Name })
	}
	t, err := template.New("coverage").Funcs(funcs).Parse(withDashboardStyles(coverageTemplate))
	if err != nil {
		return err
	}
	return writeHTML(filepath.Join(out, "coverage.html"), t, report)
}
