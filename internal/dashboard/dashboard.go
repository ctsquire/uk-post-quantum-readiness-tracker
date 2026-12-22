// Package dashboard builds the static website from assessed runs. The page
// is plain HTML and CSS with a few lines of script for tooltips; it loads
// nothing from other sites.
package dashboard

import (
	"bytes"
	_ "embed"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html/template"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/research"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/registers"
)

//go:embed brief.html
var briefPage []byte

const briefPath = "web-email-2026-12-19.html"
const briefRun = "2026-12-19T100646Z"

//go:embed index.html.tmpl
var indexTmpl string

// Remove source indentation before template expansion. The directory alone
// repeats these lines thousands of times. Keep line breaks in embedded scripts.
var compactIndex = regexp.MustCompile(`(?m)^[ \t]+`).ReplaceAllString(indexTmpl, "")

//go:embed attribution.html.tmpl
var attributionTmpl string

//go:embed org.html.tmpl
var orgTmpl string

//go:embed quantum.html
var quantumPage []byte

//go:embed freshness.js
var freshnessScript []byte

const siteURL = "https://ctsquire.github.io/uk-post-quantum-readiness-tracker/"

// SectorNames includes the directory labels. Only measured sectors have charts.
var SectorNames, sectorOrder = sectorLabels()

func sectorLabels() (map[string]string, []string) {
	names := map[string]string{"all": "All organisations"}
	var order []string
	for _, s := range orgs.Sectors() {
		names[s.ID] = s.Name
		if s.Assessed {
			order = append(order, s.ID)
		}
	}
	return names, append(order, "all")
}

// Options configure the published source information and links.
type Options struct {
	RepoURL string
	Build   assess.BuildSource
	// Records supplies per-run probe evidence for the algorithm breakdown.
	// Builds from summaries alone report these observations as unknown.
	Records map[string][]result.Record
	// Register and MailEvidence describe the current review even without a scan.
	Register           []orgs.Organisation
	MailEvidence       []orgs.MailEvidence
	MailAuthorisations []orgs.MailAuthorisation
}

type segment struct {
	Level   int
	AtLeast bool
	Heading string
	Label   string
	Count   int
	Percent float64
}

type sectorBar struct {
	Name     string
	Total    int
	Segments []segment
}

type roleCoverage struct {
	Listed, Conclusive int
}

type coverageRow struct {
	Name  string
	Total int
	Roles [4]roleCoverage // website, login, API, email
}

type page struct {
	Index        publicIndex
	Directory    []directoryRecord
	Groups       []groupEvidence
	GroupIDs     []string
	Filings      []filingMatch
	Sectors      []sectorOption
	Opt          Options
	CanonicalURL string
	Latest       *assess.RunSummary
	Bars         []sectorBar
	Coverage     []coverageRow
	Levels       []string
	OrgCount     int
	HistoryBars  []historyBar
	HasBrief     bool
	Growth       *growth
}

type historyBar struct {
	Date, RunID string
	Bar         sectorBar
}
type orgScan struct {
	Date, RunID, Vantage string
	Org                  assess.Org
}
type orgPage struct {
	Name         string
	CanonicalURL string
	Scans        []orgScan
}

