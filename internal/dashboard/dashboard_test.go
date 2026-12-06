package dashboard

import (
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

func TestBuildEmpty(t *testing.T) {
	dir := t.TempDir()
	if err := Build(dir, nil, Options{RepoURL: "https://github.com/x/y"}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "No scans have run yet") {
		t.Fatal("empty state missing")
	}
}

func TestBuildSearchMetadata(t *testing.T) {
	const base = "https://ctsquire.github.io/uk-post-quantum-readiness-tracker/"
	const sitemapNamespace = "http://www.sitemaps.org/schemas/sitemap/0.9"
	example := assess.Org{ID: "example", Name: `Example "A" & Trust`}
	previous := assess.Org{ID: "previous", Name: "Previous Bank"}
	staticPages := []struct {
		file, path, title, description string
	}{
		{"index.html", "", "UK Post-Quantum Cryptography Adoption | Readiness Tracker", "Daily measurements of post-quantum TLS on public web and inbound mail endpoints"},
		{"quantum.html", "quantum.html", "Quantum resources and TLS certificate keys", "Compare estimates of the quantum computing resources"},
	}
	for _, tc := range []struct {
		name string
		runs []assess.RunSummary
		urls []string
	}{
		{name: "empty", urls: []string{base, base + "quantum.html"}},
		{
			name: "with history",
			runs: []assess.RunSummary{
				{RunID: "older", Orgs: []assess.Org{previous, example}},
				{RunID: "newer", Orgs: []assess.Org{example}},
			},
			urls: []string{base, base + "quantum.html", base + "org/example.html", base + "org/previous.html"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := Build(dir, tc.runs, Options{}); err != nil {
				t.Fatal(err)
			}
			read := func(path string) []byte {
				t.Helper()
				b, err := os.ReadFile(filepath.Join(dir, path))
				if err != nil {
					t.Fatal(err)
				}
				return b
			}
			checkHead := func(file, url, title, description string) {
				t.Helper()
				head, _, ok := strings.Cut(string(read(file)), "</head>")
				if !ok {
					t.Fatalf("%s has no closing head tag", file)
				}
				for _, want := range []string{
					"<title>" + title + "</title>",
					`<meta name="description" content="` + description,
					`<link rel="canonical" href="` + url + `">`,
				} {
					if strings.Count(head, want) != 1 {
						t.Errorf("%s head should contain exactly one %q", file, want)
					}
				}
			}
			for _, page := range staticPages {
				checkHead(page.file, base+page.path, page.title, page.description)
			}
			if len(tc.runs) > 0 {
				const prefix = "See post-quantum encryption results and scan history for the public endpoints checked for "
				checkHead("org/example.html", base+"org/example.html", "Example &#34;A&#34; &amp; Trust | Post-quantum TLS readiness", prefix+`Example &#34;A&#34; &amp; Trust.">`)
				checkHead("org/previous.html", base+"org/previous.html", "Previous Bank | Post-quantum TLS readiness", prefix+`Previous Bank.">`)
			}
			var sitemap struct {
				XMLName xml.Name
				URLs    []struct {
					Location string `xml:"loc"`
				} `xml:"url"`
			}
			if err := xml.Unmarshal(read("sitemap.xml"), &sitemap); err != nil {
				t.Fatal(err)
			}
			if sitemap.XMLName != (xml.Name{Space: sitemapNamespace, Local: "urlset"}) {
				t.Errorf("unexpected sitemap root: %v", sitemap.XMLName)
			}
			got := make([]string, 0, len(sitemap.URLs))
			for _, entry := range sitemap.URLs {
				got = append(got, entry.Location)
			}
			if !reflect.DeepEqual(got, tc.urls) {
				t.Errorf("sitemap URLs = %v, want %v", got, tc.urls)
			}
		})
	}
}

func TestBuildEscapesAndRenders(t *testing.T) {
	o := orgs.Organisation{ID: "x", Name: `<script>alert(1)</script> Trust`, Sector: orgs.SectorNHSTrusts,
		Endpoints: []orgs.Endpoint{{Host: "www.x.test", Role: result.RoleWebsite}}}
	rec := result.Record{Host: "www.x.test", Role: result.RoleWebsite, OrgIDs: []string{"x"},
		Network: &result.Network{ASN: 13335},
		Probes: []result.Probe{
			{Name: result.ProbeBaseline, Outcome: result.OutcomeAccepted, Version: "TLS 1.3"},
			{Name: result.ProbePQOnly, Outcome: result.OutcomeAccepted},
			{Name: result.ProbeTLS10, Outcome: result.OutcomeRejected, Alert: "protocol_version"},
			{Name: result.ProbeTLS11, Outcome: result.OutcomeRejected, Alert: "protocol_version"},
		}}
	s := assess.Summarise([]orgs.Organisation{o}, result.Run{RunID: "2026-12-07T030000Z", Vantage: "test"}, []result.Record{rec})
	dir := t.TempDir()
	if err := Build(dir, []assess.RunSummary{s}, Options{RepoURL: "https://github.com/x/y"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "index.html"))
	html := string(b)
	if strings.Contains(html, "<script>alert(1)") {
		t.Fatal("organisation name not escaped")
	}
	for _, want := range []string{"via Cloudflare", "NHS trusts", "Exact level 2"} {
		if !strings.Contains(html, want) {
			t.Errorf("page missing %q", want)
		}
	}
	for _, f := range []string{"data/latest.json", "data/history.json", "data/runs/2026-12-07T030000Z.json"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Error(err)
		}
	}
	if !strings.Contains(html, `href="quantum.html">Certificate keys</a>`) {
		t.Error("certificate heading does not link to the resource page")
	}
	resourcePage, err := os.ReadFile(filepath.Join(dir, "quantum.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"RSA-2048", "ECDSA P-256", "not predict when"} {
		if !strings.Contains(string(resourcePage), want) {
			t.Errorf("resource page missing %q", want)
		}
	}
}

func TestHistoryPagesAndCSV(t *testing.T) {
	o := assess.Org{ID: "example", Name: `<script>bad</script>, Trust`, Sector: "nhs-trusts", Reasons: []string{"Reason <one>"}, Endpoints: []assess.Endpoint{{Host: "host.example", Role: result.RoleWebsite, Legacy: tri.Yes, NoFS: tri.No}, {Host: "mail.example", Role: result.RoleMail, Encrypted: tri.No}}}
	a := assess.RunSummary{RunID: "first", Date: "2026-01-01", Orgs: []assess.Org{o}, Counts: map[string][6]int{"all": {0, 0, 0, 0, 0, 1}}}
	b := a
	b.RunID = "second"
	b.Date = "2026-01-02"
	dir := t.TempDir()
	if err := Build(dir, []assess.RunSummary{a, b}, Options{}); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(dir, "org", "example.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"&lt;script&gt;bad&lt;/script&gt;", "first", "second", "Reason &lt;one&gt;", "host.example", "Legacy TLS: Yes", "Accepts no forward secrecy: No", "Mail encrypted: No"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("organisation page missing %q", want)
		}
	}
	if strings.Contains(string(page), "<script>bad") {
		t.Fatal("unescaped organisation name")
	}
	index, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"org/example.html", "data/latest.csv", "first", "second", "No level", "width: 100%"} {
		if !strings.Contains(string(index), want) {
			t.Errorf("index missing %q", want)
		}
	}
	f, err := os.Open(filepath.Join(dir, "data", "latest.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[1][0] != "second" || rows[1][3] != o.Name {
		t.Fatalf("unexpected CSV: %#v", rows)
	}
	if len(rows[0]) != len(rows[1]) || !strings.Contains(strings.Join(rows[0], ","), "mail_encrypted") {
		t.Fatalf("coverage missing: %#v", rows)
	}
}

