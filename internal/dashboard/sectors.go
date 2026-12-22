package dashboard

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

//go:embed sectors.html.tmpl
var sectorsTmpl string

func withDashboardStyles(page string) string {
	style := strings.SplitN(strings.SplitN(indexTmpl, "<style>", 2)[1], "</style>", 2)[0]
	return strings.Replace(page, "/* DASHBOARD STYLES */", style, 1)
}

type directoryExport struct {
	assess.BuildSource
	SchemaVersion int               `json:"schema_version"`
	Sectors       []sectorProfile   `json:"sectors"`
	Entries       []directoryRecord `json:"entries"`
	Groups        []groupEvidence   `json:"group_evidence"`
}

type sectorProfile struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Scope    string      `json:"scope"`
	Assessed bool        `json:"assessed"`
	History  []sectorRun `json:"history"`
}

type scanKey struct {
	RunID string `json:"run_id"`
	Date  string `json:"date"`
}

type sectorRun struct {
	scanKey
	Counts   *[6]int      `json:"level_counts,omitempty"`
	Minimums *[5]int      `json:"level_at_least_counts,omitempty"`
	Visits   *visitCounts `json:"visit_counts,omitempty"`
	Bar      sectorBar    `json:"-"`
	// Used by the page tables. The run export has both facts.
	Scanned   int  `json:"-"`
	Collected bool `json:"-"`
}

type visitCounts struct {
	Hybrid    int `json:"hybrid"`
	NonHybrid int `json:"non_hybrid"`
	Unknown   int `json:"unknown"`
	Missing   int `json:"missing"`
}

type directoryRecord struct {
	directoryEntry
	ID      string        `json:"id"`
	GroupID string        `json:"group_id,omitempty"`
	History []visitRecord `json:"history"`
	Latest  visitRecord   `json:"-"`
}

type visitRecord struct {
	scanKey
	Status string               `json:"status"`
	Visit  *result.WebsiteVisit `json:"visit"`
}

func (c *visitCounts) add(v *result.WebsiteVisit) string {
	switch {
	case v == nil:
		c.Missing++
		return "missing"
	case !v.Connected || strings.TrimSpace(v.KeyExchange) == "":
		c.Unknown++
		return "unknown"
	case assess.HybridKeyExchange(v.KeyExchange):
		c.Hybrid++
		return "hybrid"
	default:
		c.NonHybrid++
		return "non_hybrid"
	}
}

var groupSeparators = regexp.MustCompile(`[^a-z0-9]+`)

// Group names are explicit editorial associations. Reject colliding paths
// rather than treating similarly named brands as the same group.
func makeDirectory(runs []assess.RunSummary, entries []directoryEntry, p *page) (directoryExport, error) {
	d := directoryExport{BuildSource: p.Opt.Build, SchemaVersion: 1}
	bySector := map[string]int{}
	for i, s := range p.Sectors {
		bySector[s.ID] = i
		d.Sectors = append(d.Sectors, sectorProfile{s.ID, s.Name, s.Scope, s.Assessed, make([]sectorRun, len(runs))})
	}
	groups := map[string]string{}
	for _, e := range entries {
		c := directoryRecord{directoryEntry: e, ID: e.identity(), History: make([]visitRecord, len(runs))}
		c.Latest.Status = "missing"
		if e.Group != "" {
			id := groupID(e.Group)
			if !safeID.MatchString(id) || (groups[id] != "" && groups[id] != e.Group) {
				return d, fmt.Errorf("invalid or ambiguous group path for %q", e.Group)
			}
			c.GroupID, groups[id] = id, e.Group
		}
		d.Entries = append(d.Entries, c)
	}
	for i, r := range runs {
		key := scanKey{r.RunID, r.Date}
		for _, s := range d.Sectors {
			h := sectorRun{scanKey: key, Collected: len(r.WebsiteVisits) > 0}
			if s.Assessed {
				counts, minimums := r.Counts[s.ID], r.AtLeastCounts[s.ID]
				h.Counts, h.Minimums = &counts, &minimums
				h.Bar = readinessBar(s.ID, counts, minimums)
				for _, o := range r.Orgs {
					if o.Sector == s.ID && !o.NoAddressRecords {
						h.Scanned++
					}
				}
			} else {
				h.Visits = &visitCounts{}
			}
			s.History[i] = h
		}
		// Never carry forward a previous result, even for the same host.
		type source struct{ id, url string }
		visits := make(map[source]*result.WebsiteVisit, len(r.WebsiteVisits))
		for j, v := range r.WebsiteVisits {
			visits[source{v.ID, v.URL}] = &r.WebsiteVisits[j]
		}
		for j := range d.Entries {
			c := &d.Entries[j]
			v := visits[source{c.ID, c.Source}]
			counts := d.Sectors[bySector[c.Sector]].History[i].Visits
			c.Latest = visitRecord{key, counts.add(v), v}
			c.History[i] = c.Latest
		}
	}
	return d, nil
}

