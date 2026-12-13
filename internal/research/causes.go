package research

import (
	"strings"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/diagnostic"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

// Causes partitions inconclusive comparisons by the diagnostics recorded
// for unresolved services. The labels describe observations, not root causes.
type Causes struct {
	Collector int `json:"collector"`
	Missing   int `json:"missing"`
	DNS       int `json:"dns"`
	SMTP      int `json:"smtp"`
	Ambiguous int `json:"ambiguous"`
	Timeout   int `json:"timeout"`
	Mixed     int `json:"mixed"`
	Other     int `json:"other"`
}

// Combine flags so repeated failures on different routes count only once.
const (
	causeMissing = 1 << iota
	causeDNS
	causeSMTP
	causeAmbiguous
	causeTimeout
	causeCollector
	causeOther
)

func causes(list []assess.Org) Causes {
	var c Causes
	for _, o := range list {
		if !o.Coverage.HasMail {
			continue
		}
		flags := 0
		if o.Coverage.WebsitePQ == tri.Unknown {
			if web := o.MainWebsite(); web != nil {
				flags |= endpointCauses(*web)
			} else {
				flags |= causeOther
			}
		}
		if anyMail(o) == tri.Unknown {
			mail := 0
			for _, e := range o.Endpoints {
				if e.Role == result.RoleMail && e.PQ == tri.Unknown {
					mail |= endpointCauses(e)
				}
			}
			if mail == 0 {
				mail = causeOther
			}
			flags |= mail
		}
		switch flags {
		case 0:
			continue // Paired.
		case causeMissing:
			c.Missing++
		case causeDNS:
			c.DNS++
		case causeSMTP:
			c.SMTP++
		case causeAmbiguous:
			c.Ambiguous++
		case causeTimeout:
			c.Timeout++
		case causeCollector:
			c.Collector++
		case causeOther:
			c.Other++
		default:
			c.Mixed++
		}
	}
	return c
}

// Unknowns also contains failures of unrelated probes. Only use the DNS
// stage, targeted hybrid offers and the specific explanation from HybridProbe.
func endpointCauses(e assess.Endpoint) int {
	if e.Missing {
		return causeMissing
	}
	flags := 0
	for _, reason := range e.Unknowns {
		name, detail, ok := strings.Cut(reason, ": ")
		if !ok {
			if strings.Contains(reason, "(unexpected_message)") {
				flags |= causeAmbiguous
			}
			continue
		}
		switch name {
		case "DNS":
			// A failed MX lookup produces a hostless mail record. The
			// collector copies that same failure into every skipped offer.
			if e.Role == result.RoleMail && e.Host == "" {
				return causeDNS
			}
			flags |= causeDNS
		case result.ProbePQOnly, result.ProbePQP256, result.ProbePQP384:
			switch detail {
			case diagnostic.SMTP, diagnostic.ErrSMTPLineLimit.Error(), diagnostic.ErrSMTPReplyLimit.Error():
				flags |= causeSMTP
			case diagnostic.Port25:
				flags |= causeCollector
			case diagnostic.Timeout:
				flags |= causeTimeout
			case diagnostic.NoAddress:
				// A failed lookup also prevents each offer from connecting.
				// Without a DNS diagnostic the reason remains unknown.
			default:
				flags |= causeOther
			}
		}
	}
	if flags == 0 {
		return causeOther
	}
	return flags
}
