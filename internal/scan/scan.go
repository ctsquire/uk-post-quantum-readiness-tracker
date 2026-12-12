// Package scan turns the organisation list into a set of endpoints, probes
// each one politely, and returns raw records.
package scan

import (
	"context"
	"crypto/x509"
	"runtime"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/diagnostic"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/netinfo"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/probe"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// Config holds the politeness and identity settings for a run.
type Config struct {
	Concurrency      int           // hosts probed at once; one host is never probed by two workers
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

// attribution is one way a host appears in the organisation list: under a
// web role, or as a mail server for one mail domain. Each attribution becomes
// one raw record.
type attribution struct {
	role    result.Role
	mailFor string
	orgIDs  []string
}

// hostJob is every connection this run makes to one host name. One worker
// runs a whole job, in order, pausing PerHostGap between connections, so no
// two connections to the same host overlap and each kind of probe is made
// once however many organisations, roles or mail domains use the host.
type hostJob struct {
	host string
	web  []attribution // the web roles the host is listed under; empty if none
	mail []attribution // one per mail domain this host receives mail for; empty if none
}

// Run scans the measurement inventory of each organisation and returns the run
// metadata and one record per endpoint, sorted for stable diffs.
//
// An endpoint is a (host, role) pair for web hosts and a (mail domain, MX
// host) pair for mail. Endpoints that share a host are probed together, once,
// and the same observations are written into each endpoint's record.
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

	list = slices.Clone(list)
	for i, o := range list {
		list[i], _ = o.Inventory()
	}
	g := newJobs()
	s.addWeb(g, list)
	var records []result.Record
	if !s.Config.SkipMail {
		records = append(records, s.addMail(ctx, g, list, runID)...)
	}
	jobs := g.list
	mailBlocked := false
	if s.Config.SkipMail {
		mailBlocked = true
	} else if hasMail(jobs) {
		run.Port25 = probe.Port25Open(ctx, s.Dialer, s.Config.Port25Target, 15*time.Second)
		mailBlocked = !run.Port25.Open
	}

	perJob := make([][]result.Record, len(jobs))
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
				perJob[i] = s.scanHost(ctx, jobs[i], runID, mailBlocked)
			}
		}()
	}
	for i := range jobs {
		select {
		case work <- i:
		case <-ctx.Done():
		}
	}
	close(work)
	wg.Wait()
	for _, recs := range perJob {
		records = append(records, recs...)
	}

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

// jobSet groups attributions by host name, keeping first-seen order.
type jobSet struct {
	idx  map[string]int
	list []hostJob
}

func newJobs() *jobSet { return &jobSet{idx: map[string]int{}} }

func (g *jobSet) job(host string) *hostJob {
	i, ok := g.idx[host]
	if !ok {
		i = len(g.list)
		g.idx[host] = i
		g.list = append(g.list, hostJob{host: host})
	}
	return &g.list[i]
}

// add appends orgID to the attribution with the same role and mail domain,
// or creates it.
func add(as []attribution, role result.Role, mailFor, orgID string) []attribution {
	for i := range as {
		if as[i].role == role && as[i].mailFor == mailFor {
			if !contains(as[i].orgIDs, orgID) {
				as[i].orgIDs = append(as[i].orgIDs, orgID)
			}
			return as
		}
	}
	return append(as, attribution{role: role, mailFor: mailFor, orgIDs: []string{orgID}})
}

// addWeb adds every web endpoint. A host shared by several organisations
// (such as www.gov.uk) or listed under several roles is still one job.
func (s *Scanner) addWeb(g *jobSet, list []orgs.Organisation) {
	for _, o := range list {
		for _, e := range o.Endpoints {
			j := g.job(e.Host)
			j.web = add(j.web, e.Role, "", o.ID)
		}
	}
}

// addMail looks up each mail domain's MX hosts and adds one mail attribution
// per (domain, MX host). An MX host used by several domains (common with
// hosted mail-security services) is still one job. Domains whose MX lookup
// failed cannot be probed; their records are returned directly.
func (s *Scanner) addMail(ctx context.Context, g *jobSet, list []orgs.Organisation, runID string) []result.Record {
	owners := map[string][]string{}
	var domains []string
	for _, o := range list {
		for _, d := range o.MailDomains {
			if _, ok := owners[d.Domain]; !ok {
				domains = append(domains, d.Domain)
			}
			if !contains(owners[d.Domain], o.ID) {
				owners[d.Domain] = append(owners[d.Domain], o.ID)
			}
		}
	}
	limit := s.Config.MaxMXPerDomain
	if limit < 1 {
		limit = 5
	}
	var failed []result.Record
	for _, d := range domains {
		mxs, err := netinfo.LookupMX(ctx, s.Resolver, d, limit)
		if err != nil || len(mxs) == 0 {
			msg := diagnostic.NoMX
			if err != nil {
				msg = diagnostic.FromError(err, diagnostic.DNS)
			}
			rec := s.newRecord(runID, "", attribution{role: result.RoleMail, mailFor: d, orgIDs: owners[d]})
			rec.Port = s.mailPort()
			rec.DNS.Error = msg
			rec.Probes = skipped(probe.MailSpecs(), msg)
			failed = append(failed, rec)
			continue
		}
		for _, mx := range mxs {
			j := g.job(mx)
			for _, id := range owners[d] {
				j.mail = add(j.mail, result.RoleMail, d, id)
			}
		}
	}
	return failed
}

