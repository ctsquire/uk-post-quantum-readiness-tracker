// Package nhsimport builds review candidates from NHS Organisation Data Service records.
package nhsimport

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

const base = "https://directory.spineservices.nhs.uk/ORD/2-0-0/organisations"
const listURL = base + "?PrimaryRoleId=RO197&Status=Active&Limit=1000"

type record struct {
	Organisation struct {
		Name  string
		OrgID struct {
			Extension string `json:"extension"`
		} `json:"OrgId"`
		Date     []struct{ Type, End string }
		GeoLoc   struct{ Location struct{ Country string } }
		Contacts struct {
			Contact []struct{ Type, Value string }
		}
		Succs struct {
			Succ []struct {
				Type   string
				Target struct {
					OrgID struct {
						Extension string `json:"extension"`
					} `json:"OrgId"`
				}
			}
		}
	}
}
type listResponse struct {
	Organisations []struct {
		OrgID string `json:"OrgId"`
	}
}
type ended struct {
	Code       string   `json:"code"`
	Name       string   `json:"name"`
	LegalEnd   string   `json:"legal_end,omitempty"`
	Successors []string `json:"successors"`
}
type difference struct {
	Code   string   `json:"code"`
	Name   string   `json:"name"`
	Listed []string `json:"listed"`
	ODS    string   `json:"ods"`
}

// Report contains candidates and differences for a person to check.
type Report struct {
	New      []orgs.Organisation `json:"new"`
	Ended    []ended             `json:"ended"`
	Websites []difference        `json:"website_differences"`
}

var codePattern = regexp.MustCompile(`^[A-Z0-9]+$`)
var nonID = regexp.MustCompile(`[^a-z0-9]+`)

func get(ctx context.Context, client *http.Client, address string, dest any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "uk-post-quantum-readiness-tracker (https://github.com/ctsquire/uk-post-quantum-readiness-tracker)")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %s", address, resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(dest); err != nil {
		return fmt.Errorf("%s: %w", address, err)
	}
	return nil
}

func pause(ctx context.Context, gap time.Duration) error {
	timer := time.NewTimer(gap)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Run fetches ODS sequentially and compares it with the curated file. It never writes the file.
func Run(ctx context.Context, client *http.Client, path string, today time.Time, gap time.Duration) (Report, error) {
	var report = Report{New: []orgs.Organisation{}, Ended: []ended{}, Websites: []difference{}}
	data, err := os.ReadFile(path) // #nosec G304 -- caller selects the local curated file.
	if err != nil {
		return report, err
	}
	var file orgs.File
	if err := json.Unmarshal(data, &file); err != nil {
		return report, err
	}
	listed := map[string]orgs.Organisation{}
	for _, o := range file.Organisations {
		code, ok := strings.CutPrefix(o.Register.Identifier, "ODS ")
		if !ok || !codePattern.MatchString(code) {
			return report, fmt.Errorf("invalid ODS identifier for %s", o.Name)
		}
		if _, exists := listed[code]; exists {
			return report, fmt.Errorf("duplicate ODS code %s", code)
		}
		listed[code] = o
	}
	var list listResponse
	if err := get(ctx, client, listURL, &list); err != nil {
		return report, err
	}
	if len(list.Organisations) == 0 || len(list.Organisations) >= 1000 {
		return report, fmt.Errorf("ODS list empty or reached limit; refusing incomplete report")
	}
	codes := map[string]bool{}
	for _, item := range list.Organisations {
		if !codePattern.MatchString(item.OrgID) || codes[item.OrgID] {
			return report, fmt.Errorf("invalid or duplicate ODS list code %q", item.OrgID)
		}
		codes[item.OrgID] = true
	}
	for code := range listed {
		codes[code] = true
	}
	ordered := make([]string, 0, len(codes))
	for code := range codes {
		ordered = append(ordered, code)
	}
	sort.Strings(ordered)
	for _, code := range ordered {
		if err := pause(ctx, gap); err != nil {
			return report, err
		}
		var r record
		if err := get(ctx, client, base+"/"+code, &r); err != nil {
			return report, err
		}
		if r.Organisation.OrgID.Extension != code || r.Organisation.Name == "" || r.Organisation.GeoLoc.Location.Country == "" {
			return report, fmt.Errorf("incomplete or mismatched ODS record %s", code)
		}
		legalEnd := ""
		for _, d := range r.Organisation.Date {
			if d.Type == "Legal" && d.End != "" {
				if _, err := time.Parse("2006-01-02", d.End); err != nil {
					return report, fmt.Errorf("invalid legal date for %s: %w", code, err)
				}
				if d.End <= today.Format("2006-01-02") {
					legalEnd = d.End
				}
			}
		}
		successors := []string{}
		for _, s := range r.Organisation.Succs.Succ {
			if s.Type == "Successor" {
				if s.Target.OrgID.Extension == "" {
					return report, fmt.Errorf("missing successor code for %s", code)
				}
				successors = append(successors, s.Target.OrgID.Extension)
			}
		}
		old, exists := listed[code]
		if legalEnd != "" || len(successors) > 0 {
			if exists {
				report.Ended = append(report.Ended, ended{code, old.Name, legalEnd, successors})
			}
			continue
		}
		if !strings.EqualFold(r.Organisation.GeoLoc.Location.Country, "England") {
			continue
		}
		host, err := website(r)
		if err != nil {
			return report, fmt.Errorf("%s: %w", code, err)
		}
		if exists {
			hosts := []string{}
			for _, ep := range old.Endpoints {
				if ep.Role == result.RoleWebsite {
					hosts = append(hosts, ep.Host)
				}
			}
			if len(hosts) != 1 || !strings.EqualFold(hosts[0], host) {
				report.Websites = append(report.Websites, difference{code, old.Name, hosts, host})
			}
			continue
		}
		name := displayName(r.Organisation.Name)
		address := base + "/" + code
		candidate := orgs.Organisation{ID: strings.Trim(nonID.ReplaceAllString(strings.ToLower(name), "-"), "-"), Name: name, Register: orgs.Register{Name: "NHS Organisation Data Service", URL: address, Identifier: "ODS " + code, Checked: today.Format("2006-01-02")}, Endpoints: []orgs.Endpoint{}, MailDomains: []orgs.Domain{}}
		if host != "" {
			candidate.Endpoints = append(candidate.Endpoints, orgs.Endpoint{Host: host, Role: result.RoleWebsite, Source: address})
		}
		report.New = append(report.New, candidate)
	}
	return report, nil
}
func website(r record) (string, error) {
	for _, c := range r.Organisation.Contacts.Contact {
		if strings.EqualFold(c.Type, "http") && strings.TrimSpace(c.Value) != "" {
			raw := strings.TrimSpace(c.Value)
			u, err := url.Parse(raw)
			if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Port() != "" {
				return "", fmt.Errorf("invalid ODS website %q", raw)
			}
			return strings.ToLower(u.Hostname()), nil
		}
	}
	return "", nil
}
func displayName(name string) string {
	words := strings.Fields(strings.ToLower(name))
	for i, word := range words {
		if word == "nhs" {
			words[i] = "NHS"
		} else if len(word) > 0 {
			words[i] = strings.ToUpper(word[:1]) + word[1:]
		}
	}
	return strings.Join(words, " ")
}
