// Package netinfo answers "where does this name point, and whose network is
// that address on?" using ordinary DNS.
//
// Network ownership comes from Team Cymru's public IP-to-ASN service, queried
// over DNS. An ASN (autonomous system number) is the number a network operator
// such as Cloudflare (AS13335) uses to announce its addresses on the internet.
package netinfo

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/diagnostic"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// Resolver is the subset of *net.Resolver we use, so tests can fake it.
type Resolver interface {
	LookupHost(ctx context.Context, host string) ([]string, error)
	LookupCNAME(ctx context.Context, host string) (string, error)
	LookupTXT(ctx context.Context, name string) ([]string, error)
	LookupMX(ctx context.Context, name string) ([]*net.MX, error)
}

// ASNSource names the data source in raw records.
const ASNSource = "team-cymru-dns"

// Resolve looks up a host's addresses and canonical name. The probed address
// is the first IPv4 address (CI runners often lack IPv6), else the first.
func Resolve(ctx context.Context, r Resolver, host string) result.DNS {
	var out result.DNS
	if cname, err := r.LookupCNAME(ctx, host); err == nil {
		c := strings.TrimSuffix(strings.ToLower(cname), ".")
		if c != "" && c != host {
			out.CNAME = c
		}
	}
	addrs, err := r.LookupHost(ctx, host)
	if err != nil {
		out.Error = diagnostic.FromError(err, diagnostic.DNS)
		return out
	}
	sort.SliceStable(addrs, func(i, j int) bool {
		return is4(addrs[i]) && !is4(addrs[j])
	})
	out.Addresses = addrs
	if len(addrs) > 0 {
		out.Probed = addrs[0]
	}
	return out
}

func is4(s string) bool {
	a, err := netip.ParseAddr(s)
	return err == nil && a.Is4()
}

// LookupMX returns MX host names for a domain, best preference first, capped
// at limit. A "null MX" (RFC 7505: the domain accepts no mail) returns an
// empty list and no error.
func LookupMX(ctx context.Context, r Resolver, domain string, limit int) ([]string, error) {
	mxs, err := r.LookupMX(ctx, domain)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(mxs, func(i, j int) bool { return mxs[i].Pref < mxs[j].Pref })
	seen := map[string]bool{}
	var out []string
	for _, mx := range mxs {
		h := strings.TrimSuffix(strings.ToLower(mx.Host), ".")
		if h == "" || seen[h] {
			continue
		}
		seen[h] = true
		out = append(out, h)
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

// LookupASN finds the network that announces ip.
func LookupASN(ctx context.Context, r Resolver, ip string) result.Network {
	out := result.Network{Source: ASNSource}
	q, err := originQuery(ip)
	if err != nil {
		out.Error = diagnostic.NetworkRecord
		return out
	}
	txts, err := r.LookupTXT(ctx, q)
	if err != nil {
		out.Error = diagnostic.FromError(err, diagnostic.DNS)
		return out
	}
	if len(txts) == 0 {
		out.Error = diagnostic.NetworkRecord
		return out
	}
	asn, prefix, err := ParseOriginTXT(txts[0])
	if err != nil {
		out.Error = diagnostic.NetworkRecord
		return out
	}
	out.ASN, out.Prefix = asn, prefix
	if names, err := r.LookupTXT(ctx, fmt.Sprintf("AS%d.asn.cymru.com", asn)); err == nil && len(names) > 0 {
		out.Name = ParseASNameTXT(names[0])
	}
	return out
}

// originQuery builds the reversed-address query name, e.g. 1.2.3.4 becomes
// 4.3.2.1.origin.asn.cymru.com.
func originQuery(ip string) (string, error) {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return "", err
	}
	if a.Is4() || a.Is4In6() {
		b := a.Unmap().As4()
		return fmt.Sprintf("%d.%d.%d.%d.origin.asn.cymru.com", b[3], b[2], b[1], b[0]), nil
	}
	b := a.As16()
	var sb strings.Builder
	for i := len(b) - 1; i >= 0; i-- {
		fmt.Fprintf(&sb, "%x.%x.", b[i]&0x0f, b[i]>>4)
	}
	sb.WriteString("origin6.asn.cymru.com")
	return sb.String(), nil
}

// ParseOriginTXT parses "13335 | 104.16.0.0/13 | US | arin | 2014-03-28".
// When several ASNs announce the prefix the first is used.
func ParseOriginTXT(s string) (uint32, string, error) {
	parts := strings.Split(s, "|")
	if len(parts) < 2 {
		return 0, "", errors.New("malformed origin record")
	}
	first := strings.Fields(strings.TrimSpace(parts[0]))
	if len(first) == 0 {
		return 0, "", errors.New("origin record has no ASN")
	}
	n, err := strconv.ParseUint(first[0], 10, 32)
	if err != nil {
		return 0, "", fmt.Errorf("bad ASN %q", first[0])
	}
	return uint32(n), strings.TrimSpace(parts[1]), nil
}

// ParseASNameTXT parses "13335 | US | arin | 2010-07-14 | CLOUDFLARENET - Cloudflare, Inc., US".
func ParseASNameTXT(s string) string {
	parts := strings.Split(s, "|")
	if len(parts) < 5 {
		return ""
	}
	return strings.TrimSpace(parts[4])
}
