package dashboard

import (
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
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
	if strings.Contains(string(b), "Suggested citation") || strings.Contains(string(b), "data/latest.csv") {
		t.Fatal("empty dashboard offers an assessment citation or CSV")
	}
}

func TestAssessmentCitationFollowsLatestCSV(t *testing.T) {
	dir := t.TempDir()
	runs := []assess.RunSummary{
		{RunID: "2026-01-01T235959Z", Date: "2026-01-01"},
		{RunID: "2026-01-02T000001Z", Date: "2026-01-02"},
	}
	for i, run := range runs {
		runs[i].Orgs = []assess.Org{{ID: "example", Name: "Example", Sector: "nhs-trusts"}}
		if err := Build(dir, runs[:i+1], Options{}); err != nil {
			t.Fatal(err)
		}
		export, err := os.ReadFile(filepath.Join(dir, "data", "latest.csv"))
		if err != nil {
			t.Fatal(err)
		}
		rows, err := csv.NewReader(strings.NewReader(string(export))).ReadAll()
		if err != nil || len(rows) != 2 || len(rows[1]) < 2 || rows[1][0] != run.RunID || rows[1][1] != run.Date {
			t.Fatalf("unexpected export for %s: %v (%v)", run.RunID, rows, err)
		}
		html, err := os.ReadFile(filepath.Join(dir, "index.html"))
		if err != nil {
			t.Fatal(err)
		}
		_, after, ok := strings.Cut(string(html), `href="data/latest.csv" download`)
		citation, _, next := strings.Cut(after, "</p>")
		archive := "data/runs/" + run.RunID + ".json"
		if !ok || !next || !strings.Contains(citation, "changes after each refresh") ||
			!strings.Contains(citation, "Suggested citation") || !strings.Contains(citation, run.Date+" UTC") ||
			!strings.Contains(citation, `href="`+archive+`"`) || strings.Count(citation, "data/runs/") != 1 {
			t.Fatalf("incorrect citation for %s: %s", run.RunID, citation)
		}
		data, err := os.ReadFile(filepath.Join(dir, archive))
		if err != nil {
			t.Fatal(err)
		}
		var saved assess.RunSummary
		if err := json.Unmarshal(data, &saved); err != nil || saved.RunID != run.RunID {
			t.Fatalf("incorrect archive for %s: %s (%v)", run.RunID, saved.RunID, err)
		}
	}
}

