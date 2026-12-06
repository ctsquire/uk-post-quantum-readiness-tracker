package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/tri"
)

// Issue #12: rule changes are applied by recomputing every stored run from
// its raw files. This test stores two runs in the raw format (schema 2;
// the shared-host rule added no raw fields), builds the site, and checks
// that (a) the raw files are byte-for-byte unchanged and (b) both runs are
// assessed with the new shared-host rule.

const recomputeOrgs = `{
  "sector": "central-government",
  "description": "test",
  "organisations": [
    {
      "id": "department-for-work-pensions",
      "name": "Department for Work and Pensions",
      "register": {"name": "GOV.UK organisations API", "url": "https://www.gov.uk/api/organisations/department-for-work-pensions", "identifier": "department-for-work-pensions", "checked": "2026-12-03"},
      "endpoints": [
        {"host": "www.gov.uk", "role": "website", "source": "https://www.gov.uk/api/organisations/department-for-work-pensions", "shared": true,
         "operator": "Government Digital Service", "operator_source": "https://www.gov.uk/help/about-govuk"}
      ],
      "mail_domains": []
    },
    {
      "id": "hm-revenue-customs",
      "name": "HM Revenue & Customs",
      "register": {"name": "GOV.UK organisations API", "url": "https://www.gov.uk/api/organisations/hm-revenue-customs", "identifier": "hm-revenue-customs", "checked": "2026-12-03"},
      "endpoints": [
        {"host": "www.gov.uk", "role": "website", "source": "https://www.gov.uk/api/organisations/hm-revenue-customs", "shared": true},
        {"host": "www.tax.service.gov.uk", "role": "login", "source": "https://www.gov.uk/log-in-register-hmrc-online-services", "own_operator_source": "https://hmrc.example.test/tls-operations"}
      ],
      "mail_domains": []
    }
  ]
}`

// rawRun returns run metadata and records for one stored run. www.gov.uk
// is deliberately shown on a non-CDN network with post-quantum on, which
// under the old rule gave every department using it level 3. The TLS 1.0
// and 1.1 probes are refused with the protocol_version alert, so the basics
// are a definite pass (see issue #13: a refusal without that alert is
// unknown).
func rawRun(id, day string, taxPQ string) (meta, jsonl string) {
	meta = `{"schema":2,"run_id":"` + id + `","started_at":"` + day + `T03:00:00Z","finished_at":"` + day + `T03:05:00Z",` +
		`"scanner_version":"0.1.0","org_list_commit":"scan-register","go_version":"go1.24.0","vantage":"test","port25":{"checked":true,"open":false},` +
		`"settings":{"concurrency":8,"per_host_gap":"1s","handshake_timeout":"10s","retries":1,"user_agent":"test"},"endpoints":2}`
	probes := func(pq string) string {
		return `[{"name":"baseline","outcome":"accepted","version":"TLS 1.3","attempts":1,"duration_ms":10},` +
			`{"name":"pq_only","outcome":"` + pq + `","attempts":1,"duration_ms":10},` +
			`{"name":"tls13_classical","outcome":"accepted","attempts":1,"duration_ms":10},` +
			`{"name":"tls12_nofs","outcome":"rejected","attempts":1,"duration_ms":10},` +
			`{"name":"tls11","outcome":"rejected","alert":"protocol_version","attempts":1,"duration_ms":10},` +
			`{"name":"tls10","outcome":"rejected","alert":"protocol_version","attempts":1,"duration_ms":10}]`
	}
	rec := func(host, role, orgIDs, pq string) string {
		return `{"schema":2,"run_id":"` + id + `","org_ids":` + orgIDs + `,"host":"` + host + `","port":443,"role":"` + role + `",` +
			`"started_at":"` + day + `T03:00:01Z","dns":{"addresses":["192.0.2.10"],"probed_ip":"192.0.2.10"},` +
			`"network":{"asn":64500,"as_name":"EXAMPLE-HOSTING","source":"test"},` +
			`"http":{"status":200,"headers":{"server":"nginx"}},"probes":` + probes(pq) + `}`
	}
	jsonl = rec("www.gov.uk", "website", `["department-for-work-pensions","hm-revenue-customs"]`, "accepted") + "\n" +
		rec("www.tax.service.gov.uk", "login", `["hm-revenue-customs"]`, taxPQ) + "\n"
	return meta, jsonl
}

