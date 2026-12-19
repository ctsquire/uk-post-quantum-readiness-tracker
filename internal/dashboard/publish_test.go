package dashboard

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
)

func TestUIAssetOwnership(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "data"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "data/history.json"), []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	for _, tc := range []struct {
		marker string
		owned  bool
	}{
		{"", false},
		{`<meta name="pqtracker-ui" content="1">`, true},
		{`<meta name="pqtracker-ui" content="2">`, true},
		{`<meta name="pqtracker-ui" content="10">`, false},
	} {
		index := `<meta name="generator" content="pqtracker">` + tc.marker
		if err := root.WriteFile("index.html", []byte(index), 0o600); err != nil {
			t.Fatal(err)
		}
		owned, err := previousOutputs(root)
		if err != nil {
			t.Fatal(err)
		}
		if owned["preview.png"] != (tc.marker == `<meta name="pqtracker-ui" content="2">`) {
			t.Errorf("wrong preview ownership for %q", tc.marker)
		}
		for _, name := range uiAssetNames {
			if owned[name] != tc.owned {
				t.Errorf("marker %q: ownership of %s = %v, want %v", tc.marker, name, owned[name], tc.owned)
			}
		}
	}
}

func TestPublicationUpgrade(t *testing.T) {
	dir := t.TempDir()
	paths := []string{"research.html", "data/research.json", "data/research.csv", "paired-coverage.html", "data/paired-coverage.json", "data/paired-coverage.csv"}
	// Older dashboards can share the output directory with the caller.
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
	write("custom.css", "keep")
	for _, path := range append(paths, "search.js") {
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
	// Assets belong to the dashboard after the upgrade. Replace a stale
	// copy of each one on the next build even if it has no observations.
	for _, name := range uiAssetNames {
		saved[name] = read(name)
		write(name, "stale")
	}
	if err := Build(dir, nil, Options{}); err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		if empty := read(path); len(empty) == 0 || bytes.Equal(empty, saved[path]) {
			t.Errorf("empty rebuild did not refresh %s", path)
		}
	}
	for _, name := range uiAssetNames {
		if len(saved[name]) == 0 || !bytes.Equal(read(name), saved[name]) {
			t.Errorf("empty rebuild did not restore %s", name)
		}
	}
	if err := Build(dir, runs, Options{}); err != nil {
		t.Fatalf("refresh from an empty dashboard: %v", err)
	}
	if string(read("data/research-notes.csv")) != "keep" || string(read("custom.css")) != "keep" {
		t.Fatal("unrelated data changed during rebuild")
	}
}
