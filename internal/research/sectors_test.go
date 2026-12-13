package research

import (
	"slices"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

func TestSectorsKeepUnpairedOrganisations(t *testing.T) {
	department := func(id string, mail tri.State) assess.Org {
		return assess.Org{
			ID: id, Sector: orgs.SectorCentralGov,
			Coverage: assess.Coverage{WebsitePQ: tri.Yes, HasMail: true, MailPQ: mail},
			Endpoints: []assess.Endpoint{
				{Role: result.RoleWebsite, Host: "shared.example", Shared: true, PQ: tri.Yes},
				{Role: result.RoleMail, Host: id + ".example", PQ: mail},
			},
		}
	}
	register := []assess.Org{
		department("first", tri.Yes),
		{ID: "bank", Sector: orgs.SectorBanks, Coverage: assess.Coverage{WebsitePQ: tri.No}},
		department("second", tri.Unknown),
		department("third", tri.No),
	}
	want := []Sector{
		{ID: orgs.SectorBanks, Comparison: Comparison{
			Total: 1, NoMail: 1, Website: Counts{No: 1},
		}},
		{ID: orgs.SectorCentralGov, Comparison: Comparison{
			Total: 3, Paired: 2, Both: 1, BothAllMail: 1, WebsiteOnly: 1, Inconclusive: 1,
			Website: Counts{Yes: 3}, Mail: Counts{Yes: 1, No: 1, Unknown: 1},
		}},
	}
	if got := sectors(register); !slices.Equal(got, want) {
		t.Fatalf("sector comparisons = %+v, want %+v", got, want)
	}
	if got := sectors(nil); got == nil || len(got) != 0 {
		t.Errorf("empty register should produce an empty array, got %#v", got)
	}
}
