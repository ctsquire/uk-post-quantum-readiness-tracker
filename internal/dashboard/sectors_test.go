package dashboard

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
)

func TestDirectoryPages(t *testing.T) {
	dir := t.TempDir()
	read := func(path string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	check := func(path string, want ...string) {
		t.Helper()
		html := read(path)
		for _, s := range want {
			if !strings.Contains(html, s) {
				t.Errorf("%s missing %q", path, s)
			}
		}
	}
	entries, sectors, err := allEntries()
	if err != nil {
		t.Fatal(err)
	}
	if err := Build(dir, nil, Options{}); err != nil {
		t.Fatal(err)
	}
	check("index.html", `href="compare.html"`, `href="data/directory.json"`)
	for _, s := range sectors {
		path := "sector/" + s.ID + ".html"
		check("index.html", `href="`+path+`"`)
		check(path, siteURL+path, "No scans have run yet.")
	}
	check("sector/local-government.html", "https://www.planning.data.gov.uk/entity/195")
	check("group/glencore.html", "No visits recorded yet.", "No group website observation recorded.")
	check("group/mercuria.html", "No group website observation recorded.", "Companies House 08177676",
		"https://mercuria.com/legal/entities/", "https://mercuria.com/legal/", "2026-12-13", "UK entity readiness")
	check("sector/commodity-trading.html", "08177676", "01788823", "04542769", "../group/mercuria.html", "Affiliation source")
	if strings.Contains(read("group/mercuria.html"), "Website visits only") {
		t.Fatal("presented an affiliation as a directory visit")
	}
	// Every identity link names a record: none may point at an empty company number.
	for _, path := range append([]string{"index.html"}, func() (paths []string) {
		for _, s := range sectors {
			paths = append(paths, "sector/"+s.ID+".html")
		}
		return
	}()...) {
		if page := read(path); strings.Contains(page, `company-information.service.gov.uk/company/"`) || strings.Contains(page, "Companies House </a>") {
			t.Fatalf("%s links an empty Companies House identity", path)
		}
	}
	check("sector/education.html", "UKPRN 1")
	check("sector/local-government.html", "GSS code ")
	if strings.Count(read("data/directory.json"), `"history": []`) != len(entries)+len(sectors) {
		t.Fatal("expected empty arrays for all histories")
	}

	sites, err := DailyWebsites()
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 12, 4, 0, 0, 0, time.FixedZone("UTC+1", 3600))
	for i := range sites {
		sites[i].Connected, sites[i].KeyExchange, sites[i].At = true, "X25519MLKEM768", at
	}
	sites[1].KeyExchange = "X25519"
	sites[2].Connected, sites[2].KeyExchange = false, ""
	sites[3].KeyExchange = ""
	sites[4].URL += "#changed"
	sites[5].ID = "99999999"
	level := 2
	runs := []assess.RunSummary{
		{RunID: "2026-12-11T030000Z", Date: "2026-12-11"},
		{RunID: "2026-12-12T030000Z", Date: "2026-12-12", WebsiteVisits: sites[:6],
			Orgs: []assess.Org{{ID: "bank", Name: "Example", Sector: orgs.SectorBanks, Level: &level, AtLeast: true},
				{ID: "other", Name: "Other", Sector: orgs.SectorBanks}},
			Counts:        map[string][6]int{orgs.SectorBanks: {0, 0, 1, 0, 0, 1}},
			AtLeastCounts: map[string][5]int{orgs.SectorBanks: {0, 0, 1}}},
	}
	if err := Build(dir, runs, Options{Build: assess.BuildSource{RawCommit: "pinned"}}); err != nil {
		t.Fatal(err)
	}
	var d directoryExport
	if err := json.Unmarshal([]byte(read("data/directory.json")), &d); err != nil {
		t.Fatal(err)
	}
	if d.SchemaVersion != 1 || d.RawCommit != "pinned" || len(d.Entries) != len(entries) || len(d.Sectors) != len(sectors) {
		t.Fatal("directory metadata or size changed")
	}
	groups := map[string]groupEvidence{}
	for _, g := range d.Groups {
		groups[g.GroupID] = g
	}
	if groups["mercuria"].GroupID == "" || groups["mercuria"].Observation != nil ||
		groups["glencore"].DirectoryID != "01170825" || groups["glencore"].Scope != "group_website_only" {
		t.Fatalf("unexpected group evidence: %+v", d.Groups)
	}
	// Even a matching visit to a company-specific page cannot supply group evidence.
	if groups["shell"].Observation != nil || groups["octopus-energy"].Observation != nil || groups["bt"].Observation != nil {
		t.Fatal("reused a company-specific page as a group observation")
	}
	if o := groups["edf"].Observation; o == nil || o.Status != "unknown" || groups["edf"].DirectoryID != "02228297" {
		t.Fatal("did not preserve an inconclusive group-page result")
	}
	if o := groups["glencore"].Observation; o == nil || o.Status != "hybrid" || !o.At.Equal(at) || o.RunID != runs[1].RunID {
		t.Fatalf("unexpected observation: %+v", o)
	}
	for i, c := range d.Entries {
		if c.ID != entries[i].identity() || c.Source != entries[i].Source || len(c.History) != 2 || c.History[0].Visit != nil || c.History[0].Status != "missing" {
			t.Fatalf("incorrect identity or historical match for %+v", c)
		}
		if c.GroupID != "" {
			path := "group/" + c.GroupID + ".html"
			check("index.html", `href="`+path+`"`)
			check(path, siteURL+path, c.Number, c.Source, c.Checked, "Website visits only", `../sector/`+c.Sector+`.html`)
			if strings.Contains(read(path), "Latest level") {
				t.Fatal("scored a website visit")
			}
		}
	}
	for i, status := range []string{"hybrid", "non_hybrid", "unknown", "unknown", "missing", "missing"} {
		h := d.Entries[i].History[1]
		if h.RunID != runs[1].RunID || h.Status != status || (h.Visit == nil) != (status == "missing") {
			t.Errorf("entry %d: %+v", i, h)
		}
	}
	for _, s := range d.Sectors {
		latest := s.History[1]
		if s.Assessed {
			if latest.Visits != nil || *latest.Counts != runs[1].Counts[s.ID] || *latest.Minimums != runs[1].AtLeastCounts[s.ID] {
				t.Errorf("incorrect readiness counts for %s", s.ID)
			}
			continue
		}
		sample := 0
		for _, entry := range entries {
			if entry.Sector == s.ID {
				sample++
			}
		}
		want := visitCounts{Missing: sample}
		switch s.ID {
		case "commodity-trading":
			want = visitCounts{Hybrid: 1, NonHybrid: 1, Missing: sample - 2}
		case "energy-utilities":
			want = visitCounts{Unknown: 2, Missing: sample - 2} // enrolled entries had no visit
		}
		if latest.Counts != nil || latest.Minimums != nil || *latest.Visits != want || s.History[0].Visits.Missing != sample {
			t.Errorf("incorrect visit counts for %s: %+v", s.ID, latest)
		}
	}
	check("sector/"+orgs.SectorBanks+".html", "At least level 2", "No level", "../org/bank.html", `class="seg l2 minimum"`, runs[0].RunID, runs[1].RunID)
	check("group/glencore.html", "Group page only · Hybrid key exchange observed", "Glencore UK Ltd. (01170825)", "01788823", "04542769", "12 Dec 2026 at 03:00:00 UTC", "X25519MLKEM768")
	check("sector/energy-utilities.html", "Unknown · Could not connect", "Unknown · Key exchange unavailable")
	check("group/bt.html", "No visit recorded for this run")
	if strings.Contains(read("group/bt.html"), "X25519") {
		t.Fatal("included result from different page")
	}
}

func TestDirectoryOutputOwnership(t *testing.T) {
	for _, path := range []string{"data/directory.json", "sector/insurance.html", "group/glencore.html", "group/mercuria.html"} {
		dir := t.TempDir()
		target := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte("unrelated"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := Build(dir, nil, Options{}); err == nil {
			t.Fatalf("claimed unrelated %s", path)
		}
		if b, err := os.ReadFile(target); err != nil || string(b) != "unrelated" {
			t.Fatalf("changed unrelated %s", path)
		}
	}
	owned := map[string]bool{}
	const previous = `{"schema_version":1,"sectors":[{"id":"sector-a"}],"entries":[{"group_id":"old-group"}],"group_evidence":[{"group_id":"retired"}]}`
	if err := previousDirectoryOutputs([]byte(previous), owned); err != nil || !owned["sector/sector-a.html"] || !owned["group/old-group.html"] || !owned["group/retired.html"] {
		t.Fatalf("previous directory ownership: %v, %v", owned, err)
	}
	for _, id := range []string{"sector-a", "old-group", "retired"} {
		if previousDirectoryOutputs([]byte(strings.Replace(previous, id, "../outside", 1)), owned) == nil {
			t.Fatal("accepted unsafe previous path")
		}
	}
}