func render(outDir string, runs []assess.RunSummary, opt Options) error {
	if err := os.MkdirAll(filepath.Join(outDir, "data", "runs"), 0o750); err != nil {
		return err
	}
	if err := writeUI(outDir); err != nil {
		return err
	}
	study := research.Build(runs, opt.Build, opt.Records)
	coverage := research.BuildCoverage(runs, opt.Build, opt.Register, opt.MailEvidence, opt.MailAuthorisations, opt.Records)
	// Keep raw observations and source inventories out of page templates.
	opt.Records, opt.MailEvidence, opt.MailAuthorisations = nil, nil, nil
	if err := writePairedCoverage(outDir, coverage, opt); err != nil {
		return err
	}
	opt.Register = nil
	if err := writeJSON(filepath.Join(outDir, "data", "paired-coverage.json"), coverage); err != nil {
		return err
	}
	var pairedCSV bytes.Buffer
	if err := writePairedCSV(&pairedCSV, coverage); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outDir, "data", "paired-coverage.csv"), pairedCSV.Bytes(), 0o644); err != nil { //nolint:gosec // public aggregate data
		return err
	}
	if err := writeResearch(outDir, study, opt); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(outDir, "data", "research.json"), study); err != nil {
		return err
	}
	var csvData bytes.Buffer
	if err := writeResearchCSV(&csvData, study); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outDir, "data", "research.csv"), csvData.Bytes(), 0o644); err != nil { //nolint:gosec // public aggregate data
		return err
	}
	entries, sectors, err := allEntries()
	if err != nil {
		return err
	}
	report, err := loadRegisters(registers.Snapshots, opt.Build)
	if err != nil {
		return err
	}
	report.labelTradingPilot(entries)
	p := page{Sectors: sectors, Opt: opt, CanonicalURL: siteURL, Levels: assess.LevelNames}
	if err := writeDirectoryPages(outDir, runs, entries, groupsJSON, &p); err != nil {
		return err
	}
	p.Index = nationalIndex(runs, p)
	p.Growth = scanGrowth(runs, "")
	if err := writeJSON(filepath.Join(outDir, "data", "index.json"), p.Index); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(outDir, "data", "build.json"), opt.Build); err != nil {
		return err
	}
	if len(runs) > 0 {
		latest := runs[len(runs)-1]
		latest.BuildSource = opt.Build
		p.Latest = &latest
		p.OrgCount = len(latest.Orgs)
		p.Bars = bars(latest)
		p.Coverage = endpointCoverage(latest.Orgs)
		if err := writeCSV(filepath.Join(outDir, "data", "latest.csv"), latest); err != nil {
			return err
		}
		if err := writeJSON(filepath.Join(outDir, "data", "latest.json"), latest); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(outDir, "freshness.js"), freshnessScript, 0o644); err != nil { //nolint:gosec // public site
			return err
		}
	}
	for _, r := range runs {
		if r.RunID == briefRun {
			p.HasBrief = true
			if err := writeDashboardPage(filepath.Join(outDir, briefPath), briefPage, "brief", nil); err != nil {
				return err
			}
		}
		r.BuildSource = opt.Build
		for _, b := range bars(r) {
			if b.Name == SectorNames["all"] {
				p.HistoryBars = append(p.HistoryBars, historyBar{r.Date, r.RunID, b})
			}
		}
		if err := writeJSON(filepath.Join(outDir, "data", "runs", r.RunID+".json"), r); err != nil {
			return err
		}
	}
	type histRow struct {
		assess.ScanSource
		assess.BuildSource
		RunID         string `json:"run_id"`
		Date          string `json:"date"`
		Counts        [6]int `json:"level_counts_all"`
		AtLeastCounts [5]int `json:"level_at_least_counts_all"`
	}
	hist := make([]histRow, 0, len(runs))
	for _, r := range runs {
		hist = append(hist, histRow{
			RunID: r.RunID, Date: r.Date, Counts: r.Counts["all"], AtLeastCounts: r.AtLeastCounts["all"],
			ScanSource: r.ScanSource, BuildSource: opt.Build,
		})
	}
	if err := writeJSON(filepath.Join(outDir, "data", "history.json"), hist); err != nil {
		return err
	}

	orgURLs, err := writeOrgPages(outDir, runs)
	if err != nil {
		return err
	}
	if err := writeRegisters(outDir, report); err != nil {
		return err
	}
	p.Filings = report.filingMatches(entries)
	c := comparisonData(entries, runs)
	c.Filings, c.Sectors = p.Filings, sectors
	if err := writeComparison(outDir, c); err != nil {
		return err
	}
	if err := writeCoverage(outDir, p); err != nil {
		return err
	}
	const quantumPath = "quantum.html"
	quantumURL := siteURL + quantumPath
	if err := writeDashboardPage(filepath.Join(outDir, quantumPath), quantumPage, "quantum", nil); err != nil {
		return err
	}
	if p.Latest != nil {
		p.Latest.Orgs = slices.Clone(p.Latest.Orgs)
		sortByName(p.Latest.Orgs, func(o assess.Org) string { return o.Name })
	}
	t, err := template.New("index").Funcs(funcs).Parse(compactIndex + attributionTmpl + filingsTemplate)
	if err != nil {
		return err
	}
	if err := writeHTML(filepath.Join(outDir, "index.html"), t, p); err != nil {
		return err
	}
	urls := append([]sitemapURL{{siteURL}, {quantumURL}}, orgURLs...)
	urls = append(urls, sitemapURL{siteURL + "compare.html"}, sitemapURL{siteURL + "coverage.html"}, sitemapURL{siteURL + "registers.html"}, sitemapURL{siteURL + "research.html"}, sitemapURL{siteURL + "paired-coverage.html"})
	for _, sector := range p.Sectors {
		urls = append(urls, sitemapURL{siteURL + "sector/" + sector.ID + ".html"})
	}
	for _, id := range p.GroupIDs {
		urls = append(urls, sitemapURL{siteURL + "group/" + id + ".html"})
	}
	if p.HasBrief {
		urls = append(urls, sitemapURL{siteURL + briefPath})
	}
	return writeSitemap(filepath.Join(outDir, "sitemap.xml"), urls)
}

