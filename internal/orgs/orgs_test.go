package orgs

import (
	"path/filepath"
	"strings"
	"testing"
)

const validFile = `{
  "sector": "nhs-trusts",
  "description": "test",
  "organisations": [{
    "id": "a-trust", "name": "A Trust",
    "register": {"name": "ODS", "url": "https://example.test/A", "identifier": "ODS A", "checked": "2026-12-03"},
    "endpoints": [{"host": "www.a.nhs.test", "role": "website", "source": "https://example.test/A"}],
    "mail_domains": [{"domain": "a.nhs.test", "source": "https://example.test/A"}]
  }]
}`

func TestParseAndValidateGood(t *testing.T) {
	f, err := Parse([]byte(validFile))
	if err != nil {
		t.Fatal(err)
	}
	if errs := Validate(f.Organisations); len(errs) != 0 {
		t.Fatal(errs)
	}
	if f.Organisations[0].Sector != SectorNHSTrusts {
		t.Fatal("sector not propagated")
	}
}

func TestParseRejectsUnknownFields(t *testing.T) {
	bad := strings.Replace(validFile, `"description"`, `"summary"`, 1)
	if _, err := Parse([]byte(bad)); err == nil {
		t.Fatal("an unknown field name must be an error")
	}
}

func TestValidateCatchesProblems(t *testing.T) {
	f, err := Parse([]byte(validFile))
	if err != nil {
		t.Fatal(err)
	}
	o := f.Organisations[0]
	cases := map[string]func(o *Organisation){
		"bad id":                        func(o *Organisation) { o.ID = "A Trust" },
		"no source":                     func(o *Organisation) { o.Endpoints[0].Source = "" },
		"http source":                   func(o *Organisation) { o.Endpoints[0].Source = "http://example.test" },
		"scheme in host":                func(o *Organisation) { o.Endpoints[0].Host = "https://www.a.nhs.test" },
		"no website":                    func(o *Organisation) { o.Endpoints[0].Role = "login" },
		"mail as host":                  func(o *Organisation) { o.Endpoints[0].Role = "mail" },
		"bad date":                      func(o *Organisation) { o.Register.Checked = "3 Dec 2026" },
		"bad mail":                      func(o *Organisation) { o.MailDomains[0].Domain = "not a domain" },
		"shared NHSmail domain":         func(o *Organisation) { o.MailDomains[0].Domain = "nhs.net" },
		"own operator with HTTP source": func(o *Organisation) { o.Endpoints[0].OwnOperatorSource = "http://example.test" },
		"shared host with own operator source": func(o *Organisation) {
			o.Endpoints[0].Shared, o.Endpoints[0].OwnOperatorSource = true, "https://example.test"
		},
		"third-party and own operator": func(o *Organisation) {
			o.Endpoints[0].Operator, o.Endpoints[0].OperatorSource = "Platform Ltd", "https://platform.test"
			o.Endpoints[0].OwnOperatorSource = "https://example.test"
		},
		"operator without source": func(o *Organisation) { o.Endpoints[0].Operator = "Platform Ltd" },
		"operator with http source": func(o *Organisation) {
			o.Endpoints[0].Operator, o.Endpoints[0].OperatorSource = "Platform Ltd", "http://example.test"
		},
		"operator source without operator": func(o *Organisation) { o.Endpoints[0].OperatorSource = "https://example.test" },
		"operator with spaces": func(o *Organisation) {
			o.Endpoints[0].Operator, o.Endpoints[0].OperatorSource = " Platform Ltd", "https://example.test"
		},
	}
	for name, mutate := range cases {
		c := o
		c.Endpoints = append([]Endpoint{}, o.Endpoints...)
		c.MailDomains = append([]Domain{}, o.MailDomains...)
		mutate(&c)
		if errs := Validate([]Organisation{c}); len(errs) == 0 {
			t.Errorf("%s: expected a validation error", name)
		}
	}
}

func TestSharedHostsMustBeMarked(t *testing.T) {
	f, _ := Parse([]byte(validFile))
	a := f.Organisations[0]
	b := a
	b.ID = "b-trust"
	if errs := Validate([]Organisation{a, b}); len(errs) != 2 {
		t.Fatalf("want 2 errors (one per owner), got %v", errs)
	}
	a.Endpoints = []Endpoint{{Host: a.Endpoints[0].Host, Role: "website", Source: a.Endpoints[0].Source, Shared: true}}
	b.Endpoints = a.Endpoints
	if errs := Validate([]Organisation{a, b}); len(errs) != 0 {
		t.Fatal(errs)
	}
}

func TestOperatorIsOptionalAndParsed(t *testing.T) {
	// Files written before the operator field existed must still validate.
	f, err := Parse([]byte(validFile))
	if err != nil {
		t.Fatal(err)
	}
	if f.Organisations[0].Endpoints[0].Operator != "" {
		t.Fatal("operator should default to empty")
	}
	withOp := strings.Replace(validFile, `"role": "website", "source": "https://example.test/A"}`,
		`"role": "website", "source": "https://example.test/A", "operator": "Platform Ltd", "operator_source": "https://platform.test/customers"}`, 1)
	f, err = Parse([]byte(withOp))
	if err != nil {
		t.Fatal(err)
	}
	e := f.Organisations[0].Endpoints[0]
	if e.Operator != "Platform Ltd" || e.OperatorSource != "https://platform.test/customers" {
		t.Fatalf("operator not parsed: %+v", e)
	}
	if errs := Validate(f.Organisations); len(errs) != 0 {
		t.Fatal(errs)
	}
}

func TestRepositoryDataIsValid(t *testing.T) {
	dir := filepath.Join("..", "..", "data", "organisations")
	if _, err := LoadDir(dir); err != nil {
		t.Fatal(err)
	}
}
