package dashboard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/research"
)

func renderResearch(t *testing.T, runs ...research.Run) string {
	t.Helper()
	dir := t.TempDir()
	report := research.Report{MethodVersion: research.MethodVersion, Runs: runs}
	if err := writeResearch(dir, report, Options{RepoURL: "https://example.test/tracker"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "research.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	for _, invalid := range []string{"NaN", "+Inf", "-Inf", "ZgotmplZ", "0001-01-01", "<no value>"} {
		if strings.Contains(html, invalid) {
			t.Errorf("invalid research output %q", invalid)
		}
	}
	return html
}

func TestResearchEmptyAndInconclusive(t *testing.T) {
	const empty = "No scans have run yet"
	if html := renderResearch(t); !strings.Contains(html, empty) || strings.Contains(html, `id="history"`) {
		t.Error("empty build should explain missing scans and omit trends")
	}

	comparison := research.Comparison{
		Total: 3, NoMail: 2, Inconclusive: 1,
		Website: research.Counts{Unknown: 3}, Mail: research.Counts{Unknown: 1},
	}
	html := renderResearch(t, research.Run{
		RunID: "2026-12-01T030000Z", Date: "2026-12-01", Comparison: comparison,
		Sectors: []research.Sector{{ID: orgs.SectorBanks, Comparison: comparison}},
		Services: []research.Service{
			{Protocol: research.HTTPS},
			{Protocol: research.SMTP, Hosts: research.Counts{Unknown: 1}, BaselineUnknown: 1,
				Providers: []research.Provider{{Name: "Mail", Hosts: research.Counts{Unknown: 1}}}},
		},
	})
	for _, want := range []string{
		"No conclusive comparisons", "Comparing changes requires at least two runs",
		"Banks and building societies", "<td>2</td><td>1</td>", "Completion time unavailable",
		"Mail</th><td>0</td><td>0</td><td>1</td><td>—</td>",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q for one inconclusive run", want)
		}
	}
	if strings.Contains(html, empty) || strings.Contains(html, "0.0%") {
		t.Error("an inconclusive run must not be shown as absent or a zero rate")
	}
}

func TestResearchSameDayHistory(t *testing.T) {
	const date = "2026-12-01"
	const first, last = date + "T030000Z", date + "T063000Z"
	hhi := 10000.0
	html := renderResearch(t,
		research.Run{RunID: first, Date: date, Comparison: research.Comparison{Total: 1, Paired: 1, Neither: 1}},
		research.Run{
			RunID: last, Date: date, PreviousRunID: first, BothWebsiteHosts: 2,
			Comparison: research.Comparison{
				Total: 5, Paired: 3, Both: 2, WebsiteOnly: 1, BothAllMail: 1, NoMail: 1, Inconclusive: 1,
				Website: research.Counts{Yes: 3, Unknown: 2}, Mail: research.Counts{Yes: 2, No: 1, Unknown: 1},
			},
			Changes: []research.Change{{Protocol: research.HTTPS, Matched: 1, Gains: 1, GainHosts: 1}},
			Services: []research.Service{{
				Protocol: research.HTTPS, Hosts: research.Counts{Yes: 3}, Attributed: 2,
				TopOne: 2, TopThree: 2, HHI: &hhi, PositiveCDN: 2, PositiveUnattributed: 1,
				WithoutLeader: research.Counts{Yes: 1}, BaselineUnknown: 2,
				Providers:  []research.Provider{{Name: "Edge <test>", Hosts: research.Counts{Yes: 2}, PositiveOrgs: 2}},
				Algorithms: []research.Algorithm{{Group: "X25519MLKEM768", Targeted: research.Counts{Yes: 2, Unknown: 1}, Negotiated: 1}},
			}},
		})
	for _, want := range []string{
		`href="data/research.csv"`, `href="data/research.json"`, `href="https://arxiv.org/abs/2608.02147"`,
		`id="methods"`, `id="downloads"`, `id="history"`, `id="sectors"`, `id="providers"`, `id="algorithms"`,
		`href="data/runs/` + first + `.json"`, `href="data/runs/` + last + `.json"`,
		"3 of 5 organisations", "1 of those 2", "2 · 66.7%", "2 distinct main website hosts",
		"<td>5</td><td>3</td><td>2</td><td>1</td><td>0</td><td>0</td><td>1</td><td>1</td><td>1</td>",
		"Gains 1", "Edge &lt;test&gt;", "2 of 3 (66.7%)", "HHI 10000",
		"X25519MLKEM768</th><td>2</td><td>0</td><td>1</td><td>1</td>",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing research content %q", want)
		}
	}
	if strings.Contains(html, "Edge <test>") {
		t.Error("unescaped provider name in research page")
	}
}
