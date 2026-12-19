package dashboard

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// Version 2 adds preview.png to this list. Version 1 claims exactly these files, even when
// there are no runs. Use a new marker before claiming additional paths.
var uiAssetNames = []string{
	"dashboard.css", "overview.css", "search.css", "quantum.css",
	"dashboard.js", "overview.js", "search.js",
	"inter-latin.woff2", "inter-license.txt",
}

// Build publishes the dashboard into outDir, which may also contain caller-owned files.
func Build(outDir string, runs []assess.RunSummary, opt Options) (err error) {
	seen := make(map[string]bool, len(runs))
	for _, run := range runs {
		if err := result.ValidateRunID(run.RunID); err != nil {
			return err
		}
		if seen[run.RunID] {
			return fmt.Errorf("duplicate run ID %q", run.RunID)
		}
		seen[run.RunID] = true
	}
	if err := os.MkdirAll(outDir, 0o750); err != nil {
		return err
	}
	root, err := os.OpenRoot(outDir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	// A second builder must not inspect or replace a half-published inventory.
	const work = ".pqtracker-build"
	if err := root.Mkdir(work, 0o700); err != nil {
		return fmt.Errorf("create dashboard staging directory: %w", err)
	}
	keepBackups := false
	defer func() {
		if !keepBackups {
			err = errors.Join(err, root.RemoveAll(work))
		}
	}()
	stage := filepath.Join(work, "new")
	if err := render(filepath.Join(outDir, stage), runs, opt); err != nil {
		return err
	}

	// Only these directories are shared with the caller. Never follow a link
	// into an unrelated directory, even one elsewhere in the output tree.
	for _, dir := range []string{"data", "data/runs", "org", "sector", "group"} {
		info, err := root.Lstat(dir)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if err := root.Mkdir(dir, 0o750); err != nil {
				return err
			}
		case err != nil:
			return err
		case !info.IsDir():
			return fmt.Errorf("dashboard output %s is not a directory", dir)
		}
	}
	owned, err := previousOutputs(root)
	if err != nil {
		return err
	}
	// Start with stale outputs, then mark every freshly rendered file for installation.
	install := make(map[string]bool, len(owned))
	for path := range owned {
		install[path] = false
	}
	err = fs.WalkDir(os.DirFS(filepath.Join(outDir, stage)), ".", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			install[path] = true
		}
		return err
	})
	if err != nil {
		return err
	}
	type change struct {
		path, backup string
	}
	rename := func(from, to string) error {
		return os.Rename(filepath.Join(outDir, from), filepath.Join(outDir, to))
	}
	var changes []change
	defer func() {
		if err == nil {
			return
		}
		for _, c := range slices.Backward(changes) {
			var restoreErr error
			if c.backup == "" {
				restoreErr = root.Remove(c.path)
			} else {
				restoreErr = rename(c.backup, c.path)
			}
			if restoreErr != nil {
				keepBackups = true
				err = errors.Join(err, fmt.Errorf("rollback %s (backups in %s): %w", c.path, work, restoreErr))
			}
		}
	}()
	for _, path := range slices.Sorted(maps.Keys(install)) {
		info, err := root.Lstat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if !install[path] {
				continue
			}
		case err != nil:
			return err
		case !owned[path] || !info.Mode().IsRegular():
			return fmt.Errorf("refusing to replace unrelated output %s", path)
		default:
			backup := filepath.Join(work, "old", path)
			if err := root.MkdirAll(filepath.Dir(backup), 0o700); err != nil {
				return err
			}
			if err := rename(path, backup); err != nil {
				return err
			}
			changes = append(changes, change{path, backup})
		}
		if install[path] {
			if err := rename(filepath.Join(stage, path), path); err != nil {
				return err
			}
			if info == nil {
				changes = append(changes, change{path, ""})
			}
		}
	}
	return nil
}

