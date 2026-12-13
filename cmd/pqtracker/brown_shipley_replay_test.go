package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/scan"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

const brownFixture = "testdata/brown-shipley"

func buildBrownReplay(t *testing.T, raw string) string {
	t.Helper()
	site := t.TempDir()
	args := []string{"build", "-orgs", brownFixture + "/orgs", "-raw", raw, "-out", site}
	if err := run(t.Context(), args, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	return site
}

// The fixture pairs the Brown Shipley listing at 8cd29ec with the web probes
// attributed to it in the published December 6 run at raw revision 16b799c.
func TestBrownShipleyReplayExports(t *testing.T) {
	site := buildBrownReplay(t, brownFixture+"/raw")
	read := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(site, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var summary struct {
		Orgs []struct {
			ID        string
			Level     json.RawMessage
			AtLeast   *bool `json:"at_least"`
			Coverage  map[string]any
			Reasons   []string
			Endpoints []assess.Endpoint
		} `json:"organisations"`
	}
	if err := json.Unmarshal(read("data/runs/2026-12-06T133651Z.json"), &summary); err != nil {
		t.Fatal(err)
	}
	if len(summary.Orgs) != 1 {
		t.Fatalf("expected Brown Shipley alone, got %d organisations", len(summary.Orgs))
	}
	o := summary.Orgs[0]
	const gap = "This run has no observation for the listed login at www.direct.aviva.co.uk."
	if o.ID != "brown-shipley" || string(o.Level) != "null" || o.AtLeast == nil || *o.AtLeast || !slices.Contains(o.Reasons, gap) ||
		o.Coverage["login_pq"] != "unknown" || o.Coverage["all_web_tls13"] != "unknown" || o.Coverage["login_conclusive"] != true {
		t.Fatalf("incorrect run JSON: %+v", o)
	}
	logins := map[string]tri.State{}
	for _, e := range o.Endpoints {
		if e.Role == result.RoleLogin {
			logins[e.Host] = e.PQ
		}
	}
	aviva, listed := logins["www.direct.aviva.co.uk"]
	if len(logins) != 2 || !listed || aviva != tri.Unknown || logins["www.raisin.com"] != tri.Yes {
		t.Fatalf("incorrect login detail: %v", logins)
	}
	rows, err := csv.NewReader(bytes.NewReader(read("data/latest.csv"))).ReadAll()
	if err != nil || len(rows) != 2 {
		t.Fatalf("CSV rows %d, error %v", len(rows), err)
	}
	for field, want := range map[string]string{"id": "brown-shipley", "level": "", "at_least": "false", "login_pq": "unknown", "all_web_tls13": "unknown", "login_conclusive": "true"} {
		i := slices.Index(rows[0], field)
		if i < 0 || rows[1][i] != want {
			t.Errorf("CSV field %s: want %q, row %v", field, want, rows[1])
		}
	}
	const count = "Listed logins measured: 1 of 2"
	index := string(read("index.html"))
	const bankCoverage = `<tr><th scope="row">Banks and building societies</th><td class="num">1</td><td class="num">1 / 1</td><td class="num">1 / 1</td>`
	if !strings.Contains(index, bankCoverage) {
		t.Error("the sector should count one organisation with a conclusive listed login")
	}
	_, fromOrg, ok := strings.Cut(index, `href="org/brown-shipley.html"`)
	row, _, _ := strings.Cut(fromOrg, "</tr>")
	// The first cell's opening tag precedes the link. The remaining cells
	// begin with level, website, login, API, mail, and all-web TLS 1.3.
	cells := regexp.MustCompile(`(?s)<td[^>]*>(.*?)</td>`).FindAllStringSubmatch(row, -1)
	if !ok || len(cells) != 8 || !strings.Contains(cells[0][1], ">No level</span>") ||
		!strings.HasPrefix(cells[2][1], "Unknown") || !strings.Contains(cells[2][1], count) || cells[5][1] != "Unknown" {
		t.Errorf("unexpected comparison row: %s", row)
	}
	detail := string(read("org/brown-shipley.html"))
	for _, want := range []string{gap, count, "No level", "www.raisin.com", "www.direct.aviva.co.uk"} {
		if !strings.Contains(detail, want) {
			t.Errorf("organisation page missing %q", want)
		}
	}
	for host, want := range map[string]string{"www.raisin.com": "Yes", "www.direct.aviva.co.uk": "Unknown"} {
		_, tail, ok := strings.Cut(detail, `<td role="cell" class="address">`+host+" ")
		endpoint, _, _ := strings.Cut(tail, "</tr>")
		if !ok || !strings.Contains(endpoint, "Post-quantum: "+want+"<br>") {
			t.Errorf("detail for %s: want %s, row %s", host, want, endpoint)
		}
	}
}

// Exercise alternative saved observations for the same two listed logins.
func TestBrownShipleyLoginOutcomes(t *testing.T) {
	for _, tc := range []struct {
		name string
		want tri.State
	}{
		{"both positive", tri.Yes}, {"refusal and missing login", tri.No},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runs, err := scan.ReadAll(brownFixture + "/raw")
			if err != nil || len(runs) != 1 {
				t.Fatalf("reading stored run: %v, count %d", err, len(runs))
			}
			sr := runs[0]
			i := slices.IndexFunc(sr.Records, func(r result.Record) bool { return r.Host == "www.raisin.com" })
			if i < 0 {
				t.Fatal("missing Raisin observation")
			}
			if tc.want == tri.Yes {
				extra := sr.Records[i]
				extra.Host = "www.direct.aviva.co.uk"
				extra.OrgIDs = []string{"brown-shipley"}
				sr.Records = append(sr.Records, extra)
			} else {
				sr.Records[i].Probes = []result.Probe{
					{Name: result.ProbePQOnly, Outcome: result.OutcomeRejected},
					{Name: result.ProbePQP256, Outcome: result.OutcomeRejected},
					{Name: result.ProbePQP384, Outcome: result.OutcomeRejected},
				}
			}
			raw := t.TempDir()
			sr.Run.Endpoints = len(sr.Records)
			if _, err := scan.Write(raw, sr.Run, sr.Records); err != nil {
				t.Fatal(err)
			}
			site := buildBrownReplay(t, raw)
			b, err := os.ReadFile(filepath.Join(site, "data", "runs", sr.Run.RunID+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var summary assess.RunSummary
			if err := json.Unmarshal(b, &summary); err != nil || len(summary.Orgs) != 1 {
				t.Fatalf("reading assessed replay: %v, count %d", err, len(summary.Orgs))
			}
			c := summary.Orgs[0].Coverage
			if c.LoginPQ != tc.want || !c.LoginConclusive {
				t.Errorf("login aggregate %s, conclusive %t", c.LoginPQ, c.LoginConclusive)
			}
		})
	}
}
