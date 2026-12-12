package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/scan"
)

func TestDailyWebsiteScope(t *testing.T) {
	t.Setenv("PQTRACKER_DAILY_WEBSITES", "")
	if includeDailyWebsites("", false) {
		t.Fatal("unexpected visits on ordinary local scan")
	}
	t.Setenv("PQTRACKER_DAILY_WEBSITES", "1")
	if !includeDailyWebsites("", false) || includeDailyWebsites("example", false) || includeDailyWebsites("", true) {
		t.Fatal("daily visits must be limited to full stored runs")
	}
}

func TestWebsiteVisitReplay(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		calls.Add(1)
		if req.Method != http.MethodHead || req.URL.Path != "/about" || req.UserAgent() != "test" {
			t.Errorf("unexpected request %s %s", req.Method, req.URL.Path)
		}
		w.Header().Set("Location", "/redirect")
		w.WriteHeader(http.StatusFound)
	}))
	defer server.Close()
	client := websiteClient()
	client.Transport = server.Client().Transport
	start := time.Now().UTC()
	visits := []result.WebsiteVisit{{ID: "sample", URL: server.URL + "/about"}, {ID: "invalid", URL: "http://example.test/"}}
	visitWebsites(t.Context(), client, "test", visits)
	if calls.Load() != 1 || !visits[0].Connected || visits[0].KeyExchange == "" || visits[1].Connected {
		t.Fatalf("unexpected requests or outcomes %d %+v", calls.Load(), visits)
	}
	// Store the local fixture under a stable public-format example URL.
	visits[0].URL = "https://example.test/about"
	visits[1].URL = "https://unavailable.test/"
	run := result.Run{Schema: result.SchemaVersion, RunID: result.RunID(start), StartedAt: start, FinishedAt: time.Now().UTC(), WebsiteVisits: visits}
	dir := t.TempDir()
	if _, err := scan.Write(dir, run, nil); err != nil {
		t.Fatal(err)
	}
	stored, err := scan.ReadAll(dir)
	if err != nil || len(stored) != 1 {
		t.Fatalf("read: %v, runs %d", err, len(stored))
	}
	s := assess.Summarise(nil, stored[0].Run, stored[0].Records)
	if len(s.WebsiteVisits) != 2 || s.WebsiteVisits[0] != visits[0] || s.WebsiteVisits[1] != visits[1] || s.Edge.Total != 0 || len(s.Orgs) != 0 {
		t.Fatalf("website visits must replay independently: %+v", s)
	}
}

func TestWebsiteVisitCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	visits := []result.WebsiteVisit{{ID: "a", URL: "https://example.test/"}}
	visitWebsites(ctx, websiteClient(), "test", visits)
	if !visits[0].At.IsZero() {
		t.Fatal("cancelled visit was attempted")
	}
}