// The published history and per-run exports also describe sites built before
// rebuild cleanup existed. Use their IDs rather than claiming every HTML or
// JSON file in the destination directories.
func previousOutputs(site *os.Root) (map[string]bool, error) {
	read := func(path string) ([]byte, error) {
		info, err := site.Lstat(path)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("previous dashboard file %s is not a regular file", path)
		}
		return site.ReadFile(path)
	}
	owned := map[string]bool{}
	history, err := read("data/history.json")
	if errors.Is(err, fs.ErrNotExist) {
		return owned, nil
	}
	if err != nil {
		return nil, err
	}
	index, err := read("index.html")
	if err != nil {
		return nil, err
	}
	// Older dashboards predate the generator marker and sitemap.
	if bytes.Contains(index, []byte(`<meta name="generator" content="pqtracker">`)) {
		owned["sitemap.xml"] = true
		v2 := bytes.Contains(index, []byte(`<meta name="pqtracker-ui" content="2">`))
		if v2 {
			owned["preview.png"] = true
		}
		if v2 || bytes.Contains(index, []byte(`<meta name="pqtracker-ui" content="1">`)) {
			for _, name := range uiAssetNames {
				owned[name] = true
			}
		}
		if bytes.Contains(index, []byte(`<link rel="alternate" type="application/json" href="data/index.json">`)) {
			owned["data/index.json"] = true
		}
	} else if !bytes.Contains(index, []byte("<title>UK post-quantum readiness tracker</title>")) {
		return nil, fmt.Errorf("existing index.html is not the dashboard")
	}
	var rows []struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal(history, &rows); err != nil {
		return nil, fmt.Errorf("read previous dashboard history: %w", err)
	}
	for _, path := range []string{"index.html", "quantum.html", "data/build.json", "data/history.json"} {
		owned[path] = true
	}
	if bytes.Contains(index, []byte(`href="`+briefPath+`"`)) {
		owned[briefPath] = true
	}
	if bytes.Contains(index, []byte(`href="registers.html"`)) {
		owned["registers.html"] = true
		owned["data/registers.json"] = true
	}
	if bytes.Contains(index, []byte(`href="coverage.html"`)) {
		owned["coverage.html"] = true
		owned["data/coverage.json"] = true
	}
	if bytes.Contains(index, []byte(`href="paired-coverage.html"`)) {
		owned["paired-coverage.html"] = true
		owned["data/paired-coverage.json"] = true
		owned["data/paired-coverage.csv"] = true
	}
	if bytes.Contains(index, []byte(`href="research.html"`)) {
		owned["research.html"] = true
		owned["data/research.json"] = true
		owned["data/research.csv"] = true
	}
	if bytes.Contains(index, []byte(`href="data/directory.json"`)) {
		data, err := read("data/directory.json")
		if err != nil {
			return nil, err
		}
		if err := previousDirectoryOutputs(data, owned); err != nil {
			return nil, err
		}
	}
	if len(rows) > 0 {
		for _, path := range []string{"freshness.js", "data/latest.csv", "data/latest.json"} {
			owned[path] = true
		}
	}
	for _, row := range rows {
		if err := result.ValidateRunID(row.RunID); err != nil {
			return nil, fmt.Errorf("previous history: %w", err)
		}
		path := "data/runs/" + row.RunID + ".json"
		if owned[path] {
			return nil, fmt.Errorf("duplicate previous run ID %q", row.RunID)
		}
		data, err := read(path)
		if err != nil {
			return nil, err
		}
		var run struct {
			RunID string                `json:"run_id"`
			Orgs  []struct{ ID string } `json:"organisations"`
		}
		if err := json.Unmarshal(data, &run); err != nil {
			return nil, fmt.Errorf("read previous %s: %w", path, err)
		}
		if run.RunID != row.RunID {
			return nil, fmt.Errorf("previous %s identifies run %q", path, run.RunID)
		}
		owned[path] = true
		for _, org := range run.Orgs {
			if !safeID.MatchString(org.ID) {
				return nil, fmt.Errorf("invalid previous organisation id %q", org.ID)
			}
			owned["org/"+org.ID+".html"] = true
		}
	}
	// A dashboard may predate comparisons. Leave any unrelated file alone.
	if data, err := read("compare.html"); err == nil {
		owned["compare.html"] = bytes.Contains(data, []byte(`<meta name="generator" content="pqtracker-compare">`))
		if owned["compare.html"] && bytes.Contains(data, []byte(`<script src="comparison-history.js?`)) {
			owned["comparison-history.js"] = true
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return owned, nil
}