func TestDocumentedControlHeadline(t *testing.T) {
	for _, tc := range []struct {
		count int
		want  string
	}{
		{0, "0 of 3 web addresses checked"},
		{2, "2 of 3 web addresses checked"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			// The only positive measurement has an unverified operator.
			run := assess.RunSummary{RunID: "2026-12-07T030000Z", Edge: assess.EdgeStats{
				Total: 3, DocumentedControl: tc.count, PQUnknownWho: 1, NotPQ: 1, Unknown: 1,
			}}
			dir := t.TempDir()
			if err := Build(dir, []assess.RunSummary{run}, Options{}); err != nil {
				t.Fatal(err)
			}
			page, err := os.ReadFile(filepath.Join(dir, "index.html"))
			if err != nil {
				t.Fatal(err)
			}
			html := string(page)
			if !strings.Contains(html, tc.want) || strings.Contains(html, "cannot confirm either level") != (tc.count == 0) {
				t.Errorf("missing or incorrect evidence summary for %s", tc.want)
			}
			data, err := os.ReadFile(filepath.Join(dir, "data", "latest.json"))
			if err != nil {
				t.Fatal(err)
			}
			var export struct {
				Hosts map[string]int `json:"web_hosts"`
			}
			if err := json.Unmarshal(data, &export); err != nil {
				t.Fatal(err)
			}
			if got, ok := export.Hosts["documented_control"]; !ok || got != tc.count || export.Hosts["total"] != 3 {
				t.Errorf("incorrect web_hosts export: %v", export.Hosts)
			}
		})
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
		{"index.html", "", "UK Post-Quantum Readiness Tracker | Banks, NHS and Government", "Track post-quantum TLS on public websites and incoming email for UK banks, building societies, NHS trusts and government departments"},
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
				{RunID: "2026-01-01T030000Z", Orgs: []assess.Org{previous, example}},
				{RunID: "2026-01-02T030000Z", Orgs: []assess.Org{example}},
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
			head, _, _ := strings.Cut(string(read("index.html")), "</head>")
			for _, name := range []string{"google-site-verification", "msvalidate.01"} {
				prefix := `<meta name="` + name + `" content="`
				_, rest, found := strings.Cut(head, prefix)
				if !found || strings.HasPrefix(rest, `"`) || strings.Contains(rest, prefix) {
					t.Errorf("expected one nonempty %s verification tag in the homepage head", name)
				}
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
			tc.urls = append(tc.urls, base+"compare.html", base+"coverage.html", base+"registers.html", base+"research.html", base+"paired-coverage.html")
			for _, sector := range orgs.Sectors() {
				tc.urls = append(tc.urls, base+"sector/"+sector.ID+".html")
			}
			var directory directoryExport
			if err := json.Unmarshal(read("data/directory.json"), &directory); err != nil {
				t.Fatal(err)
			}
			var groups []string
			for _, item := range directory.Entries {
				if item.GroupID != "" {
					groups = append(groups, item.GroupID)
				}
			}
			for _, item := range directory.Groups {
				groups = append(groups, item.GroupID)
			}
			slices.Sort(groups)
			for _, id := range slices.Compact(groups) {
				tc.urls = append(tc.urls, base+"group/"+id+".html")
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

func TestWebSummariesWithMail(t *testing.T) {
	org := orgs.Organisation{ID: "example", Name: "Example", Sector: orgs.SectorBanks,
		Endpoints:   []orgs.Endpoint{{Host: "www.example.test", Role: result.RoleWebsite}},
		MailDomains: []orgs.Domain{{Domain: "example.test"}}}
	records := []result.Record{
		{Host: "www.example.test", Role: result.RoleWebsite, OrgIDs: []string{org.ID},
			Certs: []result.CertInfo{{KeyAlgorithm: "ECDSA", Curve: "P-256"}},
			Probes: []result.Probe{
				{Name: result.ProbeBaseline, Outcome: result.OutcomeAccepted, Version: "TLS 1.3"},
				{Name: result.ProbePQOnly, Outcome: result.OutcomeAccepted},
				{Name: result.ProbeTLS10, Outcome: result.OutcomeRejected, Alert: "protocol_version"},
				{Name: result.ProbeTLS11, Outcome: result.OutcomeRejected, Alert: "protocol_version"},
			}},
		{Host: "mx.example.test", Role: result.RoleMail, MailFor: "example.test", OrgIDs: []string{org.ID},
			Certs: []result.CertInfo{{KeyAlgorithm: "RSA", KeyBits: 2048}},
			Probes: []result.Probe{
				{Name: result.ProbeBaseline, Outcome: result.OutcomeAccepted, Version: "TLS 1.2"},
				{Name: result.ProbeTLS13Classic, Outcome: result.OutcomeRejected},
				{Name: result.ProbePQOnly, Outcome: result.OutcomeRejected},
				{Name: result.ProbePQP256, Outcome: result.OutcomeRejected},
				{Name: result.ProbePQP384, Outcome: result.OutcomeRejected},
			}},
	}
	run := assess.Summarise([]orgs.Organisation{org}, result.Run{RunID: "2026-12-11T030000Z"}, records)
	dir := t.TempDir()
	if err := Build(dir, []assess.RunSummary{run}, Options{}); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := strings.Join(strings.Fields(string(page)), " ")
	for _, want := range []string{
		`<th>TLS 1.3 on all web addresses</th>`,
		`<th>Retired TLS accepted on any web address</th>`,
		`<th><a href="quantum.html">Web certificate keys</a></th>`,
		`<td class="t-yes">Yes</td> <td class="t-no">No</td> <td>ECDSA-P-256</td>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("comparison table missing %q", want)
		}
	}
	_, afterHost, found := strings.Cut(html, "<td>mx.example.test")
	mailRow, _, _ := strings.Cut(afterHost, "</tr>")
	if !found || !strings.Contains(mailRow, `<td>mail</td> <td class="t-no">No</td> <td class="t-no">No</td>`) ||
		!strings.Contains(mailRow, "RSA-2048") {
		t.Errorf("missing mail results for mx.example.test: %s", mailRow)
	}
}

func TestOrganisationDisclosures(t *testing.T) {
	two, zero := 2, 0
	run := assess.RunSummary{RunID: "2026-12-06T133651Z"}
	cases := []struct {
		id, name string
		level    *int
		atLeast  bool
		want     string
	}{
		{"allica", "Allica Bank Limited", &two, false, "level 2"},
		{"atom", "Atom Bank PLC", &two, false, "level 2"},
		{"minimum", "Minimum", &two, true, "at least level 2"},
		{"zero", "Zero", &zero, false, "level 0"},
		{"unknown", "Unknown", nil, false, "no level"},
	}
	for _, tc := range cases {
		run.Orgs = append(run.Orgs, assess.Org{ID: tc.id, Name: tc.name, Level: tc.level, AtLeast: tc.atLeast})
	}
	dir := t.TempDir()
	if err := Build(dir, []assess.RunSummary{run}, Options{}); err != nil {
		t.Fatal(err)
	}
	index, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(index)
	for _, tc := range cases {
		for _, want := range []string{
			`<th scope="row"><strong><a href="org/` + tc.id + `.html">` + tc.name + `</a>`,
			`<details><summary>Why ` + tc.name + ` has ` + tc.want + `, and each address checked</summary>`,
			`<table aria-label="Addresses checked for ` + tc.name + ` in run ` + run.RunID + `">`,
		} {
			if !strings.Contains(html, want) {
				t.Errorf("index missing %q", want)
			}
		}
	}
}

func TestHistoryPagesAndCSV(t *testing.T) {
	o := assess.Org{ID: "example", Name: `  <script>bad</script>, "Trust"`, Sector: "nhs-trusts", Reasons: []string{"Reason <one>"}, Endpoints: []assess.Endpoint{{Host: "host.example", Role: result.RoleWebsite, Legacy: tri.Yes, NoFS: tri.No}, {Host: "mail.example", Role: result.RoleMail, Encrypted: tri.No}}}
	a := assess.RunSummary{RunID: "2026-01-01T000000Z", Date: "2026-01-01", Orgs: []assess.Org{o}, Counts: map[string][6]int{"all": {0, 0, 0, 0, 0, 1}}}
	b := a
	b.RunID = "2026-01-02T000000Z"
	b.Date = "2026-01-02"
	dir := t.TempDir()
	if err := Build(dir, []assess.RunSummary{a, b}, Options{}); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(dir, "org", "example.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"&lt;script&gt;bad&lt;/script&gt;", "2026-01-01T000000Z", "2026-01-02T000000Z", "Reason &lt;one&gt;", "host.example", "Legacy TLS: Yes", "Accepts no forward secrecy: No", "Mail encrypted: No"} {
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
	for _, want := range []string{"org/example.html", "data/latest.csv", "2026-01-01T000000Z", "2026-01-02T000000Z", "No level", "width: 100%"} {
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
	if len(rows) != 2 || rows[1][0] != "2026-01-02T000000Z" || rows[1][3] != o.Name {
		t.Fatalf("unexpected CSV: %#v", rows)
	}
	if len(rows[0]) != len(rows[1]) || !strings.Contains(strings.Join(rows[0], ","), "mail_encrypted") {
		t.Fatalf("coverage missing: %#v", rows)
	}
}

func TestOrganisationLinkShowsLatestAssessmentFirst(t *testing.T) {
	run := func(id, date, reason string, level *int) assess.RunSummary {
		return assess.RunSummary{RunID: id, Date: date, Orgs: []assess.Org{{
			ID: "example", Name: "Example Trust", Level: level, Reasons: []string{reason},
		}}}
	}
	runs := []assess.RunSummary{
		run("2026-12-04T090000Z", "2026-12-04", "No measurements available.", nil),
		run("2026-12-06T090000Z", "2026-12-06", "The connection timed out.", nil),
		run("2026-12-06T133651Z", "2026-12-06", "The website accepted a post-quantum connection.", new(2)),
	}
	for name, history := range map[string][]assess.RunSummary{"multiple": runs, "single": runs[2:]} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := Build(dir, history, Options{}); err != nil {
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
			index := read("index.html")
			latest := history[len(history)-1]
			for _, want := range []string{"Latest raw run</dt><dd>" + latest.RunID, ">2</span>", "<li>" + latest.Orgs[0].Reasons[0] + "</li>"} {
				if !strings.Contains(index, want) {
					t.Errorf("dashboard missing %q", want)
				}
			}
			link := regexp.MustCompile(`<a href="([^"]+)">Example Trust</a>`).FindStringSubmatch(index)
			if link == nil {
				t.Fatal("dashboard missing organisation link")
			}
			summaries := regexp.MustCompile(`(?s)<header class="scan-summary">.*?</header>`).FindAllString(read(link[1]), -1)
			if len(summaries) != len(history) {
				t.Fatalf("found %d scan summaries, want %d", len(summaries), len(history))
			}
			for i, summary := range summaries {
				want := history[len(history)-1-i]
				level := "No level"
				if want.Orgs[0].Level != nil {
					level = "2"
				}
				for _, field := range []string{"<h2>Scan on " + want.Date + "</h2>", want.RunID, ">" + level + ":", "<li>" + want.Orgs[0].Reasons[0] + "</li>"} {
					if !strings.Contains(summary, field) {
						t.Errorf("scan summary %d missing %q", i+1, field)
					}
				}
			}
		})
	}
}

