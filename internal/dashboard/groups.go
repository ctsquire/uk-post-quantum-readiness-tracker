package dashboard

import (
	_ "embed"
	"fmt"
	"strings"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/data/daily"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// This file belongs only to the renderer. It cannot supply a visit or result.
//
//go:embed groups.json
var groupsJSON []byte

type reviewedGroup struct {
	Group         string        `json:"group"`
	Website       string        `json:"website"`
	WebsiteSource string        `json:"website_source"`
	DirectoryID   string        `json:"directory_id,omitempty"`
	Checked       string        `json:"checked"`
	Members       []affiliation `json:"members"`
}

type affiliation struct {
	Sector       string `json:"sector"`
	MemberID     string `json:"member_id"`
	Name         string `json:"name"`
	Relationship string `json:"relationship"`
	Source       string `json:"source"`
}

// A company can have several sector memberships. Keep every register
// pair in JSON but display the same reviewed company once per group.
type groupMember struct {
	affiliation
	Sectors []string
}

func (g groupEvidence) Entities() []groupMember {
	var entities []groupMember
	companies := map[string]int{}
	for _, a := range g.Members {
		if a.IsCompany() {
			if i, ok := companies[a.MemberID]; ok {
				entities[i].Sectors = append(entities[i].Sectors, a.Sector)
				continue
			}
			companies[a.MemberID] = len(entities)
		}
		entities = append(entities, groupMember{a, []string{a.Sector}})
	}
	sortByName(entities, func(m groupMember) string { return m.Name })
	return entities
}

// Eight-digit education keys are provider numbers. Other non-company
// registers also keep their own identifiers, including bank references.
func (a affiliation) IsCompany() bool {
	switch a.Sector {
	case "education", "insurance", "local-government", "banks-and-building-societies", "central-government", "nhs-trusts":
		return false
	}
	return companyNumber.MatchString(a.MemberID)
}

type groupEvidence struct {
	reviewedGroup
	GroupID       string            `json:"group_id"`
	Scope         string            `json:"scope"`
	Observation   *groupObservation `json:"observation"`
	DirectoryName string            `json:"-"`
	HasRuns       bool              `json:"-"`
}

// A summary of one existing record, never copied into member histories.
type groupObservation struct {
	scanKey
	At      time.Time `json:"at"`
	Status  string    `json:"status"`
	Outcome string    `json:"-"`
}

func groupID(name string) string {
	return strings.Trim(groupSeparators.ReplaceAllString(strings.ToLower(name), "-"), "-")
}

func groupReviews(data []byte, d directoryExport) ([]groupEvidence, error) {
	reviews, err := decodeList[reviewedGroup](data, "group affiliations", true)
	if err != nil {
		return nil, err
	}
	entries := map[string]directoryRecord{}
	names := map[string]string{}
	for _, e := range d.Entries {
		if e.GroupID != "" {
			names[e.GroupID] = e.Group
			entries[e.ID] = e
		}
	}
	members := map[string]map[string]bool{}
	for _, s := range d.Sectors {
		members[s.ID] = map[string]bool{}
	}
	seen := map[string]bool{}
	groups := make([]groupEvidence, 0, len(reviews))
	for _, r := range reviews {
		id := groupID(r.Group)
		_, dateErr := time.Parse(time.DateOnly, r.Checked)
		if !safeID.MatchString(id) || seen[id] || (names[id] != "" && names[id] != r.Group) ||
			strings.TrimSpace(r.Group) != r.Group || len(r.Members) == 0 || dateErr != nil ||
			result.WebsiteHostname(r.Website) == "" || result.WebsiteHostname(r.WebsiteSource) == "" {
			return nil, fmt.Errorf("invalid or duplicate group review %q", r.Group)
		}
		seen[id] = true
		companies := map[string]affiliation{}
		for _, a := range r.Members {
			ids := members[a.Sector]
			if ids == nil || ids[a.MemberID] || strings.TrimSpace(a.Name) == "" ||
				strings.TrimSpace(a.Relationship) == "" || result.WebsiteHostname(a.Source) == "" {
				return nil, fmt.Errorf("invalid or duplicate affiliation %q in %q", a.MemberID, a.Sector)
			}
			if a.IsCompany() {
				if prior, ok := companies[a.MemberID]; ok && (prior.Name != a.Name || prior.Relationship != a.Relationship || prior.Source != a.Source) {
					return nil, fmt.Errorf("inconsistent review for company %q", a.MemberID)
				}
				companies[a.MemberID] = a
			}
			ids[a.MemberID] = true
		}
		g := groupEvidence{reviewedGroup: r, GroupID: id, Scope: "group_website_only"}
		if r.DirectoryID != "" {
			// Only a reviewed directory page for this group and exact URL.
			// Latest is already matched on both ID and URL by makeDirectory.
			e, ok := entries[r.DirectoryID]
			if !ok || e.Group != r.Group || e.Source != r.Website {
				return nil, fmt.Errorf("mismatched group website reference for %q", r.Group)
			}
			g.DirectoryName, g.HasRuns = e.Name, len(e.History) > 0
			if v := e.Latest.Visit; v != nil && !v.At.IsZero() {
				g.Observation = &groupObservation{e.Latest.scanKey, v.At.UTC(), e.Latest.Status, e.Latest.Outcome()}
			}
		}
		groups = append(groups, g)
	}
	for sector, ids := range members {
		if len(ids) > 0 {
			if err := daily.CheckMembers(sector, ids); err != nil {
				return nil, err
			}
		}
	}
	return groups, nil
}

func (g groupEvidence) WebsiteStatus() string {
	if o := g.Observation; o != nil {
		return "Group page only · " + o.Outcome + " · " + o.At.Format("2 Jan 2006 at 15:04:05 UTC")
	}
	if g.HasRuns {
		return "No group website observation in the latest run."
	}
	return "No group website observation recorded."
}

// A sector page only lists memberships in its own register.
func (g groupEvidence) inSector(id string) groupEvidence {
	all := g.Members
	g.Members = nil
	for _, a := range all {
		if a.Sector == id {
			g.Members = append(g.Members, a)
		}
	}
	return g
}
