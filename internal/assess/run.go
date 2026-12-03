package assess

import (
	"sort"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

// LevelUnknown is the bucket index used for "no level" in counts.
const LevelUnknown = 5

// RunSummary is everything derived from one stored run.
type RunSummary struct {
	RunID   string            `json:"run_id"`
	Date    string            `json:"date"`
	Vantage string            `json:"vantage"`
	Port25  result.Port25     `json:"port25"`
	Orgs    []Org             `json:"organisations"`
	Counts  map[string][6]int `json:"level_counts"` // sector -> counts for levels 0-4 and unknown; "all" for everything
	Edge    EdgeStats         `json:"web_hosts"`
}

// EdgeStats is the headline "where does post-quantum come from" split,
// counted over distinct web hosts (shared hosts counted once).
type EdgeStats struct {
	Total        int `json:"total"`
	PQViaCDN     int `json:"pq_via_cdn"`
	PQOwn        int `json:"pq_own"`
	PQUnknownWho int `json:"pq_terminator_unknown"`
	NotPQ        int `json:"not_pq"`
	Unknown      int `json:"pq_unknown"`
}

// Summarise assesses every organisation in the list against one run.
// Organisations added to the list after the run simply have no records and
// come out as unknown, never as "not ready".
func Summarise(list []orgs.Organisation, run result.Run, records []result.Record) RunSummary {
	s := RunSummary{
		RunID: run.RunID, Date: run.StartedAt.UTC().Format("2006-01-02"),
		Vantage: run.Vantage, Port25: run.Port25, Counts: map[string][6]int{},
	}
	for _, o := range list {
		a := ForOrg(o, records)
		s.Orgs = append(s.Orgs, a)
		b := LevelUnknown
		if a.Level != nil {
			b = *a.Level
		}
		for _, key := range []string{o.Sector, "all"} {
			c := s.Counts[key]
			c[b]++
			s.Counts[key] = c
		}
	}
	sort.SliceStable(s.Orgs, func(i, j int) bool {
		if s.Orgs[i].Sector != s.Orgs[j].Sector {
			return s.Orgs[i].Sector < s.Orgs[j].Sector
		}
		return s.Orgs[i].Name < s.Orgs[j].Name
	})
	for _, r := range records {
		if r.Role == result.RoleMail {
			continue
		}
		e := ForEndpoint(r)
		s.Edge.Total++
		switch e.PQ {
		case tri.Yes:
			switch e.Terminator.Kind {
			case KindCDN:
				s.Edge.PQViaCDN++
			case KindOwn:
				s.Edge.PQOwn++
			case KindMailProvider, KindUnknown:
				s.Edge.PQUnknownWho++
			}
		case tri.No:
			s.Edge.NotPQ++
		case tri.Unknown:
			s.Edge.Unknown++
		}
	}
	return s
}
