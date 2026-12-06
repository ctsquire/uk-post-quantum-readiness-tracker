package scan

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCompressedAndLegacyRunsReadIdentically(t *testing.T) {
	id := "2026-12-01T030000Z"
	legacy := t.TempDir()
	writeRawRun(t, legacy, id, strings.Replace(schema1Run, "%d", "1", 1), schema1Line)
	old, err := ReadAll(legacy)
	if err != nil {
		t.Fatal(err)
	}
	compressed := t.TempDir()
	if _, err := Write(compressed, old[0].Run, old[0].Records); err != nil {
		t.Fatal(err)
	}
	got, err := ReadAll(compressed)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(old, got) {
		t.Fatalf("round trips differ: %#v vs %#v", old, got)
	}
	if _, err := Write(legacy, old[0].Run, old[0].Records); err == nil {
		t.Fatal("overwrote legacy run")
	}
	if _, err := Write(compressed, old[0].Run, old[0].Records); err == nil {
		t.Fatal("overwrote compressed run")
	}
	path := filepath.Join(compressed, "2026", id+".jsonl.gz")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b[:len(b)-4], 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadAll(compressed); err == nil {
		t.Fatal("accepted truncated gzip")
	}
}

func TestConflictingRecordFilesRejected(t *testing.T) {
	id := "2026-12-01T030000Z"
	dir := t.TempDir()
	writeRawRun(t, dir, id, strings.Replace(schema1Run, "%d", "1", 1), schema1Line)
	runs, err := ReadAll(dir)
	if err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	if _, err := Write(other, runs[0].Run, runs[0].Records); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(other, "2026", id+".jsonl.gz"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "2026", id+".jsonl.gz"), b, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadAll(dir); err == nil {
		t.Fatal("accepted conflicting record files")
	}
}

func TestReadRejectsConflictingRunIdentity(t *testing.T) {
	const id = "2026-12-01T030000Z"
	const other = "2026-12-02T030000Z"
	meta := strings.Replace(schema1Run, "%d", "1", 1)
	for _, tc := range []struct{ name, stem, metadata, line string }{
		{"metadata differs from filename", id, strings.Replace(meta, id, other, 1), schema1Line},
		{"bad timestamp", "2026-13-01T030000Z", strings.Replace(meta, id, "2026-13-01T030000Z", 1), ""},
		{"second record differs", id, meta, schema1Line + strings.Replace(schema1Line, id, other, 1)},
	} {
		for _, suffix := range []string{".jsonl", ".jsonl.gz"} {
			t.Run(tc.name+suffix, func(t *testing.T) {
				dir := t.TempDir()
				writeRawRun(t, dir, tc.stem, tc.metadata, tc.line)
				if suffix == ".jsonl.gz" {
					base := filepath.Join(dir, "2026", tc.stem)
					var b bytes.Buffer
					w := gzip.NewWriter(&b)
					if _, err := io.WriteString(w, tc.line); err != nil {
						t.Fatal(err)
					}
					if err := w.Close(); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(base+suffix, b.Bytes(), 0600); err != nil {
						t.Fatal(err)
					}
					if err := os.Remove(base + ".jsonl"); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := ReadAll(dir); err == nil {
					t.Fatal("accepted conflicting identity")
				}
			})
		}
	}
}

func TestReadRejectsDuplicateRunInAnotherDirectory(t *testing.T) {
	const id = "2026-12-01T030000Z"
	dir := t.TempDir()
	for _, raw := range []string{dir, filepath.Join(dir, "copy")} {
		writeRawRun(t, raw, id, strings.Replace(schema1Run, "%d", "1", 1), schema1Line)
	}
	if err := os.Rename(filepath.Join(dir, "copy", "2026"), filepath.Join(dir, "2027")); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadAll(dir); err == nil {
		t.Fatal("accepted duplicate run")
	}
}