func TestBuildRecomputesStoredRunsWithoutChangingThem(t *testing.T) {
	orgsDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(orgsDir, "central-government.json"), []byte(recomputeOrgs), 0o600); err != nil {
		t.Fatal(err)
	}
	raw := t.TempDir()
	if err := os.MkdirAll(filepath.Join(raw, "2026"), 0o750); err != nil {
		t.Fatal(err)
	}
	runs := []struct{ id, day, taxPQ string }{
		{"2026-12-01T030000Z", "2026-12-01", "rejected"}, // old scan cannot exclude other hybrid groups
		{"2026-12-02T030000Z", "2026-12-02", "accepted"}, // HMRC's own login post-quantum
	}
	for _, r := range runs {
		meta, jsonl := rawRun(r.id, r.day, r.taxPQ)
		write(t, filepath.Join(raw, "2026", r.id+".run.json"), meta)
		write(t, filepath.Join(raw, "2026", r.id+".jsonl"), jsonl)
	}
	before := hashTree(t, raw)

	site := t.TempDir()
	var out bytes.Buffer
	args := []string{"build", "-orgs", orgsDir, "-raw", raw, "-out", site,
		"-build-commit", "build-commit", "-org-commit", "assessment-register", "-raw-commit", "raw-commit"}
	if err := run(context.Background(), args, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "from 2 runs") {
		t.Fatalf("unexpected output %q", out.String())
	}
	after := hashTree(t, raw)
	if len(before) != 4 || len(after) != len(before) {
		t.Fatalf("raw files changed: before %v, after %v", before, after)
	}
	for k, v := range before {
		if after[k] != v {
			t.Fatalf("raw file %s changed during build", k)
		}
	}

	type org struct {
		ID      string   `json:"id"`
		Level   *int     `json:"level"`
		AtLeast bool     `json:"at_least"`
		Reasons []string `json:"reasons"`
	}
	type summary struct {
		RunID             string `json:"run_id"`
		ScannerVersion    string `json:"scanner_version"`
		ScanOrgListCommit string `json:"scan_org_list_commit"`
		Release           string `json:"release"`
		BuildCommit       string `json:"build_commit"`
		OrgListCommit     string `json:"org_list_commit"`
		RawCommit         string `json:"raw_commit"`
		Orgs              []org  `json:"organisations"`
		Edge              struct {
			PQOwn      int `json:"pq_own"`
			PQPlatform int `json:"pq_via_platform"`
		} `json:"web_hosts"`
	}
	want := map[string]map[string]string{ // run -> org -> level
		"2026-12-01T030000Z": {"department-for-work-pensions": "≥2", "hm-revenue-customs": "≥2"},
		"2026-12-02T030000Z": {"department-for-work-pensions": "≥2", "hm-revenue-customs": "≥3"},
	}
	for _, r := range runs {
		b, err := os.ReadFile(filepath.Join(site, "data", "runs", r.id+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var s summary
		if err := json.Unmarshal(b, &s); err != nil {
			t.Fatal(err)
		}
		if s.RunID != r.id || s.ScannerVersion != "0.1.0" || s.ScanOrgListCommit != "scan-register" ||
			s.Release != version || s.BuildCommit != "build-commit" || s.OrgListCommit != "assessment-register" ||
			s.RawCommit != "raw-commit" {
			t.Errorf("run %s: missing or incorrect provenance: %s", r.id, b)
		}
		for _, o := range s.Orgs {
			got := "none"
			if o.Level != nil {
				got = string(rune('0' + *o.Level))
				if o.AtLeast {
					got = "≥" + got
				}
			}
			if got != want[r.id][o.ID] {
				t.Errorf("run %s, %s: level %s, want %s; reasons %q", r.id, o.ID, got, want[r.id][o.ID], o.Reasons)
			}
		}
		if r.taxPQ == "accepted" && (s.Edge.PQOwn != 1 || !bytes.Contains(b, []byte(`"source": "https://hmrc.example.test/tls-operations"`))) {
			t.Errorf("run %s: sourced login missing from own bucket or attribution: %+v", r.id, s.Edge)
		}
		if s.Edge.PQPlatform != 1 {
			t.Errorf("run %s: www.gov.uk should count as a shared platform, edge = %+v", r.id, s.Edge)
		}
	}
	page, err := os.ReadFile(filepath.Join(site, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"shared platform", "run by Government Digital Service", "Scanner version", "0.1.0",
		"Source for third-party operator", "Source for organisational control", "https://hmrc.example.test/tls-operations",
		"scan-register", "build-commit", "assessment-register", "raw-commit", runs[1].id} {
		if !strings.Contains(string(page), s) {
			t.Errorf("page missing %q", s)
		}
	}
}

func TestBuildReplaysCurrentWebListings(t *testing.T) {
	const id = "2026-12-02T030000Z"
	raw := t.TempDir()
	year := filepath.Join(raw, "2026")
	if err := os.Mkdir(year, 0o750); err != nil {
		t.Fatal(err)
	}
	meta, records := rawRun(id, "2026-12-02", "accepted")
	write(t, filepath.Join(year, id+".run.json"), meta)
	write(t, filepath.Join(year, id+".jsonl"), records)

	for _, tc := range []struct {
		name            string
		edit            func(*orgs.Organisation)
		website, login  tri.State
		conclusiveLogin bool
	}{
		{"complete", func(*orgs.Organisation) {}, tri.Yes, tri.Yes, true},
		{"added login", func(o *orgs.Organisation) {
			o.Endpoints = append(o.Endpoints, orgs.Endpoint{Host: "new.example.test", Role: result.RoleLogin, Source: "https://example.test/login"})
		}, tri.Yes, tri.Unknown, true},
		{"login changed to API", func(o *orgs.Organisation) {
			o.Endpoints[1].Role = result.RoleAPI
		}, tri.Yes, tri.Unknown, false},
		{"website replaced", func(o *orgs.Organisation) {
			o.Endpoints[0].Host = "new.example.test"
		}, tri.Unknown, tri.Yes, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var register orgs.File
			if err := json.Unmarshal([]byte(recomputeOrgs), &register); err != nil {
				t.Fatal(err)
			}
			hmrc := &register.Organisations[1]
			tc.edit(hmrc)
			b, err := json.Marshal(register)
			if err != nil {
				t.Fatal(err)
			}
			list, site := t.TempDir(), t.TempDir()
			write(t, filepath.Join(list, "central-government.json"), string(b))
			args := []string{"build", "-orgs", list, "-raw", raw, "-out", site}
			if err := run(t.Context(), args, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
				t.Fatal(err)
			}
			b, err = os.ReadFile(filepath.Join(site, "data", "runs", id+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var s assess.RunSummary
			if err := json.Unmarshal(b, &s); err != nil {
				t.Fatal(err)
			}
			for _, o := range s.Orgs {
				if o.ID != hmrc.ID {
					continue
				}
				c := o.Coverage
				if c.WebsitePQ != tc.website || c.LoginPQ != tc.login || c.LoginConclusive != tc.conclusiveLogin ||
					c.APIPQ != tri.Unknown || c.APIConclusive {
					t.Fatalf("unexpected coverage: %+v", c)
				}
				if tc.name == "complete" {
					if o.Level == nil || *o.Level != 3 || !o.AtLeast || c.AllWebTLS13 != tri.Yes || c.AnyLegacyTLS != tri.No {
						t.Fatalf("want at least level 3 with complete web observations: %+v", o)
					}
				} else if o.Level != nil || c.AllWebTLS13 != tri.Unknown || c.AnyLegacyTLS != tri.Unknown {
					t.Fatalf("incomplete web observations should leave level 1 unknown: %+v", o)
				}
				return
			}
			t.Fatalf("run missing %s", hmrc.ID)
		})
	}
}

func write(t *testing.T, path, s string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
}

func hashTree(t *testing.T, dir string) map[string][32]byte {
	t.Helper()
	out := map[string][32]byte{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p) //nolint:gosec // test temp dir
		if err != nil {
			return err
		}
		out[p] = sha256.Sum256(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
