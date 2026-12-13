package research

import (
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

func (c *Counts) add(state tri.State) {
	switch state {
	case tri.Yes:
		c.Yes++
	case tri.No:
		c.No++
	case tri.Unknown:
		c.Unknown++
	}
}

// anyMail includes the unknown placeholders that assessment supplies for
// missing domains. Only a complete set of negatives can establish a negative.
func anyMail(o assess.Org) tri.State {
	var states []tri.State
	for _, e := range o.Endpoints {
		if e.Role == result.RoleMail {
			states = append(states, e.PQ)
		}
	}
	if len(states) == 0 {
		return tri.Unknown
	}
	return tri.Or(states...)
}

// compare counts each assessed organisation once, even on a shared service.
// The individual service totals include results outside the paired sample.
func compare(orgs []assess.Org) Comparison {
	c := Comparison{Total: len(orgs)}
	for _, o := range orgs {
		web := o.Coverage.WebsitePQ
		c.Website.add(web)
		if !o.Coverage.HasMail {
			c.NoMail++
			continue
		}
		mail := anyMail(o)
		c.Mail.add(mail)
		if web == tri.Unknown || mail == tri.Unknown {
			c.Inconclusive++
			continue
		}
		c.Paired++
		switch {
		case web == tri.Yes && mail == tri.Yes:
			c.Both++
			if o.Coverage.MailPQ == tri.Yes {
				c.BothAllMail++
			}
		case web == tri.Yes:
			c.WebsiteOnly++
		case mail == tri.Yes:
			c.MailOnly++
		default:
			c.Neither++
		}
	}
	return c
}
