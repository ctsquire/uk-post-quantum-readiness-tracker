package result

import (
	"testing"
	"time"
)

func TestValidateWebsiteVisits(t *testing.T) {
	now := time.Now().UTC()
	v := WebsiteVisit{ID: "org", URL: "https://example.test/", At: now}
	r := Run{Schema: 3, StartedAt: now.Add(-time.Minute), FinishedAt: now, WebsiteVisits: []WebsiteVisit{v}}
	if err := r.ValidateWebsiteVisits(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*Run){
		func(r *Run) { r.Schema = 2 },
		func(r *Run) { r.WebsiteVisits = append(r.WebsiteVisits, v) },
		func(r *Run) { r.WebsiteVisits[0].At = now.Add(time.Minute) },
		func(r *Run) { r.WebsiteVisits[0].ID = "" },
		func(r *Run) { r.WebsiteVisits[0].URL = "http://example.test/" },
		func(r *Run) { r.WebsiteVisits[0].KeyExchange = "X25519" },
	} {
		bad := r
		bad.WebsiteVisits = []WebsiteVisit{v}
		change(&bad)
		if err := bad.ValidateWebsiteVisits(); err == nil {
			t.Fatalf("invalid run accepted: %+v", bad)
		}
	}
}