func TestReadinessCountsDistinguishLowerBounds(t *testing.T) {
	list := []orgs.Organisation{
		{ID: "exact", Name: "Exact", Sector: orgs.SectorBanks,
			Endpoints: []orgs.Endpoint{{Host: "exact.example", Role: result.RoleWebsite}}},
		{ID: "minimum", Name: "Minimum", Sector: orgs.SectorBanks,
			Endpoints: []orgs.Endpoint{{Host: "minimum.example", Role: result.RoleWebsite}}},
		{ID: "unknown", Name: "Unknown", Sector: orgs.SectorBanks,
			Endpoints: []orgs.Endpoint{{Host: "unknown.example", Role: result.RoleWebsite}}},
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
	earlier := assess.Summarise(list, result.Run{RunID: "2026-01-01T030000Z"}, records[1:])
	latest := assess.Summarise(list, result.Run{RunID: "2026-01-02T030000Z"}, records)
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

	for _, path := range []string{"data/latest.json", "data/runs/2026-01-02T030000Z.json"} {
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
	bankCells := []string{"0 (0%)", "1 (33.33%)", "1 (33.33%)", "0 (0%)", "0 (0%)", "0 (0%)", "0 (0%)", "0 (0%)", "1 (33.33%)", "3"}
	bankRow := `<th scope="row">Banks and building societies</th><td class="num">` + strings.Join(bankCells, `</td><td class="num">`) + `</td></tr>`
	for _, want := range []string{
		bankRow,
		`aria-label="Banks and building societies, 3 organisations. Exact level 1: 1. At least level 1: 1. No level: 1."`,
		`aria-label="All organisations, 3 organisations. Exact level 1: 1. At least level 1: 1. No level: 1."`,
		`class="seg l1 minimum" style="--c: var(--l1); flex: 1 1 0" data-tip="At least level 1: 1 (33.33%)"`,
		`<div class="name">Exact level 1: Modern, not quantum-safe</div>`,
		`<div class="name">At least level 1</div>`,
		`<th scope="col">Exact level 1</th><th scope="col">At least level 1</th>`,
		`<a class="small" href="data/runs/2026-01-01T030000Z.json">2026-01-01T030000Z</a></th><td class="num">0</td><td class="num">0</td><td class="num">1</td>`,
		`<a class="small" href="data/runs/2026-01-02T030000Z.json">2026-01-02T030000Z</a></th><td class="num">0</td><td class="num">1</td><td class="num">1</td>`,
	} {
		if !strings.Contains(index, want) {
			t.Errorf("index missing %q", want)
		}
	}
}

func TestRejectUnsafeOrgID(t *testing.T) {
	err := Build(t.TempDir(), []assess.RunSummary{{RunID: "2026-01-01T030000Z", Orgs: []assess.Org{{ID: "../escape"}}}}, Options{})
	if err == nil {
		t.Fatal("unsafe ID accepted")
	}
}

func TestRejectRunIDsBeforeChangingExports(t *testing.T) {
	const id = "2026-12-01T030000Z"
	for _, bad := range []string{"", id, "2026-02-30T030000Z", "../../../outside", `..\..\..\outside`} {
		t.Run(bad, func(t *testing.T) {
			root := t.TempDir()
			out := filepath.Join(root, "site")
			if err := os.MkdirAll(filepath.Join(out, "data"), 0750); err != nil {
				t.Fatal(err)
			}
			sentinel := filepath.Join(out, "data", "build.json")
			if err := os.WriteFile(sentinel, []byte("existing"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := Build(out, []assess.RunSummary{{RunID: id}, {RunID: bad}}, Options{}); err == nil {
				t.Fatal("accepted invalid or duplicate ID")
			}
			if b, err := os.ReadFile(sentinel); err != nil || string(b) != "existing" {
				t.Fatalf("existing export changed: %q, %v", b, err)
			}
			if _, err := os.Stat(filepath.Join(out, "data", "runs")); !os.IsNotExist(err) {
				t.Fatalf("unexpected runs directory: %v", err)
			}
			if _, err := os.Stat(filepath.Join(root, "outside.json")); !os.IsNotExist(err) {
				t.Fatalf("unexpected outside file: %v", err)
			}
		})
	}
}

func TestRejectUnsafeRunID(t *testing.T) {
	site := t.TempDir()
	err := Build(site, []assess.RunSummary{{RunID: "../../../../escape"}}, Options{})
	if err == nil {
		t.Fatal("unsafe run ID accepted")
	}
	if files, err := os.ReadDir(site); err != nil || len(files) != 0 {
		t.Fatalf("failed render left outputs: %v, %v", files, err)
	}
}

func TestCSVLiteralText(t *testing.T) {
	level := 2
	org := assess.Org{ID: "example", Name: " \t=1+1, \"example\"", Sector: "@sector", Level: &level, AtLeast: true}
	org.Coverage.CertKeys = []string{"+key", "other"}
	run := assess.RunSummary{
		RunID: "2026-12-01T030000Z", Date: "-date", Orgs: []assess.Org{org},
		ScanSource:  assess.ScanSource{ScannerVersion: "\u00a0@scanner", ScanOrgListCommit: "=revision"},
		BuildSource: assess.BuildSource{Release: "+release", BuildCommit: "-build", OrgListCommit: "@list", RawCommit: "\n=raw"},
	}
	dir := t.TempDir()
	if err := Build(dir, []assess.RunSummary{run}, Options{Build: run.BuildSource}); err != nil {
		t.Fatal(err)
	}
	read := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, "data", path))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	rows, err := csv.NewReader(strings.NewReader(string(read("latest.csv")))).ReadAll()
	if err != nil || len(rows) != 2 {
		t.Fatalf("CSV rows = %v, error = %v", rows, err)
	}
	cells := map[string]string{}
	for i, header := range rows[0] {
		cells[header] = rows[1][i]
	}
	for field, want := range map[string]string{
		"run_id": run.RunID, "date": "'-date", "id": "example", "name": "'" + org.Name,
		"sector": "'@sector", "cert_keys": "'+key; other", "scanner_version": "'\u00a0@scanner",
		"scan_org_list_commit": "'=revision", "release": "'+release", "build_commit": "'-build",
		"org_list_commit": "'@list", "raw_commit": "'\n=raw", "level": "2", "at_least": "true",
		"has_api_listed": "false",
	} {
		if cells[field] != want {
			t.Errorf("%s = %q, want %q", field, cells[field], want)
		}
	}
	for _, path := range []string{"latest.json", "runs/" + run.RunID + ".json"} {
		var got assess.RunSummary
		if err := json.Unmarshal(read(path), &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, run) {
			t.Errorf("%s did not preserve the run: %+v", path, got)
		}
	}
}

func TestCertificateValidation(t *testing.T) {
	const diagnostic = "x509: certificate signed by unknown authority"
	for _, tc := range []struct {
		name   string
		verify *result.CertVerify
		want   string
	}{
		{"valid", &result.CertVerify{Valid: true}, "Yes"},
		{"untrusted chain", &result.CertVerify{Valid: false, Error: diagnostic}, "No"},
		{"unknown", nil, "Unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			endpoint := assess.ForEndpoint(result.Record{Host: "example.test", Role: result.RoleWebsite, Verify: tc.verify})
			org := assess.Org{ID: "example", Name: "Example", Endpoints: []assess.Endpoint{endpoint}}
			run := assess.RunSummary{RunID: "2026-12-11T205902Z", Orgs: []assess.Org{org}}
			dir := t.TempDir()
			if err := Build(dir, []assess.RunSummary{run}, Options{}); err != nil {
				t.Fatal(err)
			}
			for _, page := range []string{"index.html", "org/example.html"} {
				b, err := os.ReadFile(filepath.Join(dir, page))
				if err != nil {
					t.Fatal(err)
				}
				html := string(b)
				if want := "Passed certificate validation: " + tc.want; !strings.Contains(html, want) {
					t.Errorf("%s missing %q", page, want)
				}
				for _, unwanted := range []string{"not valid for this name", "Valid for name", diagnostic} {
					if strings.Contains(html, unwanted) {
						t.Errorf("%s contains %q", page, unwanted)
					}
				}
			}
		})
	}
}
