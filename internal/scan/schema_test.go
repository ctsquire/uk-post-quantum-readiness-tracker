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
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// writeRawRun writes a run exactly as stored on disk, bypassing Write, so
// the test can hold data in an older format.
func writeRawRun(t *testing.T, dir, runID, runJSON, jsonl string) {
	t.Helper()
	writeRawRunWithSuffix(t, dir, runID, runJSON, jsonl, ".jsonl")
}

func writeRawRunWithSuffix(t *testing.T, dir, runID, runJSON, jsonl, suffix string) {
	t.Helper()
	sub := filepath.Join(dir, runID[:4])
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, runID+".run.json"), []byte(runJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	records := []byte(jsonl)
	if suffix == ".jsonl.gz" {
		var b bytes.Buffer
		w := gzip.NewWriter(&b)
		if _, err := w.Write(records); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		records = b.Bytes()
	}
	if err := os.WriteFile(filepath.Join(sub, runID+suffix), records, 0o600); err != nil {
		t.Fatal(err)
	}
}

const schema1Run = `{"schema":%d,"run_id":"2026-12-01T030000Z","started_at":"2026-12-01T03:00:00Z",` +
	`"finished_at":"2026-12-01T03:10:00Z","scanner_version":"v0.1.0","go_version":"go1.24.7","vantage":"test",` +
	`"port25":{"checked":true,"open":false},"settings":{"concurrency":8,"per_host_gap":"1s",` +
	`"handshake_timeout":"10s","retries":1,"user_agent":"test"},"endpoints":1}`

// A line as schema 1 wrote it: no "alert" field on any probe.
const schema1Line = `{"schema":1,"run_id":"2026-12-01T030000Z","org_ids":["org"],"host":"www.org.test","port":443,` +
	`"role":"website","started_at":"2026-12-01T03:00:00Z","dns":{"probed_ip":"192.0.2.1"},` +
	`"probes":[{"name":"tls10","outcome":"rejected","error":"remote error: tls: protocol version not supported",` +
	`"attempts":1,"duration_ms":5}]}` + "\n"

func TestOlderSchemaRunsStillRead(t *testing.T) {
	dir := t.TempDir()
	writeRawRun(t, dir, "2026-12-01T030000Z", strings.Replace(schema1Run, "%d", "1", 1), schema1Line)
	runs, err := ReadAll(dir)
	if err != nil {
		t.Fatalf("schema 1 run should still be readable: %v", err)
	}
	if len(runs) != 1 || len(runs[0].Records) != 1 {
		t.Fatalf("runs = %+v", runs)
	}
	if p := runs[0].Records[0].ProbeByName(result.ProbeTLS10); p == nil || p.Alert != "" || p.Outcome != result.OutcomeRejected {
		t.Fatalf("tls10 probe = %+v", p)
	}
}

func TestRejectLossyVisitsBeforeAppend(t *testing.T) {
	dir := t.TempDir()
	const id = "2026-12-01T030000Z"
	meta := strings.TrimSuffix(strings.Replace(schema1Run, "%d", "3", 1), "}") +
		`,"website_visits":[{"id":"example","url":"https://example.test/","at":"2026-12-01T03:01:00Z"}]}`
	line := strings.Replace(schema1Line, `"schema":1`, `"schema":3`, 1)
	writeRawRun(t, dir, id, meta, line)
	if err := ValidateRun(filepath.Join(dir, "2026", id+".run.json")); err == nil || !strings.Contains(err.Error(), "cannot be reproduced") {
		t.Fatalf("missing connected accepted: %v", err)
	}
}

func TestUnknownSchemaRefused(t *testing.T) {
	for _, v := range []string{"0", "99"} {
		dir := t.TempDir()
		writeRawRun(t, dir, "2026-12-01T030000Z", strings.Replace(schema1Run, "%d", v, 1), schema1Line)
		if _, err := ReadAll(dir); err == nil || !strings.Contains(err.Error(), "schema "+v+" not supported") {
			t.Errorf("schema %s: err = %v, want refusal", v, err)
		}
	}
}