func writeHTML(path string, t *template.Template, data any) error {
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return err
	}
	return writeDashboardPage(path, buf.Bytes(), t.Name(), data)
}

func (b *sectorBar) addSegment(level int, atLeast bool, heading, label string, count int) {
	s := segment{Level: level, AtLeast: atLeast, Heading: heading, Label: label, Count: count}
	if b.Total > 0 {
		s.Percent = 100 * float64(count) / float64(b.Total)
	}
	b.Segments = append(b.Segments, s)
}

func bars(s assess.RunSummary) []sectorBar {
	var out []sectorBar
	for _, sec := range sectorOrder {
		c, ok := s.Counts[sec]
		if !ok && sec != "all" {
			continue
		}
		out = append(out, readinessBar(sec, c, s.AtLeastCounts[sec]))
	}
	return out
}

func readinessBar(sec string, c [6]int, minimums [5]int) sectorBar {
	total := 0
	for _, n := range c {
		total += n
	}
	b := sectorBar{Name: SectorNames[sec], Total: total}

	for lvl, name := range assess.LevelNames {
		heading := fmt.Sprintf("Exact level %d", lvl)
		b.addSegment(lvl, false, heading, heading+": "+name, c[lvl]-minimums[lvl])
		// The ladder can report a lower bound at levels 1–3.
		if lvl > 0 && lvl < len(assess.LevelNames)-1 {
			label := fmt.Sprintf("At least level %d", lvl)
			b.addSegment(lvl, true, label, label, minimums[lvl])
		}
	}
	b.addSegment(assess.LevelUnknown, false, "No level", "No level (couldn't measure)", c[assess.LevelUnknown])
	return b
}

