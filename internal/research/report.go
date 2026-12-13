package research

import (
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

// Build uses the same chronological runs as the dashboard. The run ID keeps
// multiple scans on a date distinct and ties raw probes to their own summary.
func Build(runs []assess.RunSummary, build assess.BuildSource, records map[string][]result.Record) Report {
	report := Report{MethodVersion: MethodVersion, Build: build, Runs: make([]Run, 0, len(runs))}
	for i, r := range runs {
		row := Run{
			RunID: r.RunID, Date: r.Date, FinishedAt: r.FinishedAt, ScanSource: r.ScanSource,
			Comparison: compare(r.Orgs), Sectors: sectors(r.Orgs), Changes: []Change{},
			BothWebsiteHosts: bothWebsiteHosts(r.Orgs),
		}
		for _, protocol := range []string{HTTPS, SMTP} {
			hosts := distinctHosts(r.Orgs, protocol)
			s := service(protocol, hosts)
			algorithms(&s, hosts, records[r.RunID], r.Orgs)
			row.Services = append(row.Services, s)
		}
		if i > 0 {
			prev := runs[i-1]
			row.PreviousRunID = prev.RunID
			row.Changes = changes(prev.Orgs, r.Orgs)
		}
		report.Runs = append(report.Runs, row)
	}
	return report
}

// Several paired positives can reflect just one website configuration.
func bothWebsiteHosts(orgs []assess.Org) int {
	seen := make(map[string]bool)
	for _, o := range orgs {
		if !o.Coverage.HasMail || o.Coverage.WebsitePQ != tri.Yes || anyMail(o) != tri.Yes {
			continue
		}
		if e := o.MainWebsite(); e != nil && !e.Missing {
			if name := hostName(e.Host); name != "" {
				seen[name] = true
			}
		}
	}
	return len(seen)
}
