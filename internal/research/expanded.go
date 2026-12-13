package research

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

// ExpandedRun is a parallel comparison. The supplementary counts describe
// organisations except for Services and ObservedServices, which count once
// per approved service. Infrastructure includes the original inventory too.
type ExpandedRun struct {
	RunID            string       `json:"run_id"`
	Comparison       Comparison   `json:"comparison"`
	Sectors          []Sector     `json:"sectors"`
	Infrastructure   []Dependency `json:"infrastructure"`
	Authorised       int          `json:"authorised"`
	Observed         int          `json:"observed"`
	Added            int          `json:"added"`
	Services         int          `json:"services"`
	ObservedServices int          `json:"observed_services"`
	SharedPairs      int          `json:"shared_pairs"`
	Gap              int          `json:"gap"`
	StretchGap       int          `json:"stretch_gap"`
}

// expand receives the validated register's permissions. It works on a copy:
// no inferred readiness level, endpoint or historical assessment is published.
func expand(run assess.RunSummary, base CoverageRun, approvals []orgs.MailAuthorisation, records []result.Record) ExpandedRun {
	out := ExpandedRun{RunID: run.RunID, Comparison: base.Comparison, Sectors: base.Sectors, Infrastructure: base.Infrastructure}
	start, err := time.Parse("2006-01-02T150405Z", run.RunID)
	if len(approvals) == 0 || err != nil || run.Date != start.Format(time.DateOnly) || run.FinishedAt.Before(start) {
		return out
	}
	active := map[string]string{}
	users := map[string]int{}
	for _, a := range approvals {
		if a.Covers(start, run.FinishedAt) {
			// The loader enforces a one-to-one mapping of service ID to binding.
			active[a.OrgID] = a.MailForSHA256
			users[a.MailForSHA256]++
		}
	}
	if len(active) == 0 {
		return out
	}
	out.Services = len(users)
	observed := map[string]bool{}
	byService := map[string]map[string]*mailRoute{}
	for _, r := range records {
		if r.Role != result.RoleMail || hostName(r.MailFor) == "" {
			continue
		}
		key := fmt.Sprintf("%x", sha256.Sum256([]byte(hostName(r.MailFor))))
		if users[key] == 0 {
			continue
		}
		if byService[key] == nil {
			byService[key] = map[string]*mailRoute{}
		}
		addRoute(byService[key], r, run, start)
	}
	list := slices.Clone(run.Orgs)
	for i := range list {
		o := &list[i]
		key, ok := active[o.ID]
		if !ok || o.Coverage.HasMail || o.HasReference(result.RoleMail) {
			continue
		}
		out.Authorised++
		routes, seen := mailRoutes(o.ID, byService[key])
		if seen {
			out.Observed++
			observed[key] = true
		}
		if !verifiedWebsite(*o, records, run, start) {
			o.Coverage.WebsitePQ = tri.Unknown
		}
		o.Coverage.HasMail = true
		o.Coverage.MailPQ = tri.Yes
		for _, e := range routes {
			o.Coverage.MailPQ = tri.And(o.Coverage.MailPQ, e.PQ)
		}
		o.Endpoints = append(slices.Clip(o.Endpoints), routes...)
		if users[key] > 1 && o.Coverage.WebsitePQ != tri.Unknown && anyMail(*o) != tri.Unknown {
			out.SharedPairs++
		}
	}
	out.ObservedServices = len(observed)
	out.Comparison = compare(list)
	out.Added = out.Comparison.Paired - base.Comparison.Paired
	out.Sectors = sectors(list)
	out.Infrastructure = dependencies(list)
	return out
}

func during(r result.Record, run assess.RunSummary, start time.Time) bool {
	return r.RunID == run.RunID && r.StartedAt.UTC().Format(time.DateOnly) == run.Date && !r.StartedAt.Before(start) && !r.StartedAt.After(run.FinishedAt)
}

// Require independently replayable evidence on both sides of each new pair.
func verifiedWebsite(o assess.Org, records []result.Record, run assess.RunSummary, start time.Time) bool {
	web := o.MainWebsite()
	if web == nil || web.Missing || web.PQ == tri.Unknown || web.PQ != o.Coverage.WebsitePQ {
		return false
	}
	found := false
	for _, r := range records {
		if r.Role != result.RoleWebsite || r.Host != web.Host || !slices.Contains(r.OrgIDs, o.ID) {
			continue
		}
		if !during(r, run, start) || r.Port != 443 || r.DNS.Error != "" || assess.ForEndpoint(r).PQ != web.PQ {
			return false
		}
		found = true
	}
	return found
}

// Reconcile duplicate observations once per service and host, including
// separate records for different subscribers. Never transfer membership.
type mailRoute struct {
	endpoint assess.Endpoint
	members  map[string]bool
}

func addRoute(routes map[string]*mailRoute, r result.Record, run assess.RunSummary, start time.Time) {
	h := hostName(r.Host)
	valid := during(r, run, start) && r.Port == 25
	e := assess.ForEndpoint(r)
	if !valid || h == "" || r.DNS.Error != "" || (run.Port25.Checked && !run.Port25.Open) {
		e.PQ = tri.Unknown
	}
	route := routes[h]
	if route == nil {
		route = &mailRoute{endpoint: e, members: map[string]bool{}}
		routes[h] = route
	} else if route.endpoint.PQ != e.PQ {
		route.endpoint.PQ = tri.Unknown
	}
	if valid {
		for _, id := range r.OrgIDs {
			route.members[id] = true
		}
	}
}

// Missing membership on any route rules out an all-negative conclusion.
// A confirmed positive elsewhere can still establish support.
func mailRoutes(id string, routes map[string]*mailRoute) ([]assess.Endpoint, bool) {
	var endpoints []assess.Endpoint
	for _, route := range routes {
		if route.members[id] {
			endpoints = append(endpoints, route.endpoint)
		}
	}
	seen := len(endpoints) > 0
	if !seen || len(endpoints) < len(routes) {
		endpoints = append(endpoints, assess.Endpoint{Role: result.RoleMail, Missing: true})
	}
	return endpoints, seen
}