func hasMail(jobs []hostJob) bool {
	for _, j := range jobs {
		if len(j.mail) > 0 {
			return true
		}
	}
	return false
}

func (s *Scanner) newRecord(runID, host string, a attribution) result.Record {
	return result.Record{
		Schema: result.SchemaVersion, RunID: runID, OrgIDs: a.orgIDs,
		Host: host, Role: a.role, MailFor: a.mailFor, StartedAt: s.now().UTC(),
	}
}

// scanHost makes every connection for one host, one after another, and
// returns one record per attribution. The order is: web probes, a pause, the
// homepage request, a pause, then mail probes. DNS and network-owner lookups
// go to resolvers, not to the host, and are made once.
func (s *Scanner) scanHost(ctx context.Context, j hostJob, runID string, mailBlocked bool) []result.Record {
	// base holds what is common to every record for this host.
	base := result.Record{Schema: result.SchemaVersion, RunID: runID, Host: j.host, StartedAt: s.now().UTC()}
	base.DNS = netinfo.Resolve(ctx, s.Resolver, j.host)
	if base.DNS.Probed != "" {
		nw := netinfo.LookupASN(ctx, s.Resolver, base.DNS.Probed)
		base.Network = &nw
	}
	prober := &probe.Prober{
		Dialer: s.Dialer, Timeout: s.Config.HandshakeTimeout, Retries: s.Config.Retries,
		RetryDelay: 3 * s.Config.PerHostGap, Gap: s.Config.PerHostGap, Roots: s.Roots, Now: s.Now,
	}

	var out []result.Record
	connected := false // whether this job has already connected to the host
	if len(j.web) > 0 {
		rec := base
		rec.Port = s.webPort()
		specs := probe.WebSpecs()
		if rec.DNS.Probed == "" {
			rec.Probes = skipped(specs, diagnostic.NoAddress)
		} else {
			prober.ALPN = []string{"h2", "http/1.1"}
			o := prober.Run(ctx, probe.Target{Host: j.host, IP: rec.DNS.Probed, Port: rec.Port}, specs, nil)
			rec.Probes, rec.Certs, rec.Verify = o.Probes, o.Certs, o.Verify
			var h result.HTTP
			if err := sleep(ctx, s.Config.PerHostGap); err != nil {
				h.Error = diagnostic.FromError(err, diagnostic.HTTP)
			} else {
				f := &probe.HTTPFetcher{Dialer: s.Dialer, Timeout: s.Config.HandshakeTimeout, UserAgent: s.Config.UserAgent}
				h, _ = f.Fetch(ctx, j.host, rec.DNS.Probed, rec.Port)
			}
			rec.HTTP = &h
			connected = true
		}
		out = append(out, attribute(rec, j.web)...)
	}
	if len(j.mail) > 0 {
		rec := base
		rec.Port = s.mailPort()
		specs := probe.MailSpecs()
		switch {
		case rec.DNS.Probed == "":
			rec.Probes = skipped(specs, diagnostic.NoAddress)
		case mailBlocked:
			rec.Probes = skipped(specs, diagnostic.Port25)
		default:
			if connected {
				if err := sleep(ctx, s.Config.PerHostGap); err != nil {
					rec.Probes = skipped(specs, diagnostic.FromError(err, diagnostic.SMTP))
					break
				}
			}
			prober.ALPN = nil
			prober.Timeout = s.Config.SMTPTimeout
			info := &result.SMTP{}
			o := prober.Run(ctx, probe.Target{Host: j.host, IP: rec.DNS.Probed, Port: rec.Port}, specs, probe.SMTPPreamble(s.Config.HeloName, info))
			rec.SMTP = info
			rec.Probes, rec.Certs, rec.Verify = o.Probes, o.Certs, o.Verify
		}
		out = append(out, attribute(rec, j.mail)...)
	}
	return out
}

// attribute copies one set of observations into a record per attribution.
// The copies share the observation data, which is never modified afterwards.
func attribute(rec result.Record, as []attribution) []result.Record {
	out := make([]result.Record, 0, len(as))
	for _, a := range as {
		r := rec
		r.Role, r.MailFor, r.OrgIDs = a.role, a.mailFor, a.orgIDs
		out = append(out, r)
	}
	return out
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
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

// sleep pauses for d, or returns early with an error if ctx ends.
func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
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
	return result.RunID(t)
}
