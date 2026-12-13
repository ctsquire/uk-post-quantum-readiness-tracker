package research

import (
	"reflect"
	"slices"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

func TestRegisterEvidenceIsSeparateFromScope(t *testing.T) {
	list := []orgs.Organisation{
		{ID: "listed", MailDomains: []orgs.Domain{{Domain: "a.example"}, {Domain: "b.example"}}},
		{ID: "monzo-bank", MailDomains: []orgs.Domain{{Domain: "monzo.com"}}},
		{ID: "food-standards-agency", Endpoints: []orgs.Endpoint{{Role: result.RoleAPI, Host: "api.ratings.food.gov.uk"}}},
		{ID: "first"}, {ID: "second"}, {ID: "pending"}, {ID: "company"}, {ID: "group"}, {ID: "own"},
	}
	evidence := []orgs.MailEvidence{
		{OrgID: "first", Category: "shared_national", Service: "NHSmail", Reviewed: "2026-12-06", Confidence: "documented"},
		{OrgID: "second", Category: "shared_national", Service: "nhsmail", Reviewed: "2026-12-05", Confidence: "documented"},
		{OrgID: "pending", Category: "unverified", Service: "NHSmail", Reviewed: "2026-12-07", Confidence: "indirect"},
		{OrgID: "company", Category: "commercial", Service: "Example", Reviewed: "2026-12-06", Confidence: "documented"},
		{OrgID: "group", Category: "group", Service: "Example", Reviewed: "2026-12-06", Confidence: "documented"},
		{OrgID: "own", Category: "organisation_specific", Reviewed: "2026-12-06", Confidence: "documented"},
	}
	want := RegisterSummary{
		Total: 9, InScope: 1, ReferenceOnly: 1, Missing: 1, Documented: 5, Unverified: 1,
		OldestReview: "2026-12-05", NewestReview: "2026-12-07",
		Services: []ServiceUse{
			{Category: "commercial", Service: "Example", Organisations: 1},
			{Category: "group", Service: "Example", Organisations: 1},
			{Category: "shared_national", Service: "NHSmail", Organisations: 2},
		},
	}
	for range 2 {
		if got := summariseRegister(list, evidence); !reflect.DeepEqual(got, want) {
			t.Fatalf("register = %+v, want %+v", got, want)
		}
		slices.Reverse(list)
	}
}

func TestRegisterWithoutReviewHistory(t *testing.T) {
	if got := summariseRegister(nil, nil); !reflect.DeepEqual(got, RegisterSummary{Services: []ServiceUse{}}) {
		t.Fatalf("empty register = %+v", got)
	}
	list := []orgs.Organisation{
		{ID: "monzo-bank", MailDomains: []orgs.Domain{{Domain: "monzo.com"}, {Domain: "listed.example"}}},
		{ID: "other", Register: orgs.Register{Checked: "2026-12-01"}},
	}
	want := RegisterSummary{Total: 2, InScope: 1, Missing: 1, Services: []ServiceUse{}}
	if got := summariseRegister(list, nil); !reflect.DeepEqual(got, want) {
		t.Fatalf("legacy register = %+v, want %+v", got, want)
	}
}
