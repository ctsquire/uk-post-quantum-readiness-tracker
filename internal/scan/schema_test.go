package scan

import (
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// writeRawRun writes a run exactly as stored on disk, bypassing Write, so
// the test can hold data in an older format.
func writeRawRun(t *testing.T, dir, runID, runJSON, jsonl string) {
	t.Helper()
	sub := filepath.Join(dir, runID[:4])
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, runID+".run.json"), []byte(runJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, runID+".jsonl"), []byte(jsonl), 0o600); err != nil {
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

func TestUnknownSchemaRefused(t *testing.T) {
	for _, v := range []string{"0", "99"} {
		dir := t.TempDir()
		writeRawRun(t, dir, "2026-12-01T030000Z", strings.Replace(schema1Run, "%d", v, 1), schema1Line)
		if _, err := ReadAll(dir); err == nil || !strings.Contains(err.Error(), "schema "+v+" not supported") {
			t.Errorf("schema %s: err = %v, want refusal", v, err)
		}
	}
}

func TestAlertSurvivesWriteAndRead(t *testing.T) {
	dir := t.TempDir()
	run := result.Run{Schema: result.SchemaVersion, RunID: "2026-12-03T030000Z", StartedAt: time.Unix(0, 0).UTC()}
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