func TestRejectsObservationSchemaMismatch(t *testing.T) {
	const id = "2026-12-01T030000Z"
	const meta = `{"schema":2,"run_id":"` + id + `","endpoints":2}`
	const first = `{"schema":2,"run_id":"` + id + `"}` + "\n\n"
	for _, tc := range []struct{ name, second, want string }{
		{"missing", `{"run_id":"` + id + `"}`, "line 3: missing or zero observation schema"},
		{"zero", `{"schema":0,"run_id":"` + id + `"}`, "line 3: missing or zero observation schema"},
		{"incompatible", schema1Line, "line 3: observation schema 1 differs from metadata 2"},
		{"unsupported", `{"schema":99,"run_id":"` + id + `"}`, "line 3: observation schema 99 differs from metadata 2"},
	} {
		for _, suffix := range []string{".jsonl", ".jsonl.gz"} {
			t.Run(tc.name+suffix, func(t *testing.T) {
				dir := t.TempDir()
				writeRawRunWithSuffix(t, dir, id, meta, first+tc.second, suffix)
				metaPath := filepath.Join(dir, "2026", id+".run.json")
				if err := ValidateRun(metaPath); err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Errorf("ValidateRun error = %v, want %q", err, tc.want)
				}
				if _, err := ReadAll(dir); err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Errorf("ReadAll error = %v, want %q", err, tc.want)
				}
			})
		}
	}
}

func TestValidateRunRejectsTrailingData(t *testing.T) {
	dir := t.TempDir()
	id := "2026-12-01T030000Z"
	writeRawRun(t, dir, id, strings.Replace(schema1Run, "%d", "1", 1), strings.TrimSpace(schema1Line)+" {}\n")
	if err := ValidateRun(filepath.Join(dir, "2026", id+".run.json")); err == nil {
		t.Fatal("accepted two JSON values on one record line")
	}
}

func TestInvalidCandidateLeavesHistoryUsable(t *testing.T) {
	dir := t.TempDir()
	id := "2026-12-01T030000Z"
	writeRawRun(t, dir, id, strings.Replace(schema1Run, "%d", "1", 1), schema1Line)
	before, err := ReadAll(dir)
	if err != nil {
		t.Fatal(err)
	}
	run := result.Run{Schema: result.SchemaVersion, RunID: "2026-12-02T030000Z", Endpoints: 1}
	rec := result.Record{Schema: run.Schema, RunID: run.RunID}
	for _, tc := range []struct {
		name    string
		records []result.Record
	}{
		{"missing record", nil},
		{"unsupported observation schema", []result.Record{{Schema: 99, RunID: run.RunID}}},
		{"record exceeds the raw reader limit", []result.Record{{Schema: run.Schema, RunID: run.RunID, Host: strings.Repeat("a", 16<<20)}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Write(dir, run, tc.records); err == nil {
				t.Fatal("accepted invalid candidate")
			}
			after, err := ReadAll(dir)
			if err != nil || !reflect.DeepEqual(before, after) {
				t.Fatalf("history after failed append = %+v, %v", after, err)
			}
			entries, err := os.ReadDir(filepath.Join(dir, "2026"))
			if err != nil || len(entries) != 2 {
				t.Fatalf("unexpected files after failed append: %v, %v", entries, err)
			}
		})
	}
	if _, err := Write(dir, run, []result.Record{rec}); err != nil {
		t.Fatalf("retry corrected candidate: %v", err)
	}
}

func TestAlertSurvivesWriteAndRead(t *testing.T) {
	dir := t.TempDir()
	run := result.Run{Schema: result.SchemaVersion, RunID: "2026-12-03T030000Z", StartedAt: time.Unix(0, 0).UTC(), Endpoints: 1}
	rec := result.Record{Schema: result.SchemaVersion, RunID: run.RunID, Host: "www.org.test", Role: result.RoleWebsite,
		Probes: []result.Probe{{Name: result.ProbeTLS10, Outcome: result.OutcomeRejected, Alert: "handshake_failure"}}}
	if _, err := Write(dir, run, []result.Record{rec}); err != nil {
		t.Fatal(err)
	}
	runs, err := ReadAll(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := runs[0].Records[0].Probes[0].Alert; got != "handshake_failure" {
		t.Fatalf("alert = %q after round trip", got)
	}
	f, err := os.Open(filepath.Join(dir, "2026", run.RunID+".jsonl.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gz.Close() }()
	b, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"alert":"handshake_failure"`) {
		t.Fatalf("raw line should name the alert: %s", b)
	}
}
