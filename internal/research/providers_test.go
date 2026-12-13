package research

import (
	"math"
	"slices"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

func TestProviderConcentration(t *testing.T) {
	hosts := []host{
		{Name: "one", Kind: assess.KindCDN, Provider: "Z", PQ: tri.Yes, Orgs: []string{"a", "b", "c"}},
		{Name: "two", Kind: assess.KindCDN, Provider: "Z", PQ: tri.Yes, Orgs: []string{"a"}},
		{Name: "three", Kind: assess.KindCDN, Provider: "Z", PQ: tri.No, Orgs: []string{"d"}},
		{Name: "four", Kind: assess.KindCDN, Provider: "Z", PQ: tri.Unknown, Orgs: []string{"e", "f"}},
		{Name: "five", Kind: assess.KindHostedPlatform, Provider: "B", PQ: tri.Yes, Orgs: []string{"g"}},
		{Name: "six", Kind: assess.KindCDN, Provider: "A", PQ: tri.Yes, Orgs: []string{"h"}},
		{Name: "seven", Kind: assess.KindCDN, Provider: "C", PQ: tri.Yes, Orgs: []string{"i"}},
		{Name: "eight", Kind: assess.KindCDN, Provider: "D", PQ: tri.No, Orgs: []string{"j"}},
		{Name: "nine", Kind: assess.KindOwn, PQ: tri.Yes, Orgs: []string{"k"}},
		{Name: "ten", Kind: assess.KindUnknown, PQ: tri.Yes, Orgs: []string{"l"}},
		{Name: "eleven", Kind: assess.KindUnknown, PQ: tri.Yes, Orgs: []string{"m"}},
		{Name: "twelve", Kind: assess.KindUnknown, PQ: tri.Unknown, Orgs: []string{"n"}},
	}
	s := service(HTTPS, hosts)
	if s.Protocol != HTTPS || s.Shared != 2 || s.Hosts != (Counts{Yes: 8, No: 2, Unknown: 2}) {
		t.Fatalf("unexpected protocol or host counts: %+v", s)
	}
	if s.PositiveCDN != 4 || s.PositiveHosted != 1 || s.PositiveOwn != 1 || s.PositiveUnattributed != 2 {
		t.Errorf("dependency counts: %+v", s)
	}
	want := []Provider{
		{Name: "Z", Hosts: Counts{Yes: 2, No: 1, Unknown: 1}, PositiveOrgs: 3},
		{Name: "A", Hosts: Counts{Yes: 1}, PositiveOrgs: 1},
		{Name: "B", Hosts: Counts{Yes: 1}, PositiveOrgs: 1},
		{Name: "C", Hosts: Counts{Yes: 1}, PositiveOrgs: 1},
		{Name: "D", Hosts: Counts{No: 1}},
	}
	if !slices.Equal(s.Providers, want) {
		t.Errorf("providers = %+v, want %+v", s.Providers, want)
	}
	// Top shares are 2/8 and 4/8. HHI is 40² + 3 × 20² among five attributed positives.
	if s.Attributed != 5 || s.TopOne != 2 || s.TopThree != 4 || s.HHI == nil || *s.HHI != 2800 {
		t.Errorf("concentration: %+v", s)
	}
	if s.WithoutLeader != (Counts{Yes: 6, No: 1, Unknown: 1}) {
		t.Errorf("without Z: %+v", s.WithoutLeader)
	}
}

func TestProviderTiesAndOverlappingMail(t *testing.T) {
	s := service(SMTP, []host{
		{Name: "mx1", Kind: assess.KindMailProvider, Provider: "B", PQ: tri.Yes, Orgs: []string{"a"}},
		{Name: "mx2", Kind: assess.KindMailProvider, Provider: "A", PQ: tri.Yes, Orgs: []string{"a"}},
		{Name: "mx3", Kind: assess.KindMailProvider, Provider: "A", PQ: tri.Unknown, Orgs: []string{"a"}},
		{Name: "mx4", Kind: assess.KindMailProvider, Provider: "C", PQ: tri.Yes, Orgs: []string{"a"}},
	})
	if s.Protocol != SMTP || s.PositiveHosted != 3 || s.TopThree != 3 ||
		s.HHI == nil || math.Abs(*s.HHI-10000.0/3) > 1e-9 {
		t.Fatalf("equal shares: %+v", s)
	}
	if s.Providers[0].Name != "A" || s.WithoutLeader != (Counts{Yes: 2}) {
		t.Errorf("tie should remove A only: %+v", s)
	}
	for _, p := range s.Providers {
		if p.PositiveOrgs != 1 {
			t.Errorf("shared customer should count once for each provider: %+v", p)
		}
	}
}

func TestProviderConcentrationLimits(t *testing.T) {
	for _, hosts := range [][]host{
		nil,
		{{Name: "one", Kind: assess.KindCDN, Provider: "A", PQ: tri.No}},
		{{Name: "one", Kind: assess.KindUnknown, PQ: tri.Yes}},
	} {
		s := service(HTTPS, hosts)
		if s.HHI != nil || s.Attributed != 0 || s.TopOne != 0 || s.TopThree != 0 || s.WithoutLeader != s.Hosts || s.Providers == nil {
			t.Errorf("no attributed positives: %+v", s)
		}
	}
	s := service(HTTPS, []host{{Name: "one", Kind: assess.KindCDN, Provider: "A", PQ: tri.Yes}})
	if s.HHI == nil || *s.HHI != 10000 || s.TopOne != 1 || s.TopThree != 1 || s.WithoutLeader != (Counts{}) {
		t.Errorf("single provider: %+v", s)
	}
}
