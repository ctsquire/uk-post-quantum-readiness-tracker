package scan

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// Stored raw data layout, under data/raw:
//
//	2026/2026-12-07T030000Z.run.json   run metadata
//	2026/2026-12-07T030000Z.jsonl      one record per line
//
// JSON Lines keeps diffs readable and lets anyone process the files with
// standard tools.

// Write stores one run. It refuses to overwrite an existing run.
func Write(dir string, run result.Run, records []result.Record) (string, error) {
	if len(run.RunID) < 4 {
		return "", fmt.Errorf("bad run id %q", run.RunID)
	}
	sub := filepath.Join(dir, run.RunID[:4])
	if err := os.MkdirAll(sub, 0o750); err != nil {
		return "", err
	}
	base := filepath.Join(sub, run.RunID)
	if _, err := os.Stat(base + ".jsonl"); err == nil {
		return "", fmt.Errorf("run %s already exists", run.RunID)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	for _, r := range records {
		if err := enc.Encode(r); err != nil {
			return "", err
		}
	}
	if err := os.WriteFile(base+".jsonl", buf.Bytes(), 0o644); err != nil { //nolint:gosec // public data
		return "", err
	}
	meta, err := json.MarshalIndent(run, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(base+".run.json", append(meta, '\n'), 0o644); err != nil { //nolint:gosec // public data
		return "", err
	}
	return base, nil
}

// StoredRun is one run read back from disk.
type StoredRun struct {
	Run     result.Run
	Records []result.Record
}

// ReadAll loads every stored run under dir, oldest first.
func ReadAll(dir string) ([]StoredRun, error) {
	metas, err := filepath.Glob(filepath.Join(dir, "*", "*.run.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(metas)
	out := make([]StoredRun, 0, len(metas))
	for _, m := range metas {
		sr, err := readRun(m)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", m, err)
		}
		out = append(out, sr)
	}
	return out, nil
}

func readRun(metaPath string) (StoredRun, error) {
	var sr StoredRun
	b, err := os.ReadFile(metaPath) //nolint:gosec // path comes from our own glob
	if err != nil {
		return sr, err
	}
	if err := strictUnmarshal(b, &sr.Run); err != nil {
		return sr, err
	}
	if !result.SchemaSupported(sr.Run.Schema) {
		return sr, fmt.Errorf("schema %d not supported (want %d to %d)", sr.Run.Schema, result.MinSchemaVersion, result.SchemaVersion)
	}
	f, err := os.Open(strings.TrimSuffix(metaPath, ".run.json") + ".jsonl") //nolint:gosec // path comes from our own glob
	if err != nil {
		return sr, err
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 16<<20)
	line := 0
	for sc.Scan() {
		line++
		if len(bytes.TrimSpace(sc.Bytes())) == 0 {
			continue
		}
		var r result.Record
		if err := strictUnmarshal(sc.Bytes(), &r); err != nil {
			return sr, fmt.Errorf("line %d: %w", line, err)
		}
		sr.Records = append(sr.Records, r)
	}
	return sr, sc.Err()
}

func strictUnmarshal(b []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}
