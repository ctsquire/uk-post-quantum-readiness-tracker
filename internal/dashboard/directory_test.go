package dashboard

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

func TestDirectoryScope(t *testing.T) {
	_, sectors, err := directory(directoryJSON)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{orgs.SectorBanks, orgs.SectorCentralGov, orgs.SectorNHSTrusts, "all"}
	if len(sectors) != 15 || !slices.Equal(sectorOrder, want) {
		t.Fatalf("got %d sectors and chart order %v", len(sectors), sectorOrder)
	}
	seen := map[string]bool{"all": true}
	for _, s := range sectors {
		if seen[s.ID] || s.ID == "" || s.Scope == "" || s.Name == "" || SectorNames[s.ID] != s.Name {
			t.Errorf("invalid sector %+v", s)
		}
		seen[s.ID] = true
		_, err := orgs.Parse([]byte(`{"sector":"` + s.ID + `"}`))
		if (err == nil) != (s.Status == "Measured") {
			t.Errorf("sector %s has status %s and register error %v", s.ID, s.Status, err)
		}
	}
}

func TestInvalidDirectory(t *testing.T) {
	const entry = `{"sector":"insurance","group":"Example","name":"Example Ltd","number":"SC002345","source":"https://example.org/","checked":"2026-12-12"}`
	const council = `{"sector":"local-government","name":"Sample Council","planningID":123,"source":"https://example.gov.uk/","checked":"2026-12-12"}`
	valid := "[" + entry + "," + council + "]"
	if _, _, err := directory([]byte(valid)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := directory([]byte(strings.ReplaceAll(valid, "example.org", "example.org:443"))); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		"[]", valid + "[]", "[" + entry + "," + entry + "]",
		"[" + council + "," + council + "]",
		strings.ReplaceAll(valid, "insurance", "local-government"),
		strings.ReplaceAll(valid, "local-government", "retail"),
		strings.ReplaceAll(valid, "123", "-1"),
		strings.ReplaceAll(valid, `"planningID":123`, `"planningID":123,"number":"01234567"`),
		strings.ReplaceAll(valid, "insurance", "unlisted"),
		strings.ReplaceAll(valid, "insurance", orgs.SectorBanks),
		strings.ReplaceAll(valid, "SC002345", "123"),
		strings.ReplaceAll(valid, "https", "http"),
		strings.ReplaceAll(valid, "example.org", "user@example.org"),
		strings.ReplaceAll(valid, "example.org", "example.org:8443"),
		strings.ReplaceAll(valid, "example.org", "example.org:"),
		strings.ReplaceAll(valid, "example.org", "example..org"),
		strings.ReplaceAll(valid, "example.org", "example.org/%zz"),
		strings.ReplaceAll(valid, "2026-12-12", "2026-02-30"),
		strings.ReplaceAll(valid, "{", `{"score":2,`),
	} {
		if _, _, err := directory([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestDailyWebsites(t *testing.T) {
	reviewed, _, err := directory(directoryJSON)
	if err != nil {
		t.Fatal(err)
	}
	entries, _, err := allEntries()
	if err != nil {
		t.Fatal(err)
	}
	visits, err := DailyWebsites()
	if err != nil {
		t.Fatal(err)
	}
	if len(reviewed) != 58 || len(visits) != len(entries) || len(entries) <= len(reviewed) {
		t.Fatalf("got %d visits for %d entries", len(visits), len(entries))
	}
	for i, c := range entries {
		if visits[i] != (result.WebsiteVisit{ID: c.identity(), URL: c.Source}) {
			t.Errorf("unexpected website for %s: %+v", c.Name, visits[i])
		}
	}
}

func TestWebsiteVisitsOnDashboard(t *testing.T) {
	build := func(runs ...assess.RunSummary) string {
		t.Helper()
		dir := t.TempDir()
		if err := Build(dir, runs, Options{}); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, "index.html"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	sites, err := DailyWebsites()
	if err != nil {
		t.Fatal(err)
	}
	const pending = "No visit recorded for this run"
	previous := assess.RunSummary{RunID: "2026-12-11T030000Z"}
	if html := build(); strings.Count(html, "No visits recorded yet.") != len(sites) || strings.Contains(html, pending) {
		t.Fatal("empty dashboard suggested a scan had run")
	}
	if html := build(previous); strings.Count(html, pending) != len(sites) || strings.Contains(html, "Hybrid key exchange not observed") {
		t.Fatal("missing visits must remain pending")
	}

	at := time.Date(2026, 12, 12, 4, 12, 34, 0, time.FixedZone("UTC+1", 3600))
	visits := slices.Clone(sites[:7])
	for i := range visits {
		visits[i].At, visits[i].Connected, visits[i].KeyExchange = at, true, "X25519MLKEM768"
	}
	visits[1].KeyExchange = "X25519"
	visits[2].Connected, visits[2].KeyExchange = false, ""
	visits[3].KeyExchange = ""
	visits[4].URL += "?old"
	visits[5].ID = "99999999"
	visits[6].At = at.AddDate(0, 0, -1)
	previous.WebsiteVisits = visits[6:]
	latest := assess.RunSummary{RunID: "2026-12-12T030000Z", WebsiteVisits: visits[:6]}
	html := build(previous, latest)
	for i, want := range []string{
		"Hybrid key exchange observed",
		"Hybrid key exchange not observed on this visit",
		"Unknown · Could not connect",
		"Unknown · Key exchange unavailable",
		pending, // changed URL
		pending, // changed identity
		pending, // previous run only
	} {
		site := sites[i]
		_, after, found := strings.Cut(html, `href="`+site.URL+`"`)
		card, _, _ := strings.Cut(after, "</li>")
		if !found || !strings.Contains(card, want) ||
			strings.Contains(card, "<time") != (want != pending) ||
			(want != pending && !strings.Contains(card, "12 Dec 2026 at 03:12:34 UTC")) {
			t.Errorf("%s: expected %q with matching visit time, got %q", site.ID, want, card)
		}
	}
	if strings.Count(html, pending) != len(sites)-4 {
		t.Error("expected exactly four current website results")
	}
}

func TestEnrolledEntries(t *testing.T) {
	const reviewed = `[{"sector":"local-government","name":"Sample Council","planningID":123,"source":"https://example.gov.uk/","checked":"2026-12-12"}]`
	const company = `{"sector":"manufacturing","key":"SC123456","name":"Example Ltd","source":"https://www.example.co.uk/","evidence":"https://www.wikidata.org/wiki/Q1","checked":"2026-12-13"}`
	const provider = `{"sector":"education","key":"ukprn:10000001","name":"Example College","source":"https://example.ac.uk/","evidence":"https://www.wikidata.org/wiki/Q2","checked":"2026-12-13","shared":true}`
	const council = `{"sector":"local-government","key":"gss:S12000005","name":"Example Council","source":"https://example.scot/","evidence":"https://www.wikidata.org/wiki/Q3","checked":"2026-12-13"}`
	const insurer = `{"sector":"insurance","key":"pra-1000986","name":"Example Insurance","source":"https://www.insurer.example/","evidence":"https://register.fca.org.uk/s/search?q=1000986&type=Companies","checked":"2026-12-13"}`
	valid := "[" + company + "," + provider + "," + council + "," + insurer + "]"
	entries, _, err := directoryWith([]byte(reviewed), []byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 5 || entries[1].identity() != "SC123456" || entries[2].identity() != "ukprn:10000001" || entries[3].identity() != "gss:S12000005" || entries[4].identity() != "pra-1000986" {
		t.Fatalf("unexpected enrolled identities %+v", entries)
	}
	if _, _, err := directoryWith([]byte(reviewed), []byte("[]")); err != nil {
		t.Fatalf("an empty enrolment must be allowed: %v", err)
	}
	for _, tc := range []struct{ key, label, link string }{
		{"SC123456", "Companies House SC123456", "https://find-and-update.company-information.service.gov.uk/company/SC123456"},
		{"planning:42", "Planning Data entity 42", "https://www.planning.data.gov.uk/entity/42"},
		{"gss:S12000005", "GSS code S12000005", ""},
		{"ukprn:10000001", "UKPRN 10000001", ""},
	} {
		if label, link := (directoryEntry{Key: tc.key}).Register(); label != tc.label || link != tc.link {
			t.Errorf("Register(%s) = %q, %q", tc.key, label, link)
		}
	}
	for _, bad := range []string{
		strings.ReplaceAll(valid, `"key":"SC123456",`, ""),
		strings.ReplaceAll(valid, `"evidence":"https://www.wikidata.org/wiki/Q1",`, ""),
		strings.ReplaceAll(valid, "ukprn:10000001", "10000001"),
		strings.ReplaceAll(valid, "gss:S12000005", "S12000005"),
		strings.ReplaceAll(valid, "SC123456", "ukprn:10000001"),
		strings.ReplaceAll(valid, "SC123456", "pra-1000987"),
		strings.ReplaceAll(valid, `"sector":"insurance","key":"pra-1000986"`, `"sector":"transport","key":"pra-1000986"`),
		strings.ReplaceAll(valid, "pra-1000986", "pra-01000986"),
		strings.ReplaceAll(valid, "pra-1000986", "pra-"),
		strings.ReplaceAll(valid, "pra-1000986", "PRA-1000986"),
		strings.ReplaceAll(valid, "pra-1000986", "1000986"),
		strings.ReplaceAll(valid, `"key":"SC123456"`, `"key":"SC123456","group":"Example"`),
		strings.ReplaceAll(valid, "https://www.example.co.uk/", "https://www.example.co.uk/about"),
		strings.ReplaceAll(valid, "https://www.wikidata.org/wiki/Q1", "http://www.wikidata.org/wiki/Q1"),
		strings.ReplaceAll(valid, `"sector":"manufacturing"`, `"sector":"`+orgs.SectorBanks+`"`),
		"[" + company + "," + company + "]",
	} {
		if _, _, err := directoryWith([]byte(reviewed), []byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	keyed := strings.Replace(reviewed, `"planningID":123,`, `"planningID":123,"key":"planning:123",`, 1)
	if _, _, err := directoryWith([]byte(keyed), []byte("[]")); err == nil {
		t.Error("reviewed entries must not carry enrolment fields")
	}
	if _, _, err := allEntries(); err != nil {
		t.Fatalf("committed enrolment is invalid: %v", err)
	}
}
