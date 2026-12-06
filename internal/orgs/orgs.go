// Package orgs loads and validates the curated list of organisations.
//
// The list lives in data/organisations/*.json, one file per sector. Every
// organisation must say which official register it came from, and every host
// we scan must say where we found it. Validation is strict: unknown fields,
// missing sources or malformed host names stop the scan rather than being
// silently ignored.
package orgs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// Sector values.
const (
	SectorBanks      = "banks-and-building-societies"
	SectorCentralGov = "central-government"
	SectorNHSTrusts  = "nhs-trusts"
)

var sectors = map[string]bool{SectorBanks: true, SectorCentralGov: true, SectorNHSTrusts: true}

// File is one sector file.
type File struct {
	Sector        string         `json:"sector"`
	Description   string         `json:"description"`
	Organisations []Organisation `json:"organisations"`
}

// Organisation is one entry in the list.
type Organisation struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Register    Register   `json:"register"`
	Endpoints   []Endpoint `json:"endpoints"`
	MailDomains []Domain   `json:"mail_domains"`
	Notes       string     `json:"notes,omitempty"`

	Sector string `json:"-"` // filled in from the file
}

// Register says which official list the organisation came from.
type Register struct {
	Name       string `json:"name"`       // e.g. "GOV.UK organisations API"
	URL        string `json:"url"`        // link to this organisation's entry, or the list
	Identifier string `json:"identifier"` // e.g. GOV.UK slug, FCA firm reference number, NHS ODS code
	Checked    string `json:"checked"`    // YYYY-MM-DD the entry was last checked by a person
}

// Endpoint is one host to scan over HTTPS.
type Endpoint struct {
	Host   string      `json:"host"`
	Role   result.Role `json:"role"`
	Source string      `json:"source"` // URL where this host is published as belonging to the organisation
	// Shared marks a host that more than one listed organisation uses (such
	// as www.gov.uk). A shared host never counts as the organisation's own
	// server when levels are worked out.
	Shared bool `json:"shared,omitempty"`
	// Operator, if set, names who actually runs the host when that is not
	// the organisation itself: a shared platform such as GOV.UK (run by the
	// Government Digital Service) or a hosted service many organisations
	// buy, such as a banking or sign-in platform. Optional. A host with an
	// operator never counts as the organisation's own server. OperatorSource
	// is the public https page that shows who runs it, and is required
	// whenever Operator is set.
	Operator       string `json:"operator,omitempty"`
	OperatorSource string `json:"operator_source,omitempty"`
	// OwnOperatorSource documents who controls TLS configuration for this
	// public endpoint: the organisation or its own corporate group.
	OwnOperatorSource string `json:"own_operator_source,omitempty"`
	Note              string `json:"note,omitempty"`
}

// Domain is a mail domain (the part after @ in the organisation's addresses).
type Domain struct {
	Domain string `json:"domain"`
	Source string `json:"source"`
}

var (
	idRe   = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	hostRe = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)
)

// LoadDir reads and validates every *.json file in dir.
func LoadDir(dir string) ([]Organisation, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		return nil, fmt.Errorf("no organisation files in %s", dir)
	}
	var all []Organisation
	for _, p := range paths {
		b, err := os.ReadFile(p) //nolint:gosec // path comes from our own glob of the data directory
		if err != nil {
			return nil, err
		}
		f, err := Parse(b)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		all = append(all, f.Organisations...)
	}
	if errs := Validate(all); len(errs) > 0 {
		return nil, joinErrs(errs)
	}
	return all, nil
}

// Parse decodes one sector file strictly.
func Parse(b []byte) (File, error) {
	var f File
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return f, err
	}
	if dec.More() {
		return f, fmt.Errorf("trailing data after JSON object")
	}
	if !sectors[f.Sector] {
		return f, fmt.Errorf("unknown sector %q", f.Sector)
	}
	for i := range f.Organisations {
		f.Organisations[i].Sector = f.Sector
	}
	return f, nil
}