type directoryPage struct {
	Name, CanonicalURL string
	Sector             *sectorProfile
	Latest             *sectorRun
	Entries            []directoryRecord
	Orgs               []assess.Org
	Growth             *growth
	Groups             []groupEvidence
}

// Sort only the rendered lists. Exported data retains its original order.
func sortByName[T any](rows []T, name func(T) string) {
	slices.SortStableFunc(rows, func(a, b T) int {
		return strings.Compare(strings.ToLower(name(a)), strings.ToLower(name(b)))
	})
}

func writeDirectoryPages(out string, runs []assess.RunSummary, entries []directoryEntry, reviews []byte, p *page) error {
	d, err := makeDirectory(runs, entries, p)
	if err != nil {
		return err
	}
	d.Groups, err = groupReviews(reviews, d)
	if err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(out, "data", "directory.json"), d); err != nil {
		return err
	}
	sortByName(d.Groups, func(g groupEvidence) string { return g.Group })
	p.Groups = d.Groups
	p.Directory = slices.Clone(d.Entries)
	sortByName(p.Directory, func(e directoryRecord) string {
		if e.Group != "" {
			return e.Group
		}
		return e.Name
	})
	sortByName(d.Entries, func(e directoryRecord) string { return e.Name })

	t, err := template.New("directory").Funcs(funcs).Parse(withDashboardStyles(sectorsTmpl))
	if err != nil {
		return err
	}
	for _, dir := range []string{"sector", "group"} {
		if err := os.MkdirAll(filepath.Join(out, dir), 0o750); err != nil {
			return err
		}
	}
	write := func(path string, data directoryPage) error {
		sortByName(data.Orgs, func(o assess.Org) string { return o.Name })
		data.CanonicalURL = siteURL + path
		return writeHTML(filepath.Join(out, path), t, data)
	}
	groups := map[string]directoryPage{}
	for _, g := range d.Groups {
		groups[g.GroupID] = directoryPage{Name: g.Group, Groups: []groupEvidence{g}}
	}
	for _, s := range d.Sectors {
		data := directoryPage{Name: s.Name, Sector: &s}
		if n := len(runs); n > 0 {
			data.Latest = &s.History[n-1]
			if s.Assessed {
				data.Growth = scanGrowth(runs, s.ID)
			}
			for _, org := range runs[n-1].Orgs {
				if s.Assessed && org.Sector == s.ID {
					data.Orgs = append(data.Orgs, org)
				}
			}
		}
		for _, c := range d.Entries {
			if c.Sector == s.ID {
				data.Entries = append(data.Entries, c)
				if c.GroupID != "" {
					group := groups[c.GroupID]
					group.Name = c.Group
					group.Entries = append(group.Entries, c)
					groups[c.GroupID] = group
				}
			}
		}
		for _, g := range d.Groups {
			if subset := g.inSector(s.ID); len(subset.Members) > 0 {
				data.Groups = append(data.Groups, subset)
			}
		}
		if err := write("sector/"+s.ID+".html", data); err != nil {
			return err
		}
	}
	p.GroupIDs = slices.Sorted(maps.Keys(groups))
	for _, id := range p.GroupIDs {
		if err := write("group/"+id+".html", groups[id]); err != nil {
			return err
		}
	}
	return nil
}

// Only claim files listed in the previous versioned directory, including
// retired groups. Never enumerate or remove unrelated HTML files.
func previousDirectoryOutputs(data []byte, owned map[string]bool) error {
	type groupPath struct {
		GroupID string `json:"group_id"`
	}
	var d struct {
		SchemaVersion int                   `json:"schema_version"`
		Sectors       []struct{ ID string } `json:"sectors"`
		Entries       []groupPath           `json:"entries"`
		Groups        []groupPath           `json:"group_evidence"`
	}
	if err := json.Unmarshal(data, &d); err != nil {
		return fmt.Errorf("read previous directory: %w", err)
	}
	if d.SchemaVersion != 1 || len(d.Sectors) == 0 {
		return fmt.Errorf("invalid previous directory")
	}
	owned["data/directory.json"] = true
	for _, s := range d.Sectors {
		if !safeID.MatchString(s.ID) {
			return fmt.Errorf("invalid previous sector id %q", s.ID)
		}
		owned["sector/"+s.ID+".html"] = true
	}
	for _, c := range append(d.Entries, d.Groups...) {
		if c.GroupID == "" {
			continue
		}
		if !safeID.MatchString(c.GroupID) {
			return fmt.Errorf("invalid previous group id %q", c.GroupID)
		}
		owned["group/"+c.GroupID+".html"] = true
	}
	return nil
}
