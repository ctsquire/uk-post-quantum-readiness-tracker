package dashboard

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
)

//go:embed ui/*
var ui embed.FS

var navigation = template.Must(template.ParseFS(ui, "ui/navigation.html"))

func writeUI(out string) error {
	for _, name := range append([]string{"preview.png"}, uiAssetNames...) {
		data, err := ui.ReadFile("ui/" + name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, name), data, 0o644); err != nil { //nolint:gosec // public assets
			return err
		}
	}
	return nil
}

// Use relative links throughout so exported dashboards also work offline.
func writeDashboardPage(path string, content []byte, name string, data any) error {
	nav := struct{ Base, Page, Scan string }{Page: name}
	switch name {
	case "directory", "org":
		nav.Base = "../"
		if name == "directory" {
			nav.Page = "sector"
		}
	case "brief":
		nav.Page = "research"
	case "paired":
		nav.Page = "paired-coverage"
	case "index":
		if p, ok := data.(page); ok && p.Latest != nil && !p.Latest.FinishedAt.IsZero() {
			nav.Scan = p.Latest.FinishedAt.UTC().Format("2 Jan 2006, 15:04 UTC")
		}
	}
	var header, assets bytes.Buffer
	if err := navigation.Execute(&header, nav); err != nil {
		return err
	}
	styles := []string{"dashboard"}
	scripts := []string{"dashboard"}
	switch name {
	case "index":
		styles = append(styles, "overview", "search")
		scripts = append(scripts, "overview", "search")
	case "quantum":
		styles = append(styles, "quantum")
	}
	for _, style := range styles {
		fmt.Fprintf(&assets, `<link rel="stylesheet" href="%s%s.css">`+"\n", nav.Base, style)
	}
	for _, script := range scripts {
		fmt.Fprintf(&assets, `<script src="%s%s.js" defer></script>`+"\n", nav.Base, script)
	}
	before, after, ok := bytes.Cut(content, []byte("</head>"))
	head, body, hasBody := bytes.Cut(after, []byte("<body>"))
	if !ok || !hasBody {
		return fmt.Errorf("missing dashboard structure in %s", path)
	}
	var doc bytes.Buffer
	doc.Write(before)
	if err := writeDiscovery(&doc, before, name, data); err != nil {
		return err
	}
	doc.Write(assets.Bytes())
	doc.WriteString("</head>")
	doc.Write(head)
	doc.WriteString("<body>")
	doc.Write(header.Bytes())
	doc.Write(body)
	return os.WriteFile(path, doc.Bytes(), 0o644) //nolint:gosec // public site
}
