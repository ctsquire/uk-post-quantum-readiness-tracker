package dashboard

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// Each public evidence link is also the exact URL for a daily website visit.
//
//go:embed directory.json
var directoryJSON []byte

type directoryEntry struct {
	Sector     string `json:"sector"`
	Group      string `json:"group,omitempty"`
	Name       string `json:"name"`
	PlanningID int    `json:"planningID,omitempty"`
	Number     string `json:"number,omitempty"`
	Source     string `json:"source"`
	Checked    string `json:"checked"`
	Hostname   string `json:"-"`
}

type sectorOption struct {
	orgs.Sector
	Status string
}

var companyNumber = regexp.MustCompile(`^([A-Z]{2}|[0-9]{2})[0-9]{6}$`)

// DailyWebsites returns the reviewed links and identities, without any results.
func DailyWebsites() ([]result.WebsiteVisit, error) {
	entries, _, err := directory(directoryJSON)
	if err != nil {
		return nil, err
	}
	sites := make([]result.WebsiteVisit, 0, len(entries))
	for _, c := range entries {
		sites = append(sites, result.WebsiteVisit{ID: c.identity(), URL: c.Source})
	}
	return sites, nil
}

func (c visitRecord) Outcome() string {
	v := c.Visit
	switch {
	case c.Status == "missing":
		return "No visit recorded for this run"
	case c.Status == "unknown" && !v.Connected:
		return "Unknown · Could not connect"
	case c.Status == "unknown":
		return "Unknown · Key exchange unavailable"
	case c.Status == "hybrid":
		return "Hybrid key exchange observed"
	default:
		return "Hybrid key exchange not observed on this visit"
	}
}

// English councils have a Planning Data entity ID. Companies and LLPs
// have a Companies House number and an associated group or brand.
func (c directoryEntry) identity() string {
	if c.Sector == "local-government" {
		if c.PlanningID > 0 && c.Number == "" && c.Group == "" {
			return fmt.Sprintf("planning:%d", c.PlanningID)
		}
	} else if c.PlanningID == 0 && companyNumber.MatchString(c.Number) && strings.TrimSpace(c.Group) != "" {
		return c.Number
	}
	return ""
}

func directory(data []byte) ([]directoryEntry, []sectorOption, error) {
	var entries []directoryEntry
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&entries); err != nil {
		return nil, nil, fmt.Errorf("organisation directory: %w", err)
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) || len(entries) == 0 {
		return nil, nil, fmt.Errorf("expected a single non-empty directory array")
	}

	status := map[string]string{}
	for _, s := range orgs.Sectors() {
		status[s.ID] = "Planned"
		if s.Assessed {
			status[s.ID] = "Measured"
		}
	}
	seen := map[string]bool{}
	for i, c := range entries {
		id := c.identity()
		host := result.WebsiteHostname(c.Source)
		_, dateErr := time.Parse("2006-01-02", c.Checked)
		if host == "" || dateErr != nil ||
			strings.TrimSpace(c.Name) == "" || id == "" ||
			seen[id] || status[c.Sector] == "" || status[c.Sector] == "Measured" {
			return nil, nil, fmt.Errorf("invalid or duplicate directory entry %q in sector %q", c.Name, c.Sector)
		}
		entries[i].Hostname = host
		seen[id] = true
		status[c.Sector] = "Website visits only"
	}
	var options []sectorOption
	for _, s := range orgs.Sectors() {
		options = append(options, sectorOption{s, status[s.ID]})
	}
	return entries, options, nil
}
