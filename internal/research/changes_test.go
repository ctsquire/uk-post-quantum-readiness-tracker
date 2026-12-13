package research

import (
	"slices"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

func TestChangesSharedServices(t *testing.T) {
	// The same hostname handles both services. It gains support on the
	// website and loses it on mail. Two domains share the same mail host.
	observations := func(name, provider string, web, mail tri.State, ids ...string) []assess.Org {
		var orgs []assess.Org
		for _, id := range ids {
			orgs = append(orgs, assess.Org{ID: id, Endpoints: []assess.Endpoint{
				{Host: name, Role: result.RoleWebsite, PQ: web,
					Terminator: assess.Terminator{Kind: assess.KindCDN, Provider: provider}},
				{Host: name, Role: result.RoleMail, MailFor: "x.example", PQ: mail},
				{Host: name, Role: result.RoleMail, MailFor: "y.example", PQ: mail},
			}})
		}
		return orgs
	}
	prev := observations("shared.example", "A", tri.No, tri.Yes, "b", "a", "d")
	curr := observations("SHARED.example", "B", tri.Yes, tri.No, "d", "c", "b")
	want := []Change{
		{Protocol: HTTPS, Matched: 2, Gains: 2, GainHosts: 1, ProviderSwitches: 2, Entered: 1, Left: 1},
		{Protocol: SMTP, Matched: 2, Losses: 2, LossHosts: 1, Entered: 1, Left: 1},
	}
	if got := changes(prev, curr); !slices.Equal(got, want) {
		t.Fatalf("changes = %+v, want %+v", got, want)
	}
}

func TestChangesCoverage(t *testing.T) {
	web := func(id, name, provider string, state tri.State) assess.Org {
		e := assess.Endpoint{Host: name, Role: result.RoleWebsite, PQ: state}
		if provider != "" {
			e.Terminator = assess.Terminator{Kind: assess.KindCDN, Provider: provider}
		}
		return assess.Org{ID: id, Endpoints: []assess.Endpoint{e}}
	}
	prev := []assess.Org{
		web("renamed", "old.example", "A", tri.No),
		web("unknown", "u.example", "A", tri.Unknown),
		web("timeout", "t.example", "A", tri.Yes),
		web("conflict", "shared.example", "", tri.No),
		web("yes", "y.example", "A", tri.Yes),
		web("no", "n.example", "", tri.No),
		web("absent", "a.example", "", tri.Yes),
	}
	curr := []assess.Org{
		web("renamed", "new.example", "B", tri.Yes),
		web("unknown", "u.example", "B", tri.Yes),
		web("timeout", "t.example", "", tri.Unknown),
		web("conflict", "shared.example", "", tri.Yes),
		web("another", "shared.example", "", tri.No),
		web("yes", "y.example", "B", tri.Yes),
		web("no", "n.example", "B", tri.No),
		{ID: "absent", Endpoints: []assess.Endpoint{
			{Host: "a.example", Role: result.RoleWebsite, Missing: true},
			{Host: "a.example", Role: result.RoleLogin, PQ: tri.No},
			{Role: result.RoleMail, MailFor: "a.example", Missing: true},
		}},
	}
	want := []Change{
		{Protocol: HTTPS, Matched: 2, StableYes: 1, StableNo: 1, ProviderSwitches: 1,
			Entered: 2, Left: 2, Inconclusive: 3},
		{Protocol: SMTP},
	}
	if got := changes(prev, curr); !slices.Equal(got, want) {
		t.Fatalf("changes = %+v, want %+v", got, want)
	}
}
