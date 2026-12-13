package research

import (
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

func TestAnyMail(t *testing.T) {
	yes := assess.Endpoint{Role: result.RoleMail, Host: "a.example", PQ: tri.Yes}
	no := assess.Endpoint{Role: result.RoleMail, Host: "b.example", PQ: tri.No}
	blocked := assess.Endpoint{Role: result.RoleMail, Host: "c.example", PQ: tri.Unknown}
	missing := assess.Endpoint{Role: result.RoleMail, MailFor: "d.example", Missing: true}
	failedLookup := assess.Endpoint{Role: result.RoleMail, MailFor: "e.example", PQ: tri.Unknown}

	for _, tc := range []struct {
		name string
		mail []assess.Endpoint
		want tri.State
	}{
		{"empty", nil, tri.Unknown},
		{"blocked", []assess.Endpoint{blocked}, tri.Unknown},
		{"lookup failed", []assess.Endpoint{no, failedLookup}, tri.Unknown},
		{"missing domain", []assess.Endpoint{missing, no}, tri.Unknown},
		{"one positive suffices", []assess.Endpoint{no, yes, missing}, tri.Yes},
		{"all negative", []assess.Endpoint{no, no}, tri.No},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := assess.Org{Coverage: assess.Coverage{HasMail: true}}
			o.Endpoints = append([]assess.Endpoint{{Role: result.RoleLogin, PQ: tri.Yes}}, tc.mail...)
			if got := anyMail(o); got != tc.want {
				t.Errorf("any mail = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCompareOrganisations(t *testing.T) {
	org := func(id string, web tri.State, mail ...tri.State) assess.Org {
		o := assess.Org{ID: id, Coverage: assess.Coverage{WebsitePQ: web, HasMail: len(mail) > 0}}
		if len(mail) > 0 {
			o.Coverage.MailPQ = tri.And(mail...)
		}
		for i, state := range mail {
			host := state.String() + ".example"
			if i > 0 {
				host = "backup." + host
			}
			o.Endpoints = append(o.Endpoints, assess.Endpoint{
				Role: result.RoleMail, Host: host, Shared: true, PQ: state,
			})
		}
		return o
	}
	got := compare([]assess.Org{
		org("all", tri.Yes, tri.Yes, tri.Yes),
		org("mixed", tri.Yes, tri.Yes, tri.No),
		org("partial", tri.Yes, tri.Yes, tri.Unknown),
		org("web", tri.Yes, tri.No),
		org("mail", tri.No, tri.Yes),
		org("neither", tri.No, tri.No, tri.No),
		org("no-mail", tri.Yes),
		org("no-mail-unknown-web", tri.Unknown),
		org("unknown-mail", tri.Yes, tri.No, tri.Unknown),
		org("unknown-web", tri.Unknown, tri.Yes),
		org("both-unknown", tri.Unknown, tri.Unknown),
	})
	want := Comparison{
		Total: 11, Paired: 6, Both: 3, BothAllMail: 1, WebsiteOnly: 1, MailOnly: 1, Neither: 1,
		NoMail: 2, Inconclusive: 3,
		Website: Counts{Yes: 6, No: 2, Unknown: 3},
		Mail:    Counts{Yes: 5, No: 2, Unknown: 2},
	}
	if got != want {
		t.Fatalf("comparison = %+v, want %+v", got, want)
	}
	if got := compare(nil); got != (Comparison{}) {
		t.Errorf("empty comparison = %+v", got)
	}
}