func endpointCoverage(organisations []assess.Org) []coverageRow {
	rows := make([]coverageRow, 0, len(sectorOrder))
	for _, sector := range sectorOrder {
		row := coverageRow{Name: SectorNames[sector]}
		for _, o := range organisations {
			if sector != "all" && o.Sector != sector {
				continue
			}
			row.Total++
			c := o.Coverage
			listed := [...]bool{c.HasWebsite, c.HasLogin, c.HasAPI, c.HasMail}
			conclusive := [...]bool{c.WebsiteConclusive, c.LoginConclusive, c.APIConclusive, c.MailConclusive}
			for i, hasRole := range listed {
				if hasRole {
					row.Roles[i].Listed++
				}
				if conclusive[i] {
					row.Roles[i].Conclusive++
				}
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644) //nolint:gosec // public data
}

var funcs = template.FuncMap{
	"lower":       strings.ToLower,
	"formatCount": formatCount,
	"percentage":  percentage,
	"filingID":    filingID,
	"sector": func(id string) string {
		if n, ok := SectorNames[id]; ok {
			return n
		}
		return id
	},
	"tri": func(s tri.State) string {
		switch s {
		case tri.Yes:
			return "Yes"
		case tri.No:
			return "No"
		case tri.Unknown:
			return "Unknown"
		default:
			return "Unknown"
		}
	},
	"triClass": func(s tri.State) string { return "t-" + s.String() },
	"level": func(o assess.Org) string {
		if o.Level == nil {
			return "No level"
		}
		s := fmt.Sprintf("%d", *o.Level)
		if o.AtLeast {
			s = "≥ " + s
		}
		return s
	},
	"levelNum": func(o assess.Org) int {
		if o.Level == nil {
			return assess.LevelUnknown
		}
		return *o.Level
	},
	"levelName": func(o assess.Org) string {
		if o.Level == nil {
			return "Couldn't measure"
		}
		if o.AtLeast {
			return "Higher readiness is unknown"
		}
		return assess.LevelNames[*o.Level]
	},
	"pct":  func(f float64) string { return fmt.Sprintf("%.4g", f) },
	"join": strings.Join,
	"pctOf": func(n, total int) string {
		if total == 0 {
			return "0"
		}
		return fmt.Sprintf("%.0f", 100*float64(n)/float64(total))
	},
	"webPQ": func(e assess.EdgeStats) int { return e.PQViaCDN + e.PQPlatform + e.PQOwn + e.PQUnknownWho },
}

// IDs come from the validated organisation list; reject unsafe paths even when
// Build is called directly with other input.
var safeID = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

func writeOrgPages(outDir string, runs []assess.RunSummary) ([]sitemapURL, error) {
	pages := map[string]*orgPage{}
	for _, r := range runs {
		for _, o := range r.Orgs {
			if !safeID.MatchString(o.ID) {
				return nil, fmt.Errorf("invalid organisation id %q", o.ID)
			}
			if pages[o.ID] == nil {
				pages[o.ID] = &orgPage{CanonicalURL: siteURL + "org/" + o.ID + ".html"}
			}
			pages[o.ID].Name = o.Name
			pages[o.ID].Scans = append(pages[o.ID].Scans, orgScan{r.Date, r.RunID, r.Vantage, o})
		}
	}
	if err := os.MkdirAll(filepath.Join(outDir, "org"), 0o750); err != nil {
		return nil, err
	}
	// Reuse the dashboard's validated palette and styles.
	t, err := template.New("org").Funcs(funcs).Parse(withDashboardStyles(orgTmpl) + attributionTmpl)
	if err != nil {
		return nil, err
	}
	urls := make([]sitemapURL, 0, len(pages))
	for _, id := range slices.Sorted(maps.Keys(pages)) {
		p := pages[id]
		slices.Reverse(p.Scans)
		if err := writeHTML(filepath.Join(outDir, "org", id+".html"), t, p); err != nil {
			return nil, err
		}
		urls = append(urls, sitemapURL{p.CanonicalURL})
	}
	return urls, nil
}

type sitemapURL struct {
	Location string `xml:"loc"`
}

func writeSitemap(path string, urls []sitemapURL) error {
	sitemap := struct {
		XMLName xml.Name     `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
		URLs    []sitemapURL `xml:"url"`
	}{URLs: urls}
	data, err := xml.MarshalIndent(sitemap, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(xml.Header+string(data)+"\n"), 0o644) //nolint:gosec // public sitemap
}

// csvText keeps a spreadsheet from treating a formula-like prefix as an
// instruction. Inspect past leading whitespace, but keep it in the value.
func csvText(value string) string {
	start := strings.TrimLeftFunc(value, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\uFEFF'
	})
	if start != "" && strings.IndexByte("=+-@", start[0]) >= 0 {
		return "'" + value
	}
	return value
}

func writeCSV(path string, s assess.RunSummary) error {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	rows := [][]string{{"run_id", "date", "id", "name", "sector", "level", "at_least", "website_pq", "website_via_cdn", "login_pq", "api_pq", "mail_pq", "mail_encrypted", "own_server_pq", "all_web_tls13", "any_legacy_tls", "any_accepts_no_forward_secrecy", "any_pq_certificate", "cert_keys", "has_login_listed", "has_api_listed", "has_mail_listed", "website_run_by_others", "has_own_web_listed",
		"has_website_listed", "website_conclusive", "login_conclusive", "api_conclusive", "mail_conclusive"}}
	rows[0] = append(rows[0], "scanner_version", "scan_org_list_commit", "release", "build_commit", "org_list_commit", "raw_commit")
	for _, o := range s.Orgs {
		c := o.Coverage
		level := ""
		if o.Level != nil {
			level = strconv.Itoa(*o.Level)
		}
		rows = append(rows, []string{csvText(s.RunID), csvText(s.Date), csvText(o.ID), csvText(o.Name), csvText(o.Sector), level, strconv.FormatBool(o.AtLeast), c.WebsitePQ.String(), c.WebsiteViaCDN.String(), c.LoginPQ.String(), c.APIPQ.String(), c.MailPQ.String(), c.MailEncrypted.String(), c.OwnServerPQ.String(), c.AllWebTLS13.String(), c.AnyLegacyTLS.String(), c.AnyNoFS.String(), c.AnyPQCert.String(), csvText(strings.Join(c.CertKeys, "; ")), strconv.FormatBool(c.HasLogin), strconv.FormatBool(c.HasAPI), strconv.FormatBool(c.HasMail), strconv.FormatBool(c.WebsiteRunByOthers), strconv.FormatBool(c.HasOwnWeb),
			strconv.FormatBool(c.HasWebsite), strconv.FormatBool(c.WebsiteConclusive), strconv.FormatBool(c.LoginConclusive), strconv.FormatBool(c.APIConclusive), strconv.FormatBool(c.MailConclusive)})
		rows[len(rows)-1] = append(rows[len(rows)-1],
			csvText(s.ScannerVersion), csvText(s.ScanOrgListCommit), csvText(s.Release), csvText(s.BuildCommit), csvText(s.OrgListCommit), csvText(s.RawCommit))
	}
	if err := w.WriteAll(rows); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o644) //nolint:gosec // public data
}
