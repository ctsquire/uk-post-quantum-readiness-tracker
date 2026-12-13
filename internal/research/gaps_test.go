package research

import (
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

func TestGaps(t *testing.T) {
	web := assess.Endpoint{Role: result.RoleWebsite, PQ: tri.Yes}
	timeout := assess.Endpoint{Role: result.RoleWebsite, PQ: tri.Unknown}
	missingWeb := assess.Endpoint{Role: result.RoleWebsite, Missing: true}
	missingMail := assess.Endpoint{Role: result.RoleMail, Missing: true}
	lookup := assess.Endpoint{Role: result.RoleMail, PQ: tri.Unknown}
	no := assess.Endpoint{Role: result.RoleMail, PQ: tri.No}
	yes := assess.Endpoint{Role: result.RoleMail, PQ: tri.Yes}
	org := func(website assess.Endpoint, mail ...assess.Endpoint) assess.Org {
		return assess.Org{
			Coverage: assess.Coverage{HasMail: len(mail) > 0, WebsitePQ: website.PQ},
			Endpoints: append([]assess.Endpoint{
				website, {Role: result.RoleLogin, Missing: true}, {Role: result.RoleAPI, PQ: tri.No},
			}, mail...),
		}
	}
	for _, tc := range []struct {
		name string
		org  assess.Org
		want Gaps
	}{
		{"no listed mail", org(missingWeb), Gaps{}},
		{"all negative", org(web, no, no), Gaps{}},
		{"positive settles mail", org(web, yes, missingMail, no), Gaps{}},
		{"missing domain immaterial", org(timeout, missingMail, no, yes), Gaps{WebsiteOnly: 1}},
		{"missing website", org(missingWeb, no), Gaps{WebsiteOnly: 1, MissingRecords: 1}},
		{"failed lookup", org(web, lookup), Gaps{MailOnly: 1}},
		{"negative and failed lookup", org(web, no, lookup), Gaps{MailOnly: 1, PartialNegatives: 1}},
		{"missing domain", org(web, missingMail), Gaps{MailOnly: 1, MissingRecords: 1}},
		{"both unknown", org(timeout, lookup), Gaps{Both: 1}},
		{"overlap counted once", org(missingWeb, missingMail, missingMail, no, no),
			Gaps{Both: 1, MissingRecords: 1, PartialNegatives: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := gaps([]assess.Org{tc.org}); got != tc.want {
				t.Errorf("gaps = %+v, want %+v", got, tc.want)
			}
		})
	}
	if got := gaps(nil); got != (Gaps{}) {
		t.Errorf("empty gaps = %+v", got)
	}
	list := []assess.Org{org(web, no, lookup), org(web, no, missingMail), org(timeout, yes),
		org(missingWeb, lookup), org(timeout), org(web, yes)}
	g := gaps(list)
	if g.WebsiteOnly+g.MailOnly+g.Both != compare(list).Inconclusive || g.MissingRecords != 2 || g.PartialNegatives != 2 {
		t.Errorf("gaps do not reconcile across organisations: %+v", g)
	}
}
