// Command pqtracker scans, assesses and publishes the UK post-quantum
// readiness tracker.
//
//	pqtracker validate   check the organisation list
//	pqtracker validate-run <path.run.json>   read back one raw run before append
//	pqtracker scan       probe in-scope endpoints and store raw results
//	pqtracker build      assess all stored runs and build the website
//	pqtracker port25     check whether outbound port 25 works here
//	pqtracker discover   suggest login/API hosts from a homepage, for review
//	pqtracker import     compare curated lists with official sources, for review
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/bankreview"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/dashboard"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/netinfo"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/nhsimport"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/probe"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/scan"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const (
	repoURL   = "https://github.com/ctsquire/uk-post-quantum-readiness-tracker"
	userAgent = "Mozilla/5.0 (compatible; uk-post-quantum-readiness-tracker/%s; +" + repoURL + ")"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: pqtracker <validate|validate-run|scan|build|port25|discover|import> [flags]")
	}
	switch args[0] {
	case "import":
		return cmdImport(ctx, args[1:], stdout)
	case "validate":
		return cmdValidate(args[1:], stdout)
	case "validate-run":
		if len(args) != 2 {
			return errors.New("usage: pqtracker validate-run <path.run.json>")
		}
		return scan.ValidateRun(args[1])
	case "scan":
		return cmdScan(ctx, args[1:], stdout, stderr)
	case "build":
		return cmdBuild(args[1:], stdout)
	case "port25":
		return cmdPort25(ctx, args[1:], stdout)
	case "discover":
		return cmdDiscover(ctx, args[1:], stdout)
	case "version":
		_, err := fmt.Fprintln(stdout, version)
		return err
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func cmdValidate(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	dir := fs.String("orgs", "data/organisations", "directory of organisation files")
	if err := fs.Parse(args); err != nil {
		return err
	}
	list, err := orgs.LoadDir(*dir)
	if err != nil {
		return err
	}
	evidence, err := orgs.LoadMailEvidence(*dir, list)
	if err != nil {
		return err
	}
	if _, err := orgs.LoadMailAuthorisations(*dir, list, evidence); err != nil {
		return err
	}
	counts := map[string]int{}
	web, mail, references := 0, 0, 0
	for _, o := range list {
		counts[o.Sector]++
		inventory, refs := o.Inventory()
		web += len(inventory.Endpoints)
		mail += len(inventory.MailDomains)
		references += len(refs)
	}
	_, err = fmt.Fprintf(stdout, "ok: %d organisations (%v), %d web endpoints and %d mail domains in scope, %d reference-only entries\n",
		len(list), counts, web, mail, references)
	return err
}

func cmdScan(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	dir := fs.String("orgs", "data/organisations", "directory of organisation files")
	out := fs.String("out", "data/raw", "directory for raw results")
	only := fs.String("only", "", "scan just this organisation id (for testing)")
	conc := fs.Int("concurrency", 8, "hosts probed at once")
	gap := fs.Duration("gap", time.Second, "pause between connections to the same host")
	timeout := fs.Duration("timeout", 10*time.Second, "per-handshake timeout")
	smtpTimeout := fs.Duration("smtp-timeout", 45*time.Second, "per-attempt timeout for mail servers (some delay their greeting)")
	retries := fs.Int("retries", 1, "extra attempts after an error")
	skipMail := fs.Bool("skip-mail", false, "do not probe mail servers (results recorded as skipped/unknown)")
	helo := fs.String("helo", "pqtracker.invalid", "name sent to mail servers in EHLO")
	p25 := fs.String("port25-target", "gmail-smtp-in.l.google.com:25", "mail server used to test whether port 25 is open here")
	vantage := fs.String("vantage", envOr("PQTRACKER_VANTAGE", "unspecified"), "where this scan runs, published with results")
	commit := fs.String("org-commit", os.Getenv("GITHUB_SHA"), "commit of the organisation list")
	dry := fs.Bool("dry-run", false, "print results instead of writing them")
	if err := fs.Parse(args); err != nil {
		return err
	}
	list, err := orgs.LoadDir(*dir)
	if err != nil {
		return err
	}
	if *only != "" {
		o, ok := orgs.ByID(list)[*only]
		if !ok {
			return fmt.Errorf("no organisation %q", *only)
		}
		list = []orgs.Organisation{o}
	}
	s := &scan.Scanner{
		Config: scan.Config{
			Concurrency: *conc, PerHostGap: *gap, HandshakeTimeout: *timeout, SMTPTimeout: *smtpTimeout,
			Retries: *retries, UserAgent: fmt.Sprintf(userAgent, version), HeloName: *helo,
			SkipMail: *skipMail, Port25Target: *p25, MaxMXPerDomain: 5,
			Vantage: *vantage, ScannerVersion: version, OrgListCommit: *commit,
		},
		Dialer:   &net.Dialer{},
		Resolver: net.DefaultResolver,
	}
	start := time.Now()
	runMeta, records := s.Run(ctx, list, scan.RunID(start))
	if includeDailyWebsites(*only, *dry) {
		visits, err := dashboard.DailyWebsites()
		if err != nil {
			return err
		}
		visitWebsites(ctx, websiteClient(), s.Config.UserAgent, visits)
		runMeta.WebsiteVisits = visits
		runMeta.FinishedAt = time.Now().UTC()
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("scan interrupted, nothing written: %w", err)
	}
	if *dry {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(records)
	}
	base, err := scan.Write(*out, runMeta, records)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stderr, "wrote %d records to %s.jsonl.gz in %s (port 25 open: %v)\n",
		len(records), base, time.Since(start).Round(time.Second), runMeta.Port25.Open)
	return err
}

