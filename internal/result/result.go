// Package result defines the raw scan record written to data/raw.
//
// Raw records hold only what was observed on the wire: DNS answers, network
// ownership, HTTP headers, and the outcome of each TLS handshake. They never
// hold conclusions such as "uses a CDN" or "level 2". Conclusions are derived
// later by package assess, so that when the rules improve, every past scan can
// be re-assessed from the same raw data.
package result

import (
	"fmt"
	"time"
)

const runIDLayout = "2006-01-02T150405Z"

// RunID formats a start time as the UTC timestamp used in filenames and records.
func RunID(t time.Time) string {
	return t.UTC().Format(runIDLayout)
}

// ValidateRunID requires a real UTC timestamp in the canonical filename format.
func ValidateRunID(id string) error {
	t, err := time.Parse(runIDLayout, id)
	if err != nil || t.Year() < 1 || RunID(t) != id {
		return fmt.Errorf("invalid run ID %q", id)
	}
	return nil
}

// SchemaVersion is bumped whenever the raw record format changes in a way a
// reader must know about. Readers reject versions they do not understand.
//
// History:
//
//	1: first published format.
//	2: Probe.Alert added (the name of the TLS alert the server sent).
//	   Version 1 records have no Alert; assess treats anything that needs
//	   it as unknown.
//	3: optional website visits in run metadata, separate from scored records.
const SchemaVersion = 3

// MinSchemaVersion is the oldest raw format this code still reads. Older
// published runs are never rewritten, so readers keep accepting them.
const MinSchemaVersion = 1

// SchemaSupported reports whether a stored run with schema v can be read.
func SchemaSupported(v int) bool {
	return v >= MinSchemaVersion && v <= SchemaVersion
}

// Role says what an endpoint is for.
type Role string

// Endpoint roles.
const (
	RoleWebsite Role = "website" // public homepage
	RoleLogin   Role = "login"   // customer or citizen sign-in, online banking
	RoleAPI     Role = "api"     // published API endpoint
	RoleMail    Role = "mail"    // inbound mail server (MX), probed over SMTP STARTTLS
)

// Outcome is how a single handshake attempt ended.
type Outcome string

// Handshake outcomes.
const (
	// OutcomeAccepted: the handshake completed with what we offered.
	OutcomeAccepted Outcome = "accepted"
	// OutcomeRejected: the server explicitly refused (TLS alert or a
	// protocol-level refusal such as picking a version we did not offer).
	OutcomeRejected Outcome = "rejected"
	// OutcomeClosed: the server dropped the connection mid-handshake without
	// saying why. Ambiguous on its own; see assess for how it is interpreted.
	OutcomeClosed Outcome = "closed"
	// OutcomeError: we could not get an answer (DNS, connect, timeout,
	// port blocked at our end). Always treated as unknown.
	OutcomeError Outcome = "error"
	// OutcomeSkipped: the probe was not attempted (for example, mail probes
	// when port 25 is blocked where the scan runs). Always unknown.
	OutcomeSkipped Outcome = "skipped"
)

// Probe names. Each is one TLS handshake offering a specific set of options.
const (
	ProbeBaseline     = "baseline" // browser-like: TLS 1.2-1.3, hybrid PQ offered first
	ProbePQP256       = "pq_p256_mlkem768"
	ProbePQP384       = "pq_p384_mlkem1024"
	ProbePQOnly       = "pq_only"         // TLS 1.3, only X25519MLKEM768 offered
	ProbeTLS13Classic = "tls13_classical" // TLS 1.3, only classical key exchange
	ProbeTLS12FS      = "tls12_fs"        // TLS 1.2, only forward-secret (ECDHE) suites
	ProbeTLS12NoFS    = "tls12_nofs"      // TLS 1.2, only RSA key-exchange suites (no forward secrecy)
	ProbeTLS11        = "tls11"           // TLS 1.1 only, any cipher
	ProbeTLS10        = "tls10"           // TLS 1.0 only, any cipher
)

// WebsiteVisit records one verified HTTPS request to a directory link.
// A response without a reported group leaves KeyExchange empty.
type WebsiteVisit struct {
	ID          string    `json:"id"`
	URL         string    `json:"url"`
	At          time.Time `json:"at"`
	Connected   bool      `json:"connected"`
	KeyExchange string    `json:"key_exchange,omitempty"`
}

// Run describes one scan run. It is written alongside the records.
type Run struct {
	Schema         int            `json:"schema"`
	RunID          string         `json:"run_id"`
	StartedAt      time.Time      `json:"started_at"`
	FinishedAt     time.Time      `json:"finished_at"`
	ScannerVersion string         `json:"scanner_version"`
	GoVersion      string         `json:"go_version"`
	Vantage        string         `json:"vantage"`
	OrgListCommit  string         `json:"org_list_commit,omitempty"`
	Port25         Port25         `json:"port25"`
	Settings       Settings       `json:"settings"`
	Endpoints      int            `json:"endpoints"`
	WebsiteVisits  []WebsiteVisit `json:"website_visits,omitempty"`
}

