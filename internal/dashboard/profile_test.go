package dashboard

import (
	"slices"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

func TestProfileChanges(t *testing.T) {
	previous := orgScan{
		RunID: "2026-12-13T130015Z",
		Org: assess.Org{Level: new(2), AtLeast: true, Coverage: assess.Coverage{
			HasWebsite: true, WebsitePQ: tri.Yes,
			HasMail: true, MailPQ: tri.Unknown,
		}},
	}
	latest := previous
	latest.RunID = "2026-12-13T130045Z"
	p := orgPage{Scans: []orgScan{latest}}
	if len(p.Changes()) != 0 {
		t.Fatal("single scan showed changes")
	}
	p.Scans = append(p.Scans, previous)
	if len(p.Changes()) != 0 || previous.Start() == latest.Start() {
		t.Fatal("identical results from different scans should have distinct times and no changes")
	}
	if previous.Rating() != "At least level 2" || previous.MailSupport() != "Unknown" {
		t.Fatalf("lower bound or unknown lost: %s, %s", previous.Rating(), previous.MailSupport())
	}
	p.Scans[0].Org.AtLeast = false
	p.Scans[0].Org.Coverage.MailPQ = tri.No
	p.Scans[0].Org.Coverage.HasLogin = true
	want := []profileChange{
		{"Readiness", "At least level 2", "Level 2"},
		{"All mail servers", "Unknown", "No"},
		{"All logins", "Outside scope", "Unknown"},
	}
	if got := p.Changes(); !slices.Equal(got, want) {
		t.Fatalf("changes = %+v, want %+v", got, want)
	}
}
