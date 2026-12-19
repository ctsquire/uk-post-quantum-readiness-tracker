package dashboard

import (
	"encoding/json"
	"encoding/xml"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
)

func TestDiscovery(t *testing.T) {
	dir := t.TempDir()
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	const orgName = `A & B "</script><script>example</script>`
	run := assess.RunSummary{RunID: briefRun, Date: "2026-12-19", Orgs: []assess.Org{{ID: "example", Name: orgName}}}
	if err := Build(dir, []assess.RunSummary{run}, Options{}); err != nil {
		t.Fatal(err)
	}
	img, err := png.DecodeConfig(strings.NewReader(read("preview.png")))
	if err != nil || img.Width != 1200 || img.Height != 630 {
		t.Fatalf("invalid social preview: %v %v", img, err)
	}
	var sitemap struct {
		URLs []string `xml:"url>loc"`
	}
	if err := xml.Unmarshal([]byte(read("sitemap.xml")), &sitemap); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, url := range sitemap.URLs {
		if seen[url] || !strings.HasPrefix(url, siteURL) {
			t.Fatalf("unexpected URL %q", url)
		}
		seen[url] = true
		file := strings.TrimPrefix(url, siteURL)
		if file == "" {
			file = "index.html"
		}
		head, _, _ := strings.Cut(read(file), "</head>")
		for _, tag := range []string{`<link rel="canonical" href="` + url + `">`, `<meta property="og:url" content="` + url + `">`, `<meta property="og:image" content="` + siteURL + `preview.png">`, `<meta name="twitter:card" content="summary_large_image">`, `<meta name="description"`, `<meta property="og:title"`, `<meta property="og:description"`, `<script type="application/ld+json">`} {
			if strings.Count(head, tag) != 1 {
				t.Errorf("%s: missing or duplicate %s", file, tag)
			}
		}
		_, tail, _ := strings.Cut(head, `<script type="application/ld+json">`)
		payload, _, _ := strings.Cut(tail, "</script>")
		var schema struct {
			URL, Name, Description string
			About                  struct{ Name string }
			Entity                 struct{ Distribution []struct{ ContentURL string } } `json:"mainEntity"`
		}
		if err := json.Unmarshal([]byte(payload), &schema); err != nil || schema.URL != url || schema.Name == "" || schema.Description == "" {
			t.Fatalf("%s: invalid JSON-LD: %v", file, err)
		}
		if file == "org/example.html" && (schema.About.Name != orgName || strings.Contains(head, "<script>example")) {
			t.Fatal("organisation name did not round trip safely")
		}
		if file == "index.html" || file == "research.html" || file == "paired-coverage.html" {
			if len(schema.Entity.Distribution) != 2 {
				t.Fatalf("missing dataset for %s", file)
			}
			for _, d := range schema.Entity.Distribution {
				read(strings.TrimPrefix(d.ContentURL, siteURL))
			}
		}
	}
	if !seen[siteURL+briefPath] || !strings.Contains(read("index.html"), briefPath) || !strings.Contains(read("research.html"), briefPath) {
		t.Fatal("research brief missing")
	}
	if !strings.Contains(read("compare.html"), "comparison-history.js?v=") || !strings.Contains(read("comparison-history.js"), `"example":`) {
		t.Fatal("comparison history missing")
	}
	if err := Build(dir, nil, Options{}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{briefPath, "comparison-history.js"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("stale %s", name)
		}
	}
	for _, file := range []string{"index.html", "research.html", "paired-coverage.html", "sitemap.xml", "compare.html"} {
		s := read(file)
		if strings.Contains(s, briefPath) || strings.Contains(s, "comparison-history.js") || strings.Contains(s, `"@type":"Dataset"`) {
			t.Errorf("stale metadata in %s", file)
		}
	}
}
