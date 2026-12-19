package dashboard

import (
	"bytes"
	"fmt"
	"html"
	"html/template"
	"strings"
)

const trackerName = "UK Post-Quantum Readiness Tracker"

var socialHead = template.Must(template.New("social").Parse(`
<meta property="og:type" content="{{.Type}}">
<meta property="og:site_name" content="{{.Site}}">
<meta property="og:locale" content="en_GB">
<meta property="og:title" content="{{.Title}}">
<meta property="og:description" content="{{.Description}}">
<meta property="og:url" content="{{.URL}}">
<meta property="og:image" content="{{.Image}}">
<meta property="og:image:type" content="image/png">
<meta property="og:image:width" content="1200">
<meta property="og:image:height" content="630">
<meta property="og:image:alt" content="{{.Alt}}">
<meta name="twitter:card" content="summary_large_image">
<meta name="twitter:title" content="{{.Title}}">
<meta name="twitter:description" content="{{.Description}}">
<meta name="twitter:image" content="{{.Image}}">
<meta name="twitter:image:alt" content="{{.Alt}}">
<script type="application/ld+json">{{.Schema}}</script>
`))

// The local page templates already render a single title, description and
// canonical. Reuse those exact values for previews, including the static page.
// Decode HTML once and let html/template escape each new output context.
func writeDiscovery(out *bytes.Buffer, head []byte, name string, data any) error {
	field := func(start, end string) string {
		_, tail, ok := bytes.Cut(head, []byte(start))
		value, _, closed := bytes.Cut(tail, []byte(end))
		if !ok || !closed {
			return ""
		}
		return html.UnescapeString(string(value))
	}
	title := field("<title>", "</title>")
	description := field(`<meta name="description" content="`, `">`)
	url := field(`<link rel="canonical" href="`, `">`)
	if title == "" || description == "" || !strings.HasPrefix(url, siteURL) {
		return fmt.Errorf("incomplete page metadata for %s", name)
	}
	image := siteURL + "preview.png"
	site := map[string]any{"@type": "WebSite", "@id": siteURL + "#website", "name": trackerName, "url": siteURL}
	pageInfo := map[string]any{"@context": "https://schema.org", "@type": "WebPage", "url": url, "name": title, "description": description, "inLanguage": "en-GB", "image": image, "isPartOf": site}
	kind := "website"
	if name == "brief" {
		kind = "article"
		pageInfo["@type"] = "Article"
		pageInfo["headline"] = "Post-quantum support was more common on websites than on incoming email"
		pageInfo["dateCreated"] = "2026-12-19"
		pageInfo["author"] = map[string]string{"@type": "Organization", "name": trackerName, "url": siteURL}
	}
	switch p := data.(type) {
	case page:
		if p.Latest != nil {
			pageInfo["mainEntity"] = dataset("UK post-quantum readiness assessments", description, url, "latest")
		}
	case researchPage:
		if p.Latest != nil {
			pageInfo["mainEntity"] = dataset("Post-quantum key exchange on UK websites and incoming email", description, url, "research")
		}
	case pairedPage:
		if p.Latest != nil {
			pageInfo["mainEntity"] = dataset("Coverage of paired website and email observations", description, url, "paired-coverage")
		}
	case directoryPage:
		pageInfo["@type"] = "CollectionPage"
	case *orgPage:
		pageInfo["about"] = map[string]string{"@type": "Organization", "name": p.Name}
	}
	return socialHead.Execute(out, struct {
		Type, Site, Title, Description, URL, Image, Alt string
		Schema                                          map[string]any
	}{kind, trackerName, title, description, url, image, "UK Post-Quantum Readiness Tracker · Daily measurements of public web and email connections", pageInfo})
}

func dataset(title, description, url, base string) map[string]any {
	download := func(ext, mime string) map[string]string {
		return map[string]string{"@type": "DataDownload", "encodingFormat": mime, "contentUrl": siteURL + "data/" + base + "." + ext}
	}
	return map[string]any{"@type": "Dataset", "name": title, "description": description, "url": url, "@id": url + "#dataset",
		"measurementTechnique": "Daily observations of public TLS connections",
		"distribution":         []map[string]string{download("csv", "text/csv"), download("json", "application/json")}}
}
