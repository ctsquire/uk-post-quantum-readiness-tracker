package netinfo

import (
	"context"
	"errors"
	"net"
	"testing"
)

type fakeResolver struct {
	hosts map[string][]string
	cname map[string]string
	txt   map[string][]string
	mx    map[string][]*net.MX
}

func (f fakeResolver) LookupHost(_ context.Context, h string) ([]string, error) {
	if v, ok := f.hosts[h]; ok {
		return v, nil
	}
	return nil, errors.New("no such host")
}
func (f fakeResolver) LookupCNAME(_ context.Context, h string) (string, error) {
	if v, ok := f.cname[h]; ok {
		return v, nil
	}
	return h + ".", nil
}
func (f fakeResolver) LookupTXT(_ context.Context, n string) ([]string, error) {
	if v, ok := f.txt[n]; ok {
		return v, nil
	}
	return nil, errors.New("nxdomain")
}
func (f fakeResolver) LookupMX(_ context.Context, n string) ([]*net.MX, error) {
	if v, ok := f.mx[n]; ok {
		return v, nil
	}
	return nil, errors.New("nxdomain")
}

func TestResolvePrefersIPv4AndRecordsCNAME(t *testing.T) {
	r := fakeResolver{
		hosts: map[string][]string{"www.x.test": {"2001:db8::1", "192.0.2.7"}},
		cname: map[string]string{"www.x.test": "x.cdn.cloudflare.net."},
	}
	d := Resolve(context.Background(), r, "www.x.test")
	if d.Probed != "192.0.2.7" || d.CNAME != "x.cdn.cloudflare.net" || len(d.Addresses) != 2 {
		t.Fatalf("%+v", d)
	}
	d = Resolve(context.Background(), r, "missing.test")
	if d.Probed != "" || d.Error == "" {
		t.Fatalf("%+v", d)
	}
}

func TestLookupASN(t *testing.T) {
	r := fakeResolver{txt: map[string][]string{
		"7.2.0.192.origin.asn.cymru.com": {"13335 | 192.0.2.0/24 | US | arin | 2014-03-28"},
		"AS13335.asn.cymru.com":          {"13335 | US | arin | 2010-07-14 | CLOUDFLARENET - Cloudflare, Inc., US"},
	}}
	n := LookupASN(context.Background(), r, "192.0.2.7")
	if n.ASN != 13335 || n.Prefix != "192.0.2.0/24" || n.Name != "CLOUDFLARENET - Cloudflare, Inc., US" || n.Error != "" {
		t.Fatalf("%+v", n)
	}
	n = LookupASN(context.Background(), r, "198.51.100.1")
	if n.ASN != 0 || n.Error == "" {
		t.Fatalf("missing lookup should be an error: %+v", n)
	}
}

func TestOriginQueryIPv6(t *testing.T) {
	q, err := originQuery("2001:db8::1")
	if err != nil {
		t.Fatal(err)
	}
	want := "1.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.8.b.d.0.1.0.0.2.origin6.asn.cymru.com"
	if q != want {
		t.Fatalf("got %s", q)
	}
}

func TestParseOriginTXT(t *testing.T) {
	if _, _, err := ParseOriginTXT("garbage"); err == nil {
		t.Error("want error")
	}
	asn, _, err := ParseOriginTXT("8075 16509 | 1.2.3.0/24 | US | arin |")
	if err != nil || asn != 8075 {
		t.Errorf("multi-origin: %d %v", asn, err)
	}
}

func TestLookupMXOrdersAndDeduplicates(t *testing.T) {
	r := fakeResolver{mx: map[string][]*net.MX{"x.test": {
		{Host: "b.mx.test.", Pref: 20}, {Host: "a.mx.test.", Pref: 10}, {Host: "A.MX.test.", Pref: 30}, {Host: ".", Pref: 0},
	}}}
	got, err := LookupMX(context.Background(), r, "x.test", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "a.mx.test" || got[1] != "b.mx.test" {
		t.Fatalf("%v", got)
	}
}