func TestReadinessCountsDistinguishLowerBounds(t *testing.T) {
	list := []orgs.Organisation{
		{ID: "exact", Name: "Exact", Sector: orgs.SectorBanks},
		{ID: "minimum", Name: "Minimum", Sector: orgs.SectorBanks},
		{ID: "unknown", Name: "Unknown", Sector: orgs.SectorBanks},
	}
	records := []result.Record{
		{Host: "exact.example", Role: result.RoleWebsite, OrgIDs: []string{"exact"}},
		{Host: "minimum.example", Role: result.RoleWebsite, OrgIDs: []string{"minimum"}},
	}
	for i := range records {
		records[i].Probes = []result.Probe{
			{Name: result.ProbeBaseline, Outcome: result.OutcomeAccepted, Version: "TLS 1.3"},
			{Name: result.ProbeTLS10, Outcome: result.OutcomeRejected, Alert: "protocol_version"},
			{Name: result.ProbeTLS11, Outcome: result.OutcomeRejected, Alert: "protocol_version"},
		}
	}
	for _, name := range []string{result.ProbePQOnly, result.ProbePQP256, result.ProbePQP384} {
		records[0].Probes = append(records[0].Probes, result.Probe{Name: name, Outcome: result.OutcomeRejected})
	}
	earlier := assess.Summarise(list, result.Run{RunID: "earlier"}, records[1:])
	latest := assess.Summarise(list, result.Run{RunID: "latest"}, records)
	dir := t.TempDir()
	if err := Build(dir, []assess.RunSummary{earlier, latest}, Options{}); err != nil {
		t.Fatal(err)
	}
	read := func(path string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	rows, err := csv.NewReader(strings.NewReader(read("data/latest.csv"))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var exported [][]string
	for _, row := range rows[1:] {
		exported = append(exported, row[5:8])
	}
	wantRows := [][]string{{"1", "false", "no"}, {"1", "true", "unknown"}, {"", "false", "unknown"}}
	if !reflect.DeepEqual(exported, wantRows) {
		t.Fatalf("exported levels and website results = %v, want %v", exported, wantRows)
	}

	for _, path := range []string{"data/latest.json", "data/runs/latest.json"} {
		var run assess.RunSummary
		if err := json.Unmarshal([]byte(read(path)), &run); err != nil {
			t.Fatal(err)
		}
		for _, sector := range []string{"all", orgs.SectorBanks} {
			if counts, atLeast := run.Counts[sector], run.AtLeastCounts[sector]; counts != [6]int{0, 2, 0, 0, 0, 1} || atLeast != [5]int{0, 1} {
				t.Errorf("%s, %s: counts %v, lower bounds %v", path, sector, counts, atLeast)
			}
		}
	}
	var history []struct {
		Counts        [6]int `json:"level_counts_all"`
		AtLeastCounts [5]int `json:"level_at_least_counts_all"`
	}
	if err := json.Unmarshal([]byte(read("data/history.json")), &history); err != nil {
		t.Fatal(err)
	}
	if len(history) != 2 || history[0].Counts != [6]int{0, 1, 0, 0, 0, 2} || history[1].Counts != [6]int{0, 2, 0, 0, 0, 1} ||
		history[0].AtLeastCounts != [5]int{0, 1} || history[1].AtLeastCounts != [5]int{0, 1} {
		t.Errorf("unexpected history export: %+v", history)
	}

	index := read("index.html")
	for _, want := range []string{
		`aria-label="Banks and building societies, 3 organisations. Exact level 1: 1. At least level 1: 1. No level: 1."`,
		`aria-label="All organisations, 3 organisations. Exact level 1: 1. At least level 1: 1. No level: 1."`,
		`class="seg l1 minimum" style="--c: var(--l1); flex: 1 1 0" data-tip="At least level 1: 1 (33.33%)"`,
		`<div class="name">Exact level 1: Modern, not quantum-safe</div>`,
		`<div class="name">At least level 1</div>`,
		`<th scope="col">Exact level 1</th><th scope="col">At least level 1</th>`,
		`<a class="small" href="data/runs/earlier.json">earlier</a></th><td class="num">0</td><td class="num">0</td><td class="num">1</td>`,
		`<a class="small" href="data/runs/latest.json">latest</a></th><td class="num">0</td><td class="num">1</td><td class="num">1</td>`,
	} {
		if !strings.Contains(index, want) {
			t.Errorf("index missing %q", want)
		}
	}
}

func TestRejectUnsafeOrgID(t *testing.T) {
	err := Build(t.TempDir(), []assess.RunSummary{{Orgs: []assess.Org{{ID: "../escape"}}}}, Options{})
	if err == nil {
		t.Fatal("unsafe ID accepted")
	}
}
