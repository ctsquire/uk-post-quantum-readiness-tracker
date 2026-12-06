package scan

import (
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
