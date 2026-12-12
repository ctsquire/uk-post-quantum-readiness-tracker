package dashboard

import (
	"slices"
	"strings"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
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
		strings.ReplaceAll(valid, "2026-12-12", "2026-02-30"),
		strings.ReplaceAll(valid, "{", `{"score":2,`),
	} {
		if _, _, err := directory([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
