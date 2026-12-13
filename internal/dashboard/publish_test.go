package dashboard

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
)

func TestResearchPublication(t *testing.T) {
	dir := t.TempDir()
	paths := []string{"research.html", "data/research.json", "data/research.csv", "paired-coverage.html", "data/paired-coverage.json", "data/paired-coverage.csv"}
	// A dashboard built before Research may share its directory with the caller.
	if err := os.Mkdir(filepath.Join(dir, "data"), 0o750); err != nil {
		t.Fatal(err)
	}
	write := func(path, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, path), []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	const oldIndex = `<meta name="generator" content="pqtracker">`
	write("index.html", oldIndex)
	write("data/history.json", "[]")
	write("data/research-notes.csv", "keep")
	for _, path := range paths {
		write(path, "unrelated")
		if err := Build(dir, nil, Options{}); err == nil {
			t.Fatalf("claimed unrelated %s", path)
		}
		if string(read(path)) != "unrelated" || string(read("index.html")) != oldIndex {
			t.Fatalf("collision at %s changed the previous site", path)
		}
		if err := os.Remove(filepath.Join(dir, path)); err != nil {
			t.Fatal(err)
		}
	}

	// Upgrade in place, then clear history and check all outputs refresh.
	runs := []assess.RunSummary{{RunID: "2026-12-01T030000Z", Date: "2026-12-01"}}
	if err := Build(dir, runs, Options{}); err != nil {
		t.Fatal(err)
	}
	saved := make(map[string][]byte)
	for _, path := range paths {
		saved[path] = read(path)
	}
	if err := Build(dir, nil, Options{}); err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		if empty := read(path); len(empty) == 0 || bytes.Equal(empty, saved[path]) {
			t.Errorf("empty rebuild did not refresh %s", path)
		}
	}
	if string(read("data/research-notes.csv")) != "keep" {
		t.Fatal("unrelated data changed during rebuild")
	}
}