// Port25 records whether outbound SMTP worked from where the scan ran.
type Port25 struct {
	Checked bool   `json:"checked"`
	Open    bool   `json:"open"`
	Target  string `json:"target,omitempty"`
	Error   string `json:"error,omitempty"`
}

// Settings records the politeness settings used, so they are published.
type Settings struct {
	Concurrency      int    `json:"concurrency"`
	PerHostGap       string `json:"per_host_gap"`
	HandshakeTimeout string `json:"handshake_timeout"`
	Retries          int    `json:"retries"`
	UserAgent        string `json:"user_agent"`
}

// Record is everything observed about one endpoint in one run.
type Record struct {
	Schema    int       `json:"schema"`
	RunID     string    `json:"run_id"`
	OrgIDs    []string  `json:"org_ids"` // more than one when a host is shared (e.g. www.gov.uk)
	Host      string    `json:"host"`
	Port      int       `json:"port"`
	Role      Role      `json:"role"`
	MailFor   string    `json:"mail_for,omitempty"` // for role=mail: the mail domain this MX serves
	StartedAt time.Time `json:"started_at"`

	DNS     DNS         `json:"dns"`
	Network *Network    `json:"network,omitempty"`
	HTTP    *HTTP       `json:"http,omitempty"`
	SMTP    *SMTP       `json:"smtp,omitempty"`
	Probes  []Probe     `json:"probes"`
	Certs   []CertInfo  `json:"certs,omitempty"`
	Verify  *CertVerify `json:"cert_verify,omitempty"`
}

// DNS holds name resolution results.
type DNS struct {
	CNAME     string   `json:"cname,omitempty"` // final canonical name, if different from host
	Addresses []string `json:"addresses,omitempty"`
	Probed    string   `json:"probed_ip,omitempty"` // the address every probe connected to
	Error     string   `json:"error,omitempty"`
}

// Network holds who announces the probed IP address on the internet.
type Network struct {
	ASN    uint32 `json:"asn,omitempty"`
	Name   string `json:"as_name,omitempty"`
	Prefix string `json:"prefix,omitempty"`
	Source string `json:"source"`
	Error  string `json:"error,omitempty"`
}

// HTTP holds the response to one ordinary GET of "/".
type HTTP struct {
	Status   int               `json:"status,omitempty"`
	Location string            `json:"location,omitempty"` // historical records only
	Headers  map[string]string `json:"headers,omitempty"`  // only headers on the allow-list in probe/http.go
	Error    string            `json:"error,omitempty"`
}

// SMTP holds what the mail server said before TLS started.
type SMTP struct {
	Banner          string `json:"banner,omitempty"`
	STARTTLSOffered bool   `json:"starttls_offered"`
	Error           string `json:"error,omitempty"`
}

// Probe is one TLS handshake attempt (after retries).
type Probe struct {
	Name        string  `json:"name"`
	Outcome     Outcome `json:"outcome"`
	Version     string  `json:"version,omitempty"`
	CipherSuite string  `json:"cipher_suite,omitempty"`
	KeyExchange string  `json:"key_exchange,omitempty"` // negotiated group, when known
	ALPN        string  `json:"alpn,omitempty"`
	// Alert is the name of the TLS alert the server sent to end the
	// handshake, as listed in the IANA "TLS Alerts" registry (for example
	// "protocol_version" or "handshake_failure"). Empty when the server sent
	// no alert, and in records older than schema 2. It is an observation
	// only: what an alert means for a given probe is decided in assess.
	Alert      string `json:"alert,omitempty"`
	Error      string `json:"error,omitempty"`
	Attempts   int    `json:"attempts"`
	DurationMS int64  `json:"duration_ms"`
}

// CertInfo describes one certificate the server sent, leaf first.
type CertInfo struct {
	Position           int       `json:"position"`
	Subject            string    `json:"subject"`
	Issuer             string    `json:"issuer"`
	KeyAlgorithm       string    `json:"key_algorithm"` // RSA, ECDSA, Ed25519, ML-DSA-65, ... or "unknown"
	KeyBits            int       `json:"key_bits,omitempty"`
	Curve              string    `json:"curve,omitempty"`
	SPKIOID            string    `json:"spki_oid"`
	SignatureAlgorithm string    `json:"signature_algorithm"`
	PostQuantum        bool      `json:"post_quantum"`
	NotBefore          time.Time `json:"not_before"`
	NotAfter           time.Time `json:"not_after"`
	SHA256             string    `json:"sha256"`
}

// CertVerify is whether the chain validates for the host name.
type CertVerify struct {
	Valid bool   `json:"valid"`
	Error string `json:"error,omitempty"`
}

// ProbeByName returns the named probe, or nil.
func (r *Record) ProbeByName(name string) *Probe {
	for i := range r.Probes {
		if r.Probes[i].Name == name {
			return &r.Probes[i]
		}
	}
	return nil
}
