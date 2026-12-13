package dashboard

import (
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

// Start distinguishes successive scans on the same day.
func (s orgScan) Start() string {
	t, err := time.Parse("2006-01-02T150405Z", s.RunID)
	if err != nil {
		return s.RunID
	}
	return t.Format("2 Jan 2006, 15:04:05 UTC")
}

// Rating preserves the distinction between exact and minimum levels.
func (s orgScan) Rating() string {
	if s.Org.Level == nil {
		return "No level"
	}
	return comparisonLevel(s.Org)
}

func profileSupport(listed bool, state tri.State) string {
	if !listed {
		return "Outside scope"
	}
	switch state {
	case tri.Yes:
		return "Yes"
	case tri.No:
		return "No"
	case tri.Unknown:
		return "Unknown"
	}
	return "Unknown"
}

// WebsiteSupport reports the main website only.
func (s orgScan) WebsiteSupport() string {
	return profileSupport(s.Org.Coverage.HasWebsite, s.Org.Coverage.WebsitePQ)
}

// MailSupport uses the assessment's all-routes rule.
func (s orgScan) MailSupport() string {
	return profileSupport(s.Org.Coverage.HasMail, s.Org.Coverage.MailPQ)
}

type profileChange struct {
	Metric, Previous, Current string
}

// Changes compares recorded answers, without inferring a deployment or
// a regression from a shift in scope, a lower bound or a missing result.
func (p orgPage) Changes() []profileChange {
	if len(p.Scans) < 2 {
		return nil
	}
	now, before := p.Scans[0], p.Scans[1]
	a, b := before.Org.Coverage, now.Org.Coverage
	var changes []profileChange
	for _, row := range []profileChange{
		{"Readiness", comparisonLevel(before.Org), comparisonLevel(now.Org)},
		{"Main website", before.WebsiteSupport(), now.WebsiteSupport()},
		{"All mail servers", before.MailSupport(), now.MailSupport()},
		{"All logins", profileSupport(a.HasLogin, a.LoginPQ), profileSupport(b.HasLogin, b.LoginPQ)},
		{"All APIs", profileSupport(a.HasAPI, a.APIPQ), profileSupport(b.HasAPI, b.APIPQ)},
	} {
		if row.Previous != row.Current {
			changes = append(changes, row)
		}
	}
	return changes
}
