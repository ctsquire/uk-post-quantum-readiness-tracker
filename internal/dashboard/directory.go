package dashboard

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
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

// Enrolled entries come from scripts/enrol_websites.py. Each links a member
// key from data/daily to the official website a public source publishes for
// it. The visited URL is the source; the evidence page records the link.
//
//go:embed enrolled.json
var enrolledJSON []byte

type directoryEntry struct {
	Sector     string `json:"sector"`
	Group      string `json:"group,omitempty"`
	Name       string `json:"name"`
	PlanningID int    `json:"planningID,omitempty"`
	Number     string `json:"number,omitempty"`
	Key        string `json:"key,omitempty"`
	Source     string `json:"source"`
	Evidence   string `json:"evidence,omitempty"`
	Checked    string `json:"checked"`
	Shared     bool   `json:"shared,omitempty"`
	Hostname   string `json:"-"`
	Trading    string `json:"-"`
}

type sectorOption struct {
	orgs.Sector
	Status string
}

var (
	companyNumber = regexp.MustCompile(`^([A-Z]{2}|[0-9]{2})[0-9]{6}$`)
	councilKey    = regexp.MustCompile(`^(planning:[1-9][0-9]*|gss:[A-Z][0-9]{8})$`)
	providerKey   = regexp.MustCompile(`^ukprn:1[0-9]{7}$`)
	insurerKey    = regexp.MustCompile(`^pra-[1-9][0-9]*$`)
)

// Register names an enrolled entry's key in its own scheme, with the public
// record for that identifier where one exists. Reviewed entries use their
// Number or PlanningID instead.
func (c directoryEntry) Register() (label, link string) {
	switch {
	case companyNumber.MatchString(c.Key):
		return "Companies House " + c.Key, "https://find-and-update.company-information.service.gov.uk/company/" + c.Key
	case strings.HasPrefix(c.Key, "planning:"):
		id := strings.TrimPrefix(c.Key, "planning:")
		return "Planning Data entity " + id, "https://www.planning.data.gov.uk/entity/" + id
	case strings.HasPrefix(c.Key, "gss:"):
		return "GSS code " + strings.TrimPrefix(c.Key, "gss:"), ""
	case strings.HasPrefix(c.Key, "ukprn:"):
		return "UKPRN " + strings.TrimPrefix(c.Key, "ukprn:"), ""
	}
	return c.Key, ""
}

// RegisterLabel and RegisterLink expose Register to templates.
func (c directoryEntry) RegisterLabel() string { label, _ := c.Register(); return label }

// RegisterLink is empty when the identifier has no public record page.
func (c directoryEntry) RegisterLink() string { _, link := c.Register(); return link }

// DailyWebsites returns the reviewed links and identities, without any results.
func DailyWebsites() ([]result.WebsiteVisit, error) {
	entries, _, err := allEntries()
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
	if c.Key != "" || c.Evidence != "" {
		return c.enrolledIdentity()
	}
	if c.Shared {
		return ""
	}
	if c.Sector == "local-government" {
		if c.PlanningID > 0 && c.Number == "" && c.Group == "" {
			return fmt.Sprintf("planning:%d", c.PlanningID)
		}
	} else if c.PlanningID == 0 && companyNumber.MatchString(c.Number) && strings.TrimSpace(c.Group) != "" {
		return c.Number
	}
	return ""
}

// Enrolled entries carry the member key itself, namespaced so identifiers
// from different schemes never collide, and a public HTTPS evidence page.
// Insurers are keyed by their PRA/FCA firm reference number (pra-<FRN>).
func (c directoryEntry) enrolledIdentity() string {
	if c.Group != "" || c.Number != "" || c.PlanningID != 0 || result.WebsiteHostname(c.Evidence) == "" {
		return ""
	}
	if u, err := url.Parse(c.Source); err != nil || u.Path != "/" || u.RawQuery != "" || u.Port() != "" {
		return ""
	}
	switch {
	case c.Sector == "local-government" && councilKey.MatchString(c.Key),
		c.Sector == "education" && providerKey.MatchString(c.Key),
		c.Sector == "insurance" && insurerKey.MatchString(c.Key),
		c.Sector != "local-government" && c.Sector != "education" && companyNumber.MatchString(c.Key):
		return c.Key
	}
	return ""
}

func decodeList[T any](data []byte, name string, allowEmpty bool) ([]T, error) {
	var entries []T
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&entries); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) || entries == nil || (len(entries) == 0 && !allowEmpty) {
		return nil, fmt.Errorf("%s: expected a single non-empty array", name)
	}
	return entries, nil
}

// allEntries returns the hand-reviewed directory followed by enrolled websites.
func allEntries() ([]directoryEntry, []sectorOption, error) {
	return directoryWith(directoryJSON, enrolledJSON)
}

func directory(data []byte) ([]directoryEntry, []sectorOption, error) {
	return directoryWith(data, []byte("[]"))
}

func directoryWith(data, enrolled []byte) ([]directoryEntry, []sectorOption, error) {
	entries, err := decodeList[directoryEntry](data, "organisation directory", false)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range entries {
		if c.Key != "" || c.Evidence != "" {
			return nil, nil, fmt.Errorf("reviewed directory entry %q has enrolment fields", c.Name)
		}
	}
	extra, err := decodeList[directoryEntry](enrolled, "enrolled websites", true)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range extra {
		if c.Key == "" || c.Evidence == "" {
			return nil, nil, fmt.Errorf("enrolled website %q lacks a key or evidence", c.Name)
		}
	}
	entries = append(entries, extra...)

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
