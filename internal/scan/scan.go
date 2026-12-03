// Package scan turns the organisation list into a set of endpoints, probes
// each one politely, and returns raw records.
package scan

import (
	"context"
	"crypto/x509"
	"runtime"
	"sort"
	"sync"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/netinfo"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/probe"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// Config holds the politeness and identity settings for a run.
type Config struct {
	Concurrency      int           // endpoints probed at once (different hosts)
	PerHostGap       time.Duration // pause between connections to the same host
	HandshakeTimeout time.Duration
	SMTPTimeout      time.Duration
	Retries          int
	UserAgent        string
	HeloName         string // name we give mail servers in EHLO
	SkipMail         bool
	Port25Target     string // host:port of a well-known MX, used to test whether port 25 is open here
	MaxMXPerDomain   int
	Vantage          string
	ScannerVersion   string
	OrgListCommit    string
}

// Scanner runs scans. Dialer, Resolver and Roots may be replaced in tests.
type Scanner struct {
	Config   Config
	Dialer   probe.Dialer
	Resolver netinfo.Resolver
	Roots    *x509.CertPool
	Now      func() time.Time
	// WebPort and MailPort default to 443 and 25; tests change them.
	WebPort  int
	MailPort int
}

type endpoint struct {
	host    string
	role    result.Role
	mailFor string
	orgIDs  []string
	dnsErr  string // set when the endpoint could not be built (e.g. MX lookup failed)
}

// Run scans every endpoint of every organisation and returns the run
// metadata and one record per endpoint, sorted for stable diffs.
func (s *Scanner) Run(ctx context.Context, list []orgs.Organisation, runID string) (result.Run, []result.Record) {
	now := s.now
	run := result.Run{
		Schema:         result.SchemaVersion,
		RunID:          runID,
		StartedAt:      now().UTC(),
		ScannerVersion: s.Config.ScannerVersion,
		GoVersion:      runtime.Version(),
		Vantage:        s.Config.Vantage,
		OrgListCommit:  s.Config.OrgListCommit,
		Settings: result.Settings{
			Concurrency:      s.Config.Concurrency,
			PerHostGap:       s.Config.PerHostGap.String(),
			HandshakeTimeout: s.Config.HandshakeTimeout.String(),
			Retries:          s.Config.Retries,
			UserAgent:        s.Config.UserAgent,
		},
	}

	eps := s.webEndpoints(list)
	if !s.Config.SkipMail {
		eps = append(eps, s.mailEndpoints(ctx, list)...)
	}
	mailBlocked := false
	if s.Config.SkipMail {
		mailBlocked = true
	} else if hasMail(eps) {
		run.Port25 = probe.Port25Open(ctx, s.Dialer, s.Config.Port25Target, 15*time.Second)
		mailBlocked = !run.Port25.Open
	}

	records := make([]result.Record, len(eps))
	work := make(chan int)
	var wg sync.WaitGroup
	conc := s.Config.Concurrency
	if conc < 1 {
		conc = 1
	}
	for w := 0; w < conc; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range work {
				records[i] = s.scanEndpoint(ctx, eps[i], runID, mailBlocked)
			}
		}()
	}
	for i := range eps {
		select {
		case work <- i:
		case <-ctx.Done():
		}
	}
	close(work)
	wg.Wait()

	sort.Slice(records, func(i, j int) bool {
		a, b := records[i], records[j]
		if a.Role != b.Role {
			return a.Role < b.Role
		}
		if a.Host != b.Host {
			return a.Host < b.Host
		}
		return a.MailFor < b.MailFor
	})
	run.Endpoints = len(records)
	run.FinishedAt = now().UTC()
	return run, records
}

// webEndpoints de-duplicates hosts across organisations so a shared host
// such as www.gov.uk is probed once and attributed to every owner.
func (s *Scanner) webEndpoints(list []orgs.Organisation) []endpoint {
	idx := map[string]int{}
	var eps []endpoint
	for _, o := range list {
		for _, e := range o.Endpoints {
			key := string(e.Role) + "|" + e.Host
			if i, ok := idx[key]; ok {
				eps[i].orgIDs = append(eps[i].orgIDs, o.ID)
				continue
			}
			idx[key] = len(eps)
			eps = append(eps, endpoint{host: e.Host, role: e.Role, orgIDs: []string{o.ID}})
		}
	}
	return eps
}