func cmdBuild(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	dir := fs.String("orgs", "data/organisations", "directory of organisation files")
	raw := fs.String("raw", "data/raw", "directory of raw results")
	out := fs.String("out", "site", "output directory for the website")
	buildCommit := fs.String("build-commit", "", "commit of the scoring and dashboard code")
	orgCommit := fs.String("org-commit", "", "commit of the organisation list used for assessment")
	rawCommit := fs.String("raw-commit", "", "commit of the raw history")
	if err := fs.Parse(args); err != nil {
		return err
	}
	list, err := orgs.LoadDir(*dir)
	if err != nil {
		return err
	}
	evidence, err := orgs.LoadMailEvidence(*dir, list)
	if err != nil {
		return err
	}
	authorisations, err := orgs.LoadMailAuthorisations(*dir, list, evidence)
	if err != nil {
		return err
	}
	runs, err := scan.ReadAll(*raw)
	if err != nil {
		return err
	}
	sums := make([]assess.RunSummary, 0, len(runs))
	records := make(map[string][]result.Record, len(runs))
	for _, r := range runs {
		if err := validateSupplementaryRun(r, authorisations); err != nil {
			return err
		}
		sums = append(sums, assess.Summarise(list, r.Run, r.Records))
		records[r.Run.RunID] = r.Records
	}
	opt := dashboard.Options{
		Records:            records,
		Register:           list,
		MailEvidence:       evidence,
		MailAuthorisations: authorisations,
		RepoURL:            repoURL,
		Build: assess.BuildSource{
			Release: version, BuildCommit: *buildCommit, OrgListCommit: *orgCommit, RawCommit: *rawCommit,
		},
	}
	if err := dashboard.Build(*out, sums, opt); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "built %s from %d runs\n", *out, len(runs))
	return err
}

// Missing routes can turn a partial negative into a false pair. Check the
// exact stored window on eligible runs, leaving legacy runs unaffected.
func validateSupplementaryRun(r scan.StoredRun, approvals []orgs.MailAuthorisation) error {
	for _, a := range approvals {
		if !a.Covers(r.Run.StartedAt, r.Run.FinishedAt) {
			continue
		}
		if result.RunID(r.Run.StartedAt) != r.Run.RunID || len(r.Records) != r.Run.Endpoints {
			return fmt.Errorf("run %s: inconsistent start time or record count", r.Run.RunID)
		}
		for _, record := range r.Records {
			if record.StartedAt.Before(r.Run.StartedAt) || record.StartedAt.After(r.Run.FinishedAt) {
				return fmt.Errorf("run %s: record outside observation window", r.Run.RunID)
			}
		}
		break
	}
	return nil
}

func cmdPort25(ctx context.Context, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("port25", flag.ContinueOnError)
	target := fs.String("target", "gmail-smtp-in.l.google.com:25", "mail server to try")
	if err := fs.Parse(args); err != nil {
		return err
	}
	res := probe.Port25Open(ctx, &net.Dialer{}, *target, 15*time.Second)
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(res); err != nil {
		return err
	}
	if !res.Open {
		return errors.New("port 25 is not usable from here")
	}
	return nil
}

func cmdDiscover(ctx context.Context, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("discover", flag.ContinueOnError)
	host := fs.String("host", "", "website host to read, e.g. www.example.co.uk")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *host == "" {
		return errors.New("-host is required")
	}
	dns := netinfo.Resolve(ctx, net.DefaultResolver, *host)
	if dns.Probed == "" {
		return fmt.Errorf("resolve %s: %s", *host, dns.Error)
	}
	f := &probe.HTTPFetcher{Dialer: &net.Dialer{}, Timeout: 15 * time.Second,
		UserAgent: fmt.Sprintf(userAgent, version), MaxBody: 2 << 20}
	h, page := f.Fetch(ctx, *host, dns.Probed, 443)
	if h.Error != "" {
		return errors.New(h.Error)
	}
	if h.Status >= 300 && h.Status < 400 {
		if page.RedirectHost == "" || strings.EqualFold(page.RedirectHost, *host) {
			_, err := fmt.Fprintf(stdout, "%s returned HTTP %d without a different HTTP destination host\n", *host, h.Status)
			return err
		}
		_, err := fmt.Fprintf(stdout, "%s redirects to %s; run discover on that host instead\n", *host, page.RedirectHost)
		return err
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(probe.FindCandidates(page.Body, "https://"+*host+"/"))
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func cmdImport(ctx context.Context, args []string, stdout io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: pqtracker import <nhs|banks>")
	}
	var report any
	var err error
	switch args[0] {
	case "nhs":
		report, err = nhsimport.Run(ctx, &http.Client{Timeout: 30 * time.Second}, "data/organisations/nhs-trusts.json", time.Now(), 100*time.Millisecond)
	case "banks":
		report, err = bankreview.Run(ctx, "data/organisations", "data/bank-transfer-watch.json", time.Now().UTC())
	default:
		return errors.New("usage: pqtracker import <nhs|banks>")
	}
	if err != nil {
		return err
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}
