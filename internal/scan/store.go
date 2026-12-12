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
	"reflect"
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
	// Stage below the year directory so ReadAll cannot discover a partial
	// run. Keep the normal year/filename layout for the supported reader.
	stage, err := os.MkdirTemp(sub, ".candidate-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	candidateDir := filepath.Join(stage, run.RunID[:4])
	if err := os.Mkdir(candidateDir, 0o750); err != nil {
		return "", err
	}
	candidate := filepath.Join(candidateDir, run.RunID)
	if err := writeRecords(candidate+".jsonl.gz", records); err != nil {
		return "", err
	}
	meta, err := json.MarshalIndent(run, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(candidate+".run.json", append(meta, '\n'), 0o644); err != nil { //nolint:gosec // public data
		return "", err
	}
	if err := ValidateRun(candidate + ".run.json"); err != nil {
		return "", fmt.Errorf("candidate run: %w", err)
	}
	// Links publish the already validated bytes without replacing an existing
	// file. The metadata is the reader's discovery point and appears last.
	if err := os.Link(candidate+".jsonl.gz", base+".jsonl.gz"); err != nil {
		return "", err
	}
	if err := os.Link(candidate+".run.json", base+".run.json"); err != nil {
		return "", errors.Join(err, os.Remove(base+".jsonl.gz"))
	}
	return base, nil
}

func writeRecords(path string, records []result.Record) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) //nolint:gosec // new file in private staging directory, public data
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(f)
	enc := json.NewEncoder(gz)
	enc.SetEscapeHTML(false)
	for _, r := range records {
		if err := enc.Encode(r); err != nil {
			return errors.Join(err, f.Close())
		}
	}
	return errors.Join(gz.Close(), f.Close())
}

// ValidateRun reads a candidate metadata/records pair with the dashboard's
// reader and checks that all the expected observations are present.
func ValidateRun(metaPath string) error {
	if !strings.HasSuffix(metaPath, ".run.json") {
		return errors.New("expected a .run.json metadata path")
	}
	sr, err := readRun(metaPath)
	if err != nil {
		return err
	}
	if len(sr.Records) != sr.Run.Endpoints {
		return fmt.Errorf("read %d records, metadata declares %d endpoints", len(sr.Records), sr.Run.Endpoints)
	}
	return nil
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

// The publication check compares the JSON values with the raw metadata.
// Reject lossy input (for example a missing connected flag) before append.
func checkVisitReplay(raw []byte, visits []result.WebsiteVisit) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	data, present := fields["website_visits"]
	if !present && len(visits) == 0 {
		return nil
	}
	encoded, err := json.Marshal(visits)
	if err != nil {
		return err
	}
	var original, replayed any
	if len(visits) == 0 || json.Unmarshal(data, &original) != nil ||
		json.Unmarshal(encoded, &replayed) != nil || !reflect.DeepEqual(original, replayed) {
		return errors.New("website visits cannot be reproduced exactly")
	}
	return nil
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
	if err := sr.Run.ValidateWebsiteVisits(); err != nil {
		return sr, err
	}
	if err := checkVisitReplay(b, sr.Run.WebsiteVisits); err != nil {
		return sr, err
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
		if r.Schema == 0 {
			return sr, fmt.Errorf("line %d: missing or zero observation schema (metadata %d)", line, sr.Run.Schema)
		}
		if r.Schema != sr.Run.Schema {
			return sr, fmt.Errorf("line %d: observation schema %d differs from metadata %d", line, r.Schema, sr.Run.Schema)
		}
		sr.Records = append(sr.Records, r)
	}
	return sr, sc.Err()
}

func strictUnmarshal(b []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if len(bytes.TrimSpace(b[dec.InputOffset():])) != 0 {
		return errors.New("unexpected data after JSON value")
	}
	return nil
}