func (s *Scanner) mailEndpoints(ctx context.Context, list []orgs.Organisation) []endpoint {
	owners := map[string][]string{}
	var domains []string
	for _, o := range list {
		for _, d := range o.MailDomains {
			if _, ok := owners[d.Domain]; !ok {
				domains = append(domains, d.Domain)
			}
			owners[d.Domain] = append(owners[d.Domain], o.ID)
		}
	}
	limit := s.Config.MaxMXPerDomain
	if limit < 1 {
		limit = 5
	}
	var eps []endpoint
	for _, d := range domains {
		mxs, err := netinfo.LookupMX(ctx, s.Resolver, d, limit)
		if err != nil || len(mxs) == 0 {
			msg := "no MX records"
			if err != nil {
				msg = "MX lookup: " + err.Error()
			}
			eps = append(eps, endpoint{role: result.RoleMail, mailFor: d, orgIDs: owners[d], dnsErr: msg})
			continue
		}
		for _, mx := range mxs {
			eps = append(eps, endpoint{host: mx, role: result.RoleMail, mailFor: d, orgIDs: owners[d]})
		}
	}
	return eps
}

func hasMail(eps []endpoint) bool {
	for _, e := range eps {
		if e.role == result.RoleMail && e.host != "" {
			return true
		}
	}
	return false
}

func (s *Scanner) scanEndpoint(ctx context.Context, ep endpoint, runID string, mailBlocked bool) result.Record {
	rec := result.Record{
		Schema: result.SchemaVersion, RunID: runID, OrgIDs: ep.orgIDs,
		Host: ep.host, Role: ep.role, MailFor: ep.mailFor, StartedAt: s.now().UTC(),
	}
	isMail := ep.role == result.RoleMail
	specs := probe.WebSpecs()
	rec.Port = s.webPort()
	if isMail {
		specs = probe.MailSpecs()
		rec.Port = s.mailPort()
	}
	if ep.dnsErr != "" {
		rec.DNS.Error = ep.dnsErr
		rec.Probes = skipped(specs, ep.dnsErr)
		return rec
	}

	rec.DNS = netinfo.Resolve(ctx, s.Resolver, ep.host)
	if rec.DNS.Probed == "" {
		rec.Probes = skipped(specs, "no address: "+rec.DNS.Error)
		return rec
	}
	nw := netinfo.LookupASN(ctx, s.Resolver, rec.DNS.Probed)
	rec.Network = &nw

	if isMail && mailBlocked {
		rec.Probes = skipped(specs, "port 25 is blocked where this scan ran")
		return rec
	}

	prober := &probe.Prober{
		Dialer: s.Dialer, Timeout: s.Config.HandshakeTimeout, Retries: s.Config.Retries,
		RetryDelay: 3 * s.Config.PerHostGap, Gap: s.Config.PerHostGap, Roots: s.Roots, Now: s.Now,
	}
	target := probe.Target{Host: ep.host, IP: rec.DNS.Probed, Port: rec.Port}
	var out probe.Output
	if isMail {
		prober.Timeout = s.Config.SMTPTimeout
		info := &result.SMTP{}
		out = prober.Run(ctx, target, specs, probe.SMTPPreamble(s.Config.HeloName, info))
		rec.SMTP = info
	} else {
		prober.ALPN = []string{"h2", "http/1.1"}
		out = prober.Run(ctx, target, specs, nil)
		f := &probe.HTTPFetcher{Dialer: s.Dialer, Timeout: s.Config.HandshakeTimeout, UserAgent: s.Config.UserAgent}
		h, _ := f.Fetch(ctx, ep.host, rec.DNS.Probed, rec.Port)
		rec.HTTP = &h
	}
	rec.Probes, rec.Certs, rec.Verify = out.Probes, out.Certs, out.Verify
	return rec
}

func skipped(specs []probe.Spec, why string) []result.Probe {
	out := make([]result.Probe, len(specs))
	for i, sp := range specs {
		out[i] = result.Probe{Name: sp.Name, Outcome: result.OutcomeSkipped, Error: why}
	}
	return out
}

func (s *Scanner) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Scanner) webPort() int {
	if s.WebPort != 0 {
		return s.WebPort
	}
	return 443
}

func (s *Scanner) mailPort() int {
	if s.MailPort != 0 {
		return s.MailPort
	}
	return 25
}

// RunID formats a start time as a run identifier and file name stem.
func RunID(t time.Time) string {
	return t.UTC().Format("2006-01-02T150405Z")
}
