package scan

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// Stored raw data layout, under data/raw:
//
//	2026/2026-12-07T030000Z.run.json   run metadata
//	2026/2026-12-07T030000Z.jsonl.gz   compressed records (older runs use .jsonl)
//
// JSON Lines can be processed with standard tools after decompression.

// Write stores one run. It refuses to overwrite an existing run.
func Write(dir string, run result.Run, records []result.Record) (string, error) {
	if err := result.ValidateRunID(run.RunID); err != nil {
		return "", err
	}
	for i, r := range records {
		if r.RunID != run.RunID {
			return "", fmt.Errorf("record %d: run ID %q differs from metadata %q", i+1, r.RunID, run.RunID)
		}
	}
	sub := filepath.Join(dir, run.RunID[:4])
	if err := os.MkdirAll(sub, 0o750); err != nil {
		return "", err
	}
	base := filepath.Join(sub, run.RunID)
	for _, suffix := range []string{".jsonl", ".jsonl.gz", ".run.json"} {
		if _, err := os.Stat(base + suffix); err == nil {
			return "", fmt.Errorf("run %s already exists", run.RunID)
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	enc := json.NewEncoder(gz)
	enc.SetEscapeHTML(false)
	for _, r := range records {
		if err := enc.Encode(r); err != nil {
			return "", err
		}
	}
	if err := gz.Close(); err != nil {
		return "", err
	}
	if err := writeNewFile(base+".jsonl.gz", buf.Bytes()); err != nil {
		return "", err
	}
	meta, err := json.MarshalIndent(run, "", "  ")
	if err != nil {
		return "", err
	}
	if err := writeNewFile(base+".run.json", append(meta, '\n')); err != nil {
		return "", err
	}
	return base, nil
}

// writeNewFile refuses to truncate a file created after the existence check.
func writeNewFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) //nolint:gosec // public data
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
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
	base := strings.TrimSuffix(metaPath, ".run.json")
	if err := result.ValidateRunID(sr.Run.RunID); err != nil {
		return sr, err
	}
	if filepath.Base(base) != sr.Run.RunID || filepath.Base(filepath.Dir(base)) != sr.Run.RunID[:4] {
		return sr, fmt.Errorf("run ID %q differs from stored path %q", sr.Run.RunID, base)
	}
	f, err := os.Open(base + ".jsonl.gz") //nolint:gosec // path comes from our own glob
	compressed := err == nil
	if compressed {
		if _, statErr := os.Stat(base + ".jsonl"); statErr == nil {
			_ = f.Close()
			return sr, fmt.Errorf("both compressed and uncompressed records exist for %s", base)
		} else if !errors.Is(statErr, os.ErrNotExist) {
			_ = f.Close()
			return sr, statErr
		}
	}
	if errors.Is(err, os.ErrNotExist) {
		f, err = os.Open(base + ".jsonl") //nolint:gosec // path comes from our own glob
	}
	if err != nil {
		return sr, err
	}
	defer func() { _ = f.Close() }()
	var reader io.Reader = f
	if compressed {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return sr, err
		}
		defer func() { _ = gz.Close() }()
		reader = gz
	}
	sc := bufio.NewScanner(reader)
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
		if r.RunID != sr.Run.RunID {
			return sr, fmt.Errorf("line %d: run ID %q differs from metadata %q", line, r.RunID, sr.Run.RunID)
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
