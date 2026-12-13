package research

import (
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

// gaps explains compare's inconclusive count for a single run. Each
// diagnostic counts an organisation at most once across all its routes.
func gaps(list []assess.Org) Gaps {
	var g Gaps
	for _, o := range list {
		if !o.Coverage.HasMail {
			continue
		}
		webUnknown := o.Coverage.WebsitePQ == tri.Unknown
		mailUnknown := anyMail(o) == tri.Unknown
		switch {
		case webUnknown && mailUnknown:
			g.Both++
		case webUnknown:
			g.WebsiteOnly++
		case mailUnknown:
			g.MailOnly++
		default:
			continue
		}

		// A missing mail domain cannot explain a gap if another route
		// already establishes support. A failed lookup has a record.
		web := o.MainWebsite()
		missing := webUnknown && web != nil && web.Missing
		if mailUnknown {
			partial := false
			for _, e := range o.Endpoints {
				if e.Role == result.RoleMail {
					missing = missing || e.Missing
					partial = partial || e.PQ == tri.No
				}
			}
			if partial {
				g.PartialNegatives++
			}
		}
		if missing {
			g.MissingRecords++
		}
	}
	return g
}
