package research

import (
	"reflect"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

func TestDependencies(t *testing.T) {
	own := assess.Terminator{Kind: assess.KindOwn}
	list := []assess.Org{
		{ID: "a", Endpoints: []assess.Endpoint{
			{Role: result.RoleWebsite, Host: "shared.test", PQ: tri.Yes},
			{Role: result.RoleMail, Host: "shared.test", MailFor: "a.test", PQ: tri.No},
			{Role: result.RoleMail, Host: "SHARED.test.", MailFor: "alias.test", PQ: tri.No},
			{Role: result.RoleMail, Host: "second.test", PQ: tri.Yes},
		}},
		{ID: "b", Endpoints: []assess.Endpoint{
			{Role: result.RoleWebsite, Host: "shared.test", PQ: tri.Yes},
			{Role: result.RoleMail, Host: "shared.test", PQ: tri.No},
			{Role: result.RoleMail, Host: "second.test", PQ: tri.No},
		}},
		{ID: "c", Endpoints: []assess.Endpoint{
			{Role: result.RoleWebsite, Host: "own.test", PQ: tri.Unknown, Terminator: own},
			{Role: result.RoleMail, Host: "second.test", PQ: tri.Yes},
			{Role: result.RoleMail, Host: "third.test", PQ: tri.Yes},
			{Role: result.RoleLogin, Host: "login.test", PQ: tri.Yes, Terminator: own},
		}},
		{ID: "d", Endpoints: []assess.Endpoint{
			{Role: result.RoleWebsite, Host: "missing.test", Missing: true},
			{Role: result.RoleMail, Host: "shared.test", Missing: true},
			{Role: result.RoleMail, MailFor: "failed.test"},
		}},
	}
	want := []Dependency{
		{Protocol: HTTPS, Hosts: Counts{Yes: 1, Unknown: 1}, SharedHosts: 1, SharedOrganisations: 2, LargestHost: 2, ControlledHosts: new(1)},
		{Protocol: SMTP, Hosts: Counts{Yes: 1, No: 1, Unknown: 1}, SharedHosts: 2, SharedOrganisations: 3, LargestHost: 3},
	}
	if got := dependencies(list); !reflect.DeepEqual(got, want) {
		t.Errorf("dependencies = %+v, want %+v", got, want)
	}
}

func TestDependenciesEmpty(t *testing.T) {
	want := []Dependency{{Protocol: HTTPS, ControlledHosts: new(int)}, {Protocol: SMTP}}
	if got := dependencies(nil); !reflect.DeepEqual(got, want) {
		t.Errorf("empty dependencies = %+v, want %+v", got, want)
	}
}
