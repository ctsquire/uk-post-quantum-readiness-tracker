package assess

import (
	"sort"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/diagnostic"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

// LevelUnknown is the bucket index used for "no level" in counts.
const LevelUnknown = 5

// BuildSource identifies the inputs used to assess raw observations.
type BuildSource struct {
	Release       string `json:"release,omitempty"`
	BuildCommit   string `json:"build_commit,omitempty"`
	OrgListCommit string `json:"org_list_commit,omitempty"`
	RawCommit     string `json:"raw_commit,omitempty"`
}

// ScanSource is the provenance stored with an individual raw run. Older runs
// can lack an organisation list revision.
type ScanSource struct {
	ScannerVersion    string `json:"scanner_version,omitempty"`
	ScanOrgListCommit string `json:"scan_org_list_commit,omitempty"`
}

// RunSummary is everything derived from one stored run.
type RunSummary struct {
	ScanSource
	BuildSource
	// FinishedAt is the completion time recorded by the scanner.
	FinishedAt time.Time `json:"finished_at,omitzero"`

	RunID         string                `json:"run_id"`
	Date          string                `json:"date"`
	Vantage       string                `json:"vantage"`
	Port25        result.Port25         `json:"port25"`
	Orgs          []Org                 `json:"organisations"`
	Counts        map[string][6]int     `json:"level_counts"`          // sector -> counts for levels 0-4 (including lower bounds) and unknown; "all" for everything
	AtLeastCounts map[string][5]int     `json:"level_at_least_counts"` // subset of Counts, indexed by the reported minimum level
	WebsiteVisits []result.WebsiteVisit `json:"website_visits,omitempty"`
	Edge          EdgeStats             `json:"web_hosts"`
}

// EdgeStats is the headline "where does post-quantum come from" split,
// counted once per web hostname across all roles and organisations in a run.
// Conflicting headline observations for a host put it in Unknown.
type EdgeStats struct {
	Total int `json:"total"`
	// DocumentedControl counts hosts classified as KindOwn across all probe results.
	DocumentedControl int `json:"documented_control"`

	PQViaCDN     int `json:"pq_via_cdn"`
	PQPlatform   int `json:"pq_via_platform"` // hosted platform, shared host, or operator named in the list (not behind a CDN)
	PQOwn        int `json:"pq_own"`          // documented organisational control
	PQUnknownWho int `json:"pq_terminator_unknown"`
	NotPQ        int `json:"not_pq"`
	Unknown      int `json:"pq_unknown"`
}

// Summarise assesses every organisation in the list against one run.
// Organisations added to the list after the run simply have no records and
// come out as unknown, never as "not ready".
func Summarise(list []orgs.Organisation, run result.Run, records []result.Record) RunSummary {
	s := RunSummary{
		ScanSource: ScanSource{ScannerVersion: run.ScannerVersion, ScanOrgListCommit: run.OrgListCommit},
		FinishedAt: run.FinishedAt.UTC(), WebsiteVisits: run.WebsiteVisits,
		RunID: run.RunID, Date: run.StartedAt.UTC().Format("2006-01-02"),
		Vantage: run.Vantage, Port25: run.Port25,
		Counts: map[string][6]int{}, AtLeastCounts: map[string][5]int{},
	}
	if s.Port25.Error != "" {
		s.Port25.Error = diagnostic.ForDisplay(s.Port25.Error, diagnostic.Connect)
	}
	shared := sharedWebHosts(list, records)
	for _, o := range list {
		a := forOrg(o, records, shared)
		s.Orgs = append(s.Orgs, a)
		b := LevelUnknown
		if a.Level != nil {
			b = *a.Level
		}
		for _, key := range []string{o.Sector, "all"} {
			c := s.Counts[key]
			c[b]++
			s.Counts[key] = c
			minimums := s.AtLeastCounts[key]
			if a.AtLeast {
				minimums[b]++
			}
			s.AtLeastCounts[key] = minimums
		}
	}
	sort.SliceStable(s.Orgs, func(i, j int) bool {
		if s.Orgs[i].Sector != s.Orgs[j].Sector {
			return s.Orgs[i].Sector < s.Orgs[j].Sector
		}
		return s.Orgs[i].Name < s.Orgs[j].Name
	})
	type listing struct {
		orgID    string
		endpoint orgs.Endpoint
	}
	listed := map[string]listing{}
	operators := map[string]bool{}
	for _, o := range list {
		for _, e := range o.Endpoints {
			listed[e.Host] = listing{o.ID, e}
			operators[e.Host] = operators[e.Host] || e.Operator != ""
		}
	}
	type webHost struct {
		pq   tri.State
		kind TerminatorKind
	}
	hosts := map[string]webHost{}
	for _, r := range records {
		if r.Role == result.RoleMail {
			continue
		}
		e := ForEndpoint(r)
		if l, ok := listed[r.Host]; ok && contains(r.OrgIDs, l.orgID) {
			applyWebAttribution(&e, l.endpoint, shared[r.Host])
		}
		h, seen := hosts[r.Host]
		if !seen {
			h.pq, h.kind = e.PQ, e.Terminator.Kind
		} else if h.pq != e.PQ || (h.pq == tri.Yes && h.kind != e.Terminator.Kind) {
			h.pq = tri.Unknown
		}
		// Conflicting operator evidence rules out documented control even
		// when the post-quantum result is negative or inconclusive.
		if h.kind != e.Terminator.Kind {
			h.kind = KindUnknown
		}
		hosts[r.Host] = h
	}
	for host, h := range hosts {
		notOwn := shared[host] || operators[host]
		s.Edge.Total++
		if h.kind == KindOwn {
			s.Edge.DocumentedControl++
		}
		switch h.pq {
		case tri.Yes:
			switch h.kind {
			case KindCDN:
				s.Edge.PQViaCDN++
			case KindHostedPlatform:
				s.Edge.PQPlatform++
			case KindOwn:
				s.Edge.PQOwn++
			case KindMailProvider, KindUnknown:
				if notOwn {
					s.Edge.PQPlatform++
				} else {
					s.Edge.PQUnknownWho++
				}
			}
		case tri.No:
			s.Edge.NotPQ++
		case tri.Unknown:
			s.Edge.Unknown++
		}
	}
	return s
}

// sharedWebHosts includes current list flags and historical sharing, even
// when organisations appear in different records for the same web host.
func sharedWebHosts(list []orgs.Organisation, records []result.Record) map[string]bool {
	shared := map[string]bool{}
	for _, o := range list {
		for _, e := range o.Endpoints {
			if e.Shared {
				shared[e.Host] = true
			}
		}
	}
	owners := map[string]string{}
	for _, r := range records {
		if r.Role == result.RoleMail {
			continue
		}
		for _, id := range r.OrgIDs {
			if first := owners[r.Host]; first == "" {
				owners[r.Host] = id
			} else if first != id {
				shared[r.Host] = true
			}
		}
	}
	return shared
}
