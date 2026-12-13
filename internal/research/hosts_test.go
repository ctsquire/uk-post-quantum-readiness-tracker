package research

import (
	"reflect"
	"slices"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

func TestDistinctHostsScope(t *testing.T) {
	edge := assess.Terminator{Kind: assess.KindCDN, Provider: "Example edge"}
	mx := assess.Terminator{Kind: assess.KindMailProvider, Provider: "Example mail"}
	orgs := []assess.Org{
		{ID: "b", Endpoints: []assess.Endpoint{
			{Role: result.RoleWebsite, Host: "Shared.test.", PQ: tri.Yes, Terminator: edge},
			{Role: result.RoleLogin, Host: "shared.test", PQ: tri.No},
			{Role: result.RoleAPI, Host: "api.test", PQ: tri.Yes},
			{Role: result.RoleMail, Host: "shared.test", MailFor: "b.test", PQ: tri.No, Terminator: mx},
			{Role: result.RoleMail, Host: "SHARED.TEST.", MailFor: "also-b.test", PQ: tri.No, Terminator: mx},
		}},
		{ID: "a", Endpoints: []assess.Endpoint{
			{Role: result.RoleWebsite, Host: "shared.test", PQ: tri.Yes, Terminator: edge},
			{Role: result.RoleMail, Host: "shared.test", MailFor: "a.test", PQ: tri.No, Terminator: mx},
			{Role: result.RoleMail, Host: "other.test", MailFor: "a.test", PQ: tri.Unknown},
		}},
		{ID: "c", Endpoints: []assess.Endpoint{
			{Role: result.RoleWebsite, Host: "missing.test", Missing: true},
			{Role: result.RoleMail, MailFor: "failed.test"},
			{Role: result.RoleMail, Host: ".", MailFor: "null.test"},
			{Role: result.RoleMail, Host: "missing.test", Missing: true},
		}},
	}
	wantWeb := []host{{Name: "shared.test", PQ: tri.Yes, Kind: assess.KindCDN, Provider: "Example edge", Orgs: []string{"a", "b"}}}
	wantMail := []host{
		{Name: "other.test", PQ: tri.Unknown, Kind: assess.KindUnknown, Orgs: []string{"a"}},
		{Name: "shared.test", PQ: tri.No, Kind: assess.KindMailProvider, Provider: "Example mail", Orgs: []string{"a", "b"}},
	}
	for protocol, want := range map[string][]host{HTTPS: wantWeb, SMTP: wantMail} {
		if got := distinctHosts(orgs, protocol); !reflect.DeepEqual(got, want) {
			t.Errorf("%s hosts = %+v, want %+v", protocol, got, want)
		}
	}
}

func TestHostConflictsAreOrderIndependent(t *testing.T) {
	edge := assess.Terminator{Kind: assess.KindCDN, Provider: "Edge"}
	other := assess.Terminator{Kind: assess.KindCDN, Provider: "Other"}
	orgs := []assess.Org{
		{ID: "a", Endpoints: []assess.Endpoint{{Role: result.RoleWebsite, Host: "x.test", PQ: tri.No, Terminator: edge}}},
		{ID: "b", Endpoints: []assess.Endpoint{{Role: result.RoleWebsite, Host: "x.test", PQ: tri.Yes, Terminator: edge}}},
		{ID: "c", Endpoints: []assess.Endpoint{{Role: result.RoleWebsite, Host: "x.test", PQ: tri.Yes, Terminator: edge}}},
	}
	check := func(want host) {
		t.Helper()
		for range 2 {
			if got := distinctHosts(orgs, HTTPS); !reflect.DeepEqual(got, []host{want}) {
				t.Errorf("hosts = %+v, want %+v", got, want)
			}
			slices.Reverse(orgs)
		}
	}
	check(host{Name: "x.test", PQ: tri.Unknown, Kind: assess.KindCDN, Provider: "Edge", Orgs: []string{"a", "b", "c"}})
	orgs[0].Endpoints[0].PQ = tri.Yes
	orgs[0].Endpoints[0].Terminator = other
	check(host{Name: "x.test", PQ: tri.Yes, Kind: assess.KindUnknown, Orgs: []string{"a", "b", "c"}})
}

func TestHostAttribution(t *testing.T) {
	orgs := []assess.Org{
		{ID: "a", Endpoints: []assess.Endpoint{{Role: result.RoleWebsite, Host: "a.test", Operator: "Operator",
			Terminator: assess.Terminator{Kind: assess.KindUnknown, Provider: "Network"}}}},
		{ID: "b", Endpoints: []assess.Endpoint{{Role: result.RoleWebsite, Host: "b.test",
			Terminator: assess.Terminator{Kind: assess.KindOwn, Provider: "Cloud network"}}}},
		{ID: "c", Endpoints: []assess.Endpoint{{Role: result.RoleWebsite, Host: "c.test",
			Terminator: assess.Terminator{Kind: assess.KindHostedPlatform, Provider: "Platform"}}}},
	}
	want := []host{
		{Name: "a.test", Kind: assess.KindUnknown, Orgs: []string{"a"}},
		{Name: "b.test", Kind: assess.KindOwn, Orgs: []string{"b"}},
		{Name: "c.test", Kind: assess.KindHostedPlatform, Provider: "Platform", Orgs: []string{"c"}},
	}
	if got := distinctHosts(orgs, HTTPS); !reflect.DeepEqual(got, want) {
		t.Errorf("hosts = %+v, want %+v", got, want)
	}
}
