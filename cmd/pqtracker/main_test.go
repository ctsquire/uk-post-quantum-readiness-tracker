package main

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
)

func TestValidateAndBuildOnRepositoryData(t *testing.T) {
	var out, errOut bytes.Buffer
	orgsDir := filepath.Join("..", "..", "data", "organisations")
	if err := run(context.Background(), []string{"validate", "-orgs", orgsDir}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "ok:") {
		t.Fatalf("unexpected output %q", out.String())
	}
	site := t.TempDir()
	raw := t.TempDir()
	if err := run(context.Background(), []string{"build", "-orgs", orgsDir, "-raw", raw, "-out", site}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(site, "index.html")); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRun(t *testing.T) {
	meta := filepath.Join("testdata", "raw", "2026", "2026-12-01T030000Z.run.json")
	if err := run(t.Context(), []string{"validate-run", meta}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"validate-run"}, {"validate-run", meta, meta}, {"validate-run", "absent.run.json"}} {
		if err := run(t.Context(), args, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
}

func TestUnknownCommand(t *testing.T) {
	if err := run(context.Background(), []string{"nope"}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("want error")
	}
	if err := run(context.Background(), nil, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("want usage error")
	}
}

func TestBuildAddsSitemapToLegacyDashboard(t *testing.T) {
	orgsDir, raw, site := t.TempDir(), t.TempDir(), t.TempDir()
	write(t, filepath.Join(orgsDir, "central-government.json"), recomputeOrgs)
	if err := os.Mkdir(filepath.Join(site, "data"), 0o750); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(site, "data", "history.json"), "[]")
	write(t, filepath.Join(site, "index.html"), "<title>UK post-quantum readiness tracker</title>")
	sitemap := filepath.Join(site, "sitemap.xml")
	write(t, sitemap, "caller-owned")
	build := func() error {
		return run(t.Context(), []string{"build", "-orgs", orgsDir, "-raw", raw, "-out", site}, &bytes.Buffer{}, &bytes.Buffer{})
	}
	if err := build(); err == nil || !strings.Contains(err.Error(), "refusing to replace unrelated output sitemap.xml") {
		t.Fatalf("unexpected result for pre-existing sitemap: %v", err)
	}
	if data, err := os.ReadFile(sitemap); err != nil || string(data) != "caller-owned" {
		t.Fatalf("caller sitemap changed: %q, %v", data, err)
	}
	if err := os.Remove(sitemap); err != nil {
		t.Fatal(err)
	}
	if err := build(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sitemap); err != nil {
		t.Fatal(err)
	}
}

func TestBuildReplacesOnlyGeneratedOutputs(t *testing.T) {
	orgsDir, raw, site := t.TempDir(), t.TempDir(), t.TempDir()
	listPath := filepath.Join(orgsDir, "central-government.json")
	write(t, listPath, recomputeOrgs)
	year := filepath.Join(raw, "2026")
	if err := os.Mkdir(year, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, day := range []string{"2026-12-01", "2026-12-02"} {
		id := day + "T030000Z"
		meta, jsonl := rawRun(id, day, "accepted")
		write(t, filepath.Join(year, id+".run.json"), meta)
		write(t, filepath.Join(year, id+".jsonl"), jsonl)
	}
	build := func(out string) error {
		return run(t.Context(), []string{"build", "-orgs", orgsDir, "-raw", raw, "-out", out}, &bytes.Buffer{}, &bytes.Buffer{})
	}
	addCallerFiles := func(dir string) {
		t.Helper()
		for _, name := range []string{"CNAME", "org/notes.html", "data/notes.json", "data/runs/2025-01-01T030000Z.json"} {
			write(t, filepath.Join(dir, name), "caller-owned")
		}
	}
	// Each rebuilt page and export, and the set of files itself, must match
	// a clean build of exactly the same inputs.
	check := func() {
		t.Helper()
		clean := t.TempDir()
		for _, out := range []string{site, clean} {
			if err := build(out); err != nil {
				t.Fatal(err)
			}
		}
		addCallerFiles(clean)
		expected := hashTree(t, clean)
		got := hashTree(t, site)
		for path, hash := range expected {
			rel, err := filepath.Rel(clean, path)
			if err != nil {
				t.Fatal(err)
			}
			if got[filepath.Join(site, rel)] != hash {
				t.Errorf("rebuilt %s differs from a clean build or is missing", rel)
			}
			delete(got, filepath.Join(site, rel))
		}
		for path := range got {
			t.Errorf("unexpected leftover %s", path)
		}
	}
	if err := build(site); err != nil {
		t.Fatal(err)
	}
	addCallerFiles(site)
	var list orgs.File
	if err := json.Unmarshal([]byte(recomputeOrgs), &list); err != nil {
		t.Fatal(err)
	}
	list.Organisations = list.Organisations[:1]
	smaller, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	write(t, listPath, string(smaller))
	if err := os.Remove(filepath.Join(year, "2026-12-02T030000Z.run.json")); err != nil {
		t.Fatal(err)
	}
	check()

	// Reintroducing an organisation whose path the caller now uses must
	// leave the entire previous publication and the caller's file intact.
	write(t, listPath, recomputeOrgs)
	write(t, filepath.Join(site, "org", "hm-revenue-customs.html"), "caller-owned")
	before := hashTree(t, site)
	if err := build(site); err == nil {
		t.Fatal("build overwrote an unrelated file")
	}
	if !maps.Equal(before, hashTree(t, site)) {
		t.Fatal("failed build changed the published site")
	}
	if err := os.Remove(filepath.Join(site, "org", "hm-revenue-customs.html")); err != nil {
		t.Fatal(err)
	}
	raw = t.TempDir()
	check()
}

func TestBuildRejectsConflictingRunIDsWithoutChangingPublication(t *testing.T) {
	const id = "2026-12-01T030000Z"
	const other = "2026-12-02T030000Z"
	dir, raw, site := t.TempDir(), t.TempDir(), t.TempDir()
	write(t, filepath.Join(dir, "central-government.json"), recomputeOrgs)
	year := filepath.Join(raw, "2026")
	if err := os.Mkdir(year, 0750); err != nil {
		t.Fatal(err)
	}
	meta, lines := rawRun(id, "2026-12-01", "accepted")
	records := filepath.Join(year, id+".jsonl")
	write(t, filepath.Join(year, id+".run.json"), meta)
	write(t, records, lines)
	build := func() error {
		return run(t.Context(), []string{"build", "-orgs", dir, "-raw", raw, "-out", site}, &bytes.Buffer{}, &bytes.Buffer{})
	}
	if err := build(); err != nil {
		t.Fatal(err)
	}
	checkRejected := func() {
		t.Helper()
		before := hashTree(t, site)
		if err := build(); err == nil {
			t.Fatal("build accepted conflicting IDs")
		}
		if !maps.Equal(before, hashTree(t, site)) {
			t.Fatal("rejected build changed published files")
		}
	}
	write(t, records, strings.Replace(lines, id, other, 1))
	checkRejected()
	write(t, records, lines)
	write(t, filepath.Join(site, "data", "history.json"), `[{"run_id":"`+id+`"},{"run_id":"`+id+`"}]`)
	checkRejected()
}
