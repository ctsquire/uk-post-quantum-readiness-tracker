package dashboard

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"maps"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/registers"
)

//go:embed registers.html.tmpl
var registerTemplate string

//go:embed filings.html.tmpl
var filingsTemplate string

type registerSource struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Counts must distinguish a missing classification from a known zero.
type registerCounts map[string]int

func (c *registerCounts) UnmarshalJSON(data []byte) error {
	var values map[string]*int
	if err := json.Unmarshal(data, &values); err != nil {
		return err
	}
	*c = make(registerCounts, len(values))
	for k, n := range values {
		if n == nil {
			return fmt.Errorf("null classification count %q", k)
		}
		(*c)[k] = *n
	}
	return nil
}

type tradingReview struct {
	Name      string `json:"name"`
	Finding   string `json:"finding"`
	PeriodEnd string `json:"period_end"`
	URL       string `json:"url"`
}

type sectorRegister struct {
	Decisions   map[string]string        `json:"review_states,omitempty"`
	Filings     map[string]tradingReview `json:"filings,omitempty"`
	Schema      int                      `json:"schema_version"`
	Sector      string                   `json:"sector"`
	AsOf        string                   `json:"as_of"`
	Scope       string                   `json:"scope"`
	Limitations string                   `json:"limitations"`
	Sources     []registerSource         `json:"sources"`
	Counts      registerCounts           `json:"counts"`
	Evidence    string                   `json:"evidence"`
}

type registerReport struct {
	assess.BuildSource
	Schema    int              `json:"schema_version"`
	Registers []sectorRegister `json:"registers"`
}

func (r sectorRegister) FilingNumbers() []string {
	numbers := slices.Sorted(maps.Keys(r.Filings))
	sortByName(numbers, func(number string) string { return r.Filings[number].Name })
	return numbers
}

type filingKey struct {
	Sector, Number string
}

type filingMatch struct {
	filingKey
	Name, Decision string
}

func filingID(sector, number string) string {
	return "filing-" + sector + "-" + number
}

// Only individual filing reviews can supply a fallback. A directory entry
// takes precedence even when the latest run has no visit for its URL.
func (report registerReport) filingMatches(entries []directoryEntry) []filingMatch {
	represented := make(map[filingKey]bool)
	for _, entry := range entries {
		represented[filingKey{entry.Sector, entry.identity()}] = true
	}
	var matches []filingMatch
	for _, r := range report.Registers {
		for _, number := range r.FilingNumbers() {
			key := filingKey{r.Sector, number}
			review, decision := r.Filings[number], r.Decisions[number]
			if represented[key] || review.Name == "" || (decision != "pending" && decision != "excluded") {
				continue
			}
			matches = append(matches, filingMatch{key, review.Name, decision})
		}
	}
	return matches
}

func (r sectorRegister) validate(id string) error {
	if r.Schema != 1 || r.Sector != id || strings.TrimSpace(r.Scope) == "" || strings.TrimSpace(r.Limitations) == "" || len(r.Sources) == 0 {
		return fmt.Errorf("incomplete register description for %s", id)
	}
	if _, err := time.Parse(time.DateOnly, r.AsOf); err != nil {
		return fmt.Errorf("register %s: %w", id, err)
	}
	for _, s := range r.Sources {
		u, err := url.Parse(s.URL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || strings.TrimSpace(s.Name) == "" {
			return fmt.Errorf("invalid register source for %s", id)
		}
	}
	remaining, ok := r.Counts["candidates"]
	if !ok || remaining < 0 {
		return fmt.Errorf("invalid candidate count for %s", id)
	}
	for _, k := range []string{"included", "pending", "excluded", "unresolved"} {
		n, exists := r.Counts[k]
		if !exists || n < 0 || n > remaining {
			return fmt.Errorf("invalid %s count for %s", k, id)
		}
		remaining -= n
	}
	if remaining != 0 {
		return fmt.Errorf("unaccounted candidates in %s", id)
	}
	return nil
}

func loadRegisters(files fs.FS, build assess.BuildSource) (registerReport, error) {
	report := registerReport{Schema: 1, BuildSource: build}
	revision := build.BuildCommit
	if revision == "" {
		revision = "main"
	}
	sectors := orgs.Sectors()
	paths, err := fs.Glob(files, "*/manifest.json")
	if err != nil || len(paths) != len(sectors) {
		return report, fmt.Errorf("expected %d sector manifests, found %d", len(sectors), len(paths))
	}
	for _, sector := range sectors {
		b, err := fs.ReadFile(files, sector.ID+"/manifest.json")
		if err != nil {
			return report, err
		}
		var r sectorRegister
		if err := json.Unmarshal(b, &r); err != nil {
			return report, fmt.Errorf("register %s: %w", sector.ID, err)
		}
		if err := r.validate(sector.ID); err != nil {
			return report, err
		}
		r.Filings = nil
		if sector.ID == "commodity-trading" {
			if err := json.Unmarshal(registers.TradingReviews, &r.Filings); err != nil {
				return report, err
			}
			if len(r.Filings) == 0 || len(r.Decisions) != len(r.Filings) {
				return report, fmt.Errorf("no commodity trading reviews")
			}
			for key, review := range r.Filings {
				switch r.Decisions[key] {
				case "included", "excluded", "unresolved", "pending", "outside-screen":
				default:
					return report, fmt.Errorf("invalid review decision for %s", key)
				}
				if !companyNumber.MatchString(key) || review.Name == "" || review.Finding == "" ||
					!strings.HasPrefix(review.URL, "https://find-and-update.company-information.service.gov.uk/company/"+key+"/filing-history/") {
					return report, fmt.Errorf("invalid company filing for %s", key)
				}
			}
		}
		r.Evidence = "https://github.com/ctsquire/uk-post-quantum-readiness-tracker/tree/" + revision + "/registers/" + sector.ID
		report.Registers = append(report.Registers, r)
	}
	return report, nil
}

// Only the hand-reviewed pilot entries carry a Number. Enrolments use
// separate keys and a shared group name never establishes a match.
func (report registerReport) labelTradingPilot(entries []directoryEntry) {
	for _, r := range report.Registers {
		if r.Sector != "commodity-trading" {
			continue
		}
		for i, entry := range entries {
			if decision, ok := r.Decisions[entry.Number]; ok && entry.Sector == r.Sector {
				entries[i].Trading = fmt.Sprintf("Review · %s · %s. %s",
					r.AsOf, decision, r.Filings[entry.Number].Finding)
			}
		}
	}
}

func writeRegisters(out string, report registerReport) error {
	if err := writeJSON(filepath.Join(out, "data", "registers.json"), report); err != nil {
		return err
	}
	t, err := template.New("registers").Funcs(funcs).Parse(withDashboardStyles(registerTemplate))
	if err != nil {
		return err
	}
	return writeHTML(filepath.Join(out, "registers.html"), t, report)
}
