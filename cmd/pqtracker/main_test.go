package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