// Validate checks every rule and returns all problems found.
func Validate(list []Organisation) []error {
	var errs []error
	ids := map[string]bool{}
	bad := func(o Organisation, format string, a ...any) {
		errs = append(errs, fmt.Errorf("%s: %s", o.ID, fmt.Sprintf(format, a...)))
	}
	for _, o := range list {
		if !idRe.MatchString(o.ID) {
			bad(o, "id must be lower-case words joined by hyphens")
		}
		if ids[o.ID] {
			bad(o, "duplicate id")
		}
		ids[o.ID] = true
		if strings.TrimSpace(o.Name) == "" {
			bad(o, "name is empty")
		}
		if o.Register.Name == "" || o.Register.Identifier == "" {
			bad(o, "register name and identifier are required")
		}
		if !httpsURL(o.Register.URL) {
			bad(o, "register url must be an https URL")
		}
		if _, err := time.Parse("2006-01-02", o.Register.Checked); err != nil {
			bad(o, "register checked must be YYYY-MM-DD")
		}
		websites := 0
		hosts := map[string]bool{}
		for _, e := range o.Endpoints {
			if !hostRe.MatchString(e.Host) {
				bad(o, "invalid host %q (lower-case name only, no scheme or path)", e.Host)
			}
			if hosts[e.Host] {
				bad(o, "host %q listed twice", e.Host)
			}
			hosts[e.Host] = true
			switch e.Role {
			case result.RoleWebsite:
				websites++
			case result.RoleLogin, result.RoleAPI:
			case result.RoleMail:
				bad(o, "host %q: list mail under mail_domains, not endpoints", e.Host)
			default:
				bad(o, "host %q: unknown role %q", e.Host, e.Role)
			}
			if !httpsURL(e.Source) {
				bad(o, "host %q: source must be an https URL showing where the host is published", e.Host)
			}
			switch {
			case strings.TrimSpace(e.Operator) != "" && !httpsURL(e.OperatorSource):
				bad(o, "host %q: operator_source must be an https URL showing who runs the host", e.Host)
			case e.Operator != strings.TrimSpace(e.Operator):
				bad(o, "host %q: operator has leading or trailing spaces", e.Host)
			case strings.TrimSpace(e.Operator) == "" && e.OperatorSource != "":
				bad(o, "host %q: operator_source is set but operator is empty", e.Host)
			}
			if e.OwnOperatorSource != "" {
				if !httpsURL(e.OwnOperatorSource) {
					bad(o, "host %q: own_operator_source must be an https URL showing who controls TLS for the host", e.Host)
				}
				if e.Shared || e.Operator != "" {
					bad(o, "host %q: own_operator_source cannot be used for a shared host or one with a third-party operator", e.Host)
				}
			}
		}
		if websites != 1 {
			bad(o, "exactly one website endpoint is required, found %d", websites)
		}
		for _, d := range o.MailDomains {
			if !hostRe.MatchString(d.Domain) {
				bad(o, "invalid mail domain %q", d.Domain)
			}
			if o.Sector == SectorNHSTrusts && d.Domain == "nhs.net" {
				bad(o, "mail domain %q is the shared NHSmail service", d.Domain)
			}
			if !httpsURL(d.Source) {
				bad(o, "mail domain %q: source must be an https URL", d.Domain)
			}
		}
	}
	// A host used by more than one organisation (such as www.gov.uk) must be
	// marked shared everywhere, so readers are told the result is not
	// specific to one organisation.
	users := map[string][]Organisation{}
	for _, o := range list {
		for _, e := range o.Endpoints {
			users[e.Host] = append(users[e.Host], o)
		}
	}
	hostNames := make([]string, 0, len(users))
	for h := range users {
		hostNames = append(hostNames, h)
	}
	sort.Strings(hostNames)
	for _, host := range hostNames {
		owners := users[host]
		if len(owners) < 2 {
			continue
		}
		for _, o := range owners {
			for _, e := range o.Endpoints {
				if e.Host == host && !e.Shared {
					bad(o, "host %q is used by %d organisations and must be marked \"shared\": true", host, len(owners))
				}
			}
		}
	}
	return errs
}

func httpsURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != ""
}

type multiErr []error

func (m multiErr) Error() string {
	parts := make([]string, len(m))
	for i, e := range m {
		parts[i] = e.Error()
	}
	return strings.Join(parts, "\n")
}

func joinErrs(errs []error) error { return multiErr(errs) }

// ByID indexes a list by id.
func ByID(list []Organisation) map[string]Organisation {
	m := make(map[string]Organisation, len(list))
	for _, o := range list {
		m[o.ID] = o
	}
	return m
}
