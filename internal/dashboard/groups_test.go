package dashboard

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/registers"
)

func TestGroupMemberships(t *testing.T) {
	var filings map[string]tradingReview
	if err := json.Unmarshal(registers.TradingReviews, &filings); err != nil {
		t.Fatal(err)
	}
	var reviews []reviewedGroup
	if err := json.Unmarshal(groupsJSON, &reviews); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"08177676": "Mercuria", "01788823": "Glencore", "04542769": "Glencore"}
	sites, err := DailyWebsites()
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range sites {
		if want[v.ID] != "" || v.URL == "https://mercuria.com/" {
			t.Fatalf("affiliation added to collection: %+v", v)
		}
	}
	want["00525037"], want["03634752"] = "Shell", "Shell"
	covered := map[string]bool{}
	for _, g := range reviews {
		for _, m := range g.Members {
			covered[m.Sector] = true
			if m.Sector != "commodity-trading" {
				continue
			}
			if want[m.MemberID] != g.Group || !strings.EqualFold(m.Name, filings[m.MemberID].Name) {
				t.Fatalf("unexpected group member: %+v", m)
			}
			delete(want, m.MemberID)
		}
	}
	for _, g := range reviews {
		if g.Group == "Jaguar Land Rover" {
			if members := (groupEvidence{reviewedGroup: g}).Entities(); len(members) != 1 || len(members[0].Sectors) != 2 || members[0].MemberID != "01672070" {
				t.Fatalf("lost or duplicated cross-sector affiliation: %+v", members)
			}
		}
	}
	if len(covered) != 15 {
		t.Errorf("reviews cover only %d sectors", len(covered))
	}
	if len(want) > 0 {
		t.Fatalf("missing reviews: %v", want)
	}
}

func TestGroupReviewsInvalid(t *testing.T) {
	entries, sectors, err := allEntries()
	if err != nil {
		t.Fatal(err)
	}
	d, err := makeDirectory(nil, entries, &page{Sectors: sectors})
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{
		{"commodity-trading", "unknown"}, {"08177676", "01170825"}, {"08177676", "8177676"},
		{"04542769", "01788823"}, {"08177676", "04542769"}, {"Mercuria", "GLENCORE!"},
		{"Mercuria", "Glencore"}, {"Mercuria", "..."}, {"2026-12-13", "2026-02-30"},
		{"Jaguar Land Rover Limited", "Another company"}, {"Group company", " "}, {"Mercuria Europe Trading Limited", " "}, {"https://mercuria.com/", "http://mercuria.com/"},
		{"https://mercuria.com/legal/", ""}, {"https://mercuria.com/legal/entities/", "javascript:void(0)"},
		{"01170825", "00525037"}, {"group-entities", "other"}, {`"checked"`, `"level":2,"checked"`},
	} {
		bad := strings.Replace(string(groupsJSON), change[0], change[1], 1)
		if _, err := groupReviews([]byte(bad), d); err == nil {
			t.Errorf("accepted change %q", change)
		}
	}
}

func TestGroupObservationRequiresCurrentExactVisit(t *testing.T) {
	entries, sectors, err := allEntries()
	if err != nil {
		t.Fatal(err)
	}
	v := result.WebsiteVisit{ID: "01170825", URL: "https://www.glencore.com/who-we-are/transparency/group-entities",
		At: time.Date(2026, 12, 12, 3, 0, 0, 0, time.UTC), Connected: true, KeyExchange: "X25519MLKEM768"}
	wrongID, wrongURL, unknown, plain := v, v, v, v
	wrongID.ID = "01788823"
	wrongURL.URL += "/"
	unknown.Connected, unknown.KeyExchange = false, ""
	plain.KeyExchange = "X25519"
	for _, tc := range []struct {
		latest []result.WebsiteVisit
		status string
	}{
		{nil, ""},
		{[]result.WebsiteVisit{wrongID, wrongURL}, ""},
		{[]result.WebsiteVisit{unknown}, "unknown"},
		{[]result.WebsiteVisit{plain}, "non_hybrid"},
	} {
		runs := []assess.RunSummary{{RunID: "old", WebsiteVisits: []result.WebsiteVisit{v}}, {RunID: "latest", WebsiteVisits: tc.latest}}
		d, err := makeDirectory(runs, entries, &page{Sectors: sectors})
		if err != nil {
			t.Fatal(err)
		}
		groups, err := groupReviews(groupsJSON, d)
		if err != nil {
			t.Fatal(err)
		}
		var g groupEvidence
		for _, review := range groups {
			if review.GroupID == "glencore" {
				g = review
			}
		}
		if tc.status == "" {
			if g.Observation != nil || !strings.Contains(g.WebsiteStatus(), "in the latest run") {
				t.Errorf("carried forward or borrowed observation: %+v", g)
			}
		} else if g.Observation == nil || g.Observation.Status != tc.status || g.Observation.RunID != "latest" {
			t.Errorf("unexpected observation: %+v", g.Observation)
		}
	}
}

func TestGroupEvidenceAcrossSectors(t *testing.T) {
	// Real member keys, synthetic relationships. Two sectors share a key.
	keys := map[string]string{
		"banks-and-building-societies": "100014", "central-government": "02e01dc9-a4c4-46d9-b496-a618c89afe62",
		"commodity-trading": "00525037", "education": "10000055", "energy-utilities": "00908982",
		"insurance": "pra-1000986", "local-government": "gss:N09000001", "manufacturing": "00000140",
		"nhs-trusts": "hsc-belfast", "pharmaceuticals": "00711851", "professional-services": "OC303525",
		"retail": "00519500", "technology": "01045967", "telecommunications": "01471587", "transport": "00000140",
	}
	entries, sectors, err := allEntries()
	if err != nil {
		t.Fatal(err)
	}
	g := reviewedGroup{Group: "Example", Website: "https://example.org/", WebsiteSource: "https://example.org/legal", Checked: "2026-12-13"}
	for _, s := range sectors {
		g.Members = append(g.Members, affiliation{s.ID, keys[s.ID], "Member of " + keys[s.ID], "Group company", "https://example.org/members"})
	}
	reviews, err := json.Marshal([]reviewedGroup{g})
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := os.Mkdir(filepath.Join(out, "data"), 0o750); err != nil {
		t.Fatal(err)
	}
	runs := []assess.RunSummary{{RunID: "2026-12-12T030000Z", Date: "2026-12-12"}}
	if err := writeDirectoryPages(out, runs, entries, reviews, &page{Sectors: sectors}); err != nil {
		t.Fatal(err)
	}
	read := func(path string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(out, path+".html"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if strings.Count(read("group/example"), "Member of ") != 14 {
		t.Fatal("incomplete group page")
	}
	for _, s := range sectors {
		html := read("sector/" + s.ID)
		if strings.Count(html, "Member of ") != 1 || !strings.Contains(html, "Member of "+keys[s.ID]) || !strings.Contains(html, "../group/example.html") {
			t.Errorf("wrong membership in %s", s.ID)
		}
		if s.ID == "education" && strings.Contains(html, "Companies House "+keys[s.ID]) {
			t.Error("mislabelled provider key")
		}
	}
}
