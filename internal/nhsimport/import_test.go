package nhsimport

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestRunOffline(t *testing.T) {
	requests := []string{}
	client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		requests = append(requests, req.URL.String())
		var body []byte
		if req.URL.RawQuery != "" {
			body = []byte(`{"Organisations":[{"OrgId":"R0A"},{"OrgId":"RAP"},{"OrgId":"RQF"},{"OrgId":"RA7"},{"OrgId":"T01"}]}`)
		} else {
			var err error
			body, err = os.ReadFile(filepath.Join("testdata", strings.ToLower(filepath.Base(req.URL.Path))+".json"))
			if err != nil {
				return nil, err
			}
		}
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(strings.NewReader(string(body))), Header: make(http.Header)}, nil
	})}
	path := filepath.Join(t.TempDir(), "trusts.json")
	original := `{"organisations":[{"name":"Old trust","register":{"identifier":"ODS RAP"}},{"name":"Manchester","register":{"identifier":"ODS R0A"},"endpoints":[{"host":"corrected.example.org","role":"website","note":"deliberate"}]}]}`
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	today := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	report, err := Run(context.Background(), client, path, today, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 6 {
		t.Fatalf("requests: %v", requests)
	}
	// The agent handoff exercises these same two candidates. R0A has a
	// different curated name but the same ODS code, so it is never queued.
	raw, err := os.ReadFile("testdata/discovery-new.json")
	if err != nil {
		t.Fatal(err)
	}
	var want Report
	if err := json.Unmarshal(raw, &want.New); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(report.New, want.New) {
		t.Errorf("new: %+v", report.New)
	}
	if len(report.Ended) != 1 || report.Ended[0].Code != "RAP" || report.Ended[0].LegalEnd != "2024-12-31" || fmt.Sprint(report.Ended[0].Successors) != "[RAL]" {
		t.Errorf("ended: %+v", report.Ended)
	}
	if len(report.Websites) != 1 || report.Websites[0].ODS != "mft.nhs.uk" || report.Websites[0].Listed[0] != "corrected.example.org" {
		t.Errorf("websites: %+v", report.Websites)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != original {
		t.Fatalf("curated list changed: %v", err)
	}
}
func TestRecordRules(t *testing.T) {
	for _, tc := range []struct {
		name        string
		wantCountry string
		wantHost    string
		successor   bool
	}{{"r0a", "ENGLAND", "mft.nhs.uk", false}, {"rqf", "WALES", "www.velindre-tr.wales.nhs.uk", false}, {"rap", "ENGLAND", "www.northmid.nhs.uk", true}, {"ra7", "ENGLAND", "", false}} {
		t.Run(tc.name, func(t *testing.T) {
			b, err := os.ReadFile(filepath.Join("testdata", tc.name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var r record
			if err = json.Unmarshal(b, &r); err != nil {
				t.Fatal(err)
			}
			host, err := website(r)
			if err != nil || host != tc.wantHost {
				t.Fatalf("host %q: %v", host, err)
			}
			if r.Organisation.GeoLoc.Location.Country != tc.wantCountry {
				t.Fatal("country")
			}
			found := false
			for _, s := range r.Organisation.Succs.Succ {
				if s.Type == "Successor" {
					found = true
				}
			}
			if found != tc.successor {
				t.Fatal("successor")
			}
		})
	}
}

func TestLegalEndAndSuccessor(t *testing.T) {
	raw, err := os.ReadFile("testdata/r0a.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, dates, succ string
		ended             bool
	}{
		{"end today", `[{"Type":"Legal","End":"2026-12-05"}]`, `[]`, true},
		{"future end", `[{"Type":"Legal","End":"2026-12-06"}]`, `[]`, false},
		{"operational end", `[{"Type":"Operational","End":"2020-01-01"}]`, `[]`, false},
		{"successor without end", `[]`, `[{"Type":"Successor","Target":{"OrgId":{"extension":"RAL"}}}]`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body map[string]any
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Fatal(err)
			}
			o := body["Organisation"].(map[string]any)
			var dates, succ any
			if err := json.Unmarshal([]byte(tc.dates), &dates); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(tc.succ), &succ); err != nil {
				t.Fatal(err)
			}
			o["Date"] = dates
			o["Succs"] = map[string]any{"Succ": succ}
			modified, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
				b := modified
				if req.URL.RawQuery != "" {
					b = []byte(`{"Organisations":[{"OrgId":"R0A"}]}`)
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(b))), Header: make(http.Header)}, nil
			})}
			path := filepath.Join(t.TempDir(), "list.json")
			if err := os.WriteFile(path, []byte(`{"organisations":[{"name":"Manchester","register":{"identifier":"ODS R0A"}}]}`), 0600); err != nil {
				t.Fatal(err)
			}
			report, err := Run(context.Background(), client, path, time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC), 0)
			if err != nil {
				t.Fatal(err)
			}
			if (len(report.Ended) > 0) != tc.ended {
				t.Fatalf("ended: %+v", report.Ended)
			}
		})
	}
}
