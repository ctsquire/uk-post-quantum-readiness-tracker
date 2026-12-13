// Package research aggregates saved evidence independently of readiness levels.
package research

import (
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
)

// MethodVersion identifies the definitions and denominators in docs/RESEARCH.md.
const (
	MethodVersion = "1"
	HTTPS         = "HTTPS"
	SMTP          = "SMTP"
)

// Report is the common source for the page and downloads.
type Report struct {
	MethodVersion string             `json:"method_version"`
	Build         assess.BuildSource `json:"build"`
	Runs          []Run              `json:"runs"`
}

// Run summarises one observation window, including its scan provenance.
type Run struct {
	RunID      string    `json:"run_id"`
	Date       string    `json:"date"`
	FinishedAt time.Time `json:"finished_at,omitzero"`
	assess.ScanSource
	Comparison       Comparison `json:"comparison"`
	BothWebsiteHosts int        `json:"both_website_hosts"`
	Sectors          []Sector   `json:"sectors"`
	Services         []Service  `json:"services"`
	PreviousRunID    string     `json:"previous_run_id,omitempty"`
	Changes          []Change   `json:"changes"`
}

// Comparison counts organisations. The four paired outcomes are disjoint.
// BothAllMail is a subset of Both, and Mail excludes unlisted services.
type Comparison struct {
	Total        int    `json:"total"`
	Paired       int    `json:"paired"`
	Both         int    `json:"both"`
	WebsiteOnly  int    `json:"website_only"`
	MailOnly     int    `json:"mail_only"`
	Neither      int    `json:"neither"`
	NoMail       int    `json:"no_mail"`
	Inconclusive int    `json:"inconclusive"`
	BothAllMail  int    `json:"both_all_mail"`
	Website      Counts `json:"website"`
	Mail         Counts `json:"mail"`
}

// Counts keeps inconclusive observations separate from confirmed negatives.
type Counts struct {
	Yes     int `json:"yes"`
	No      int `json:"no"`
	Unknown int `json:"unknown"`
}

// Sector groups assessed organisations by their current register sector.
type Sector struct {
	ID         string     `json:"id"`
	Comparison Comparison `json:"comparison"`
}

// Service counts distinct observed hostnames within one protocol. TopOne
// and TopThree are counts out of Hosts.Yes. HHI uses only Attributed.
type Service struct {
	Protocol             string      `json:"protocol"`
	Hosts                Counts      `json:"hosts"`
	Shared               int         `json:"shared"`
	PositiveCDN          int         `json:"positive_cdn"`
	PositiveHosted       int         `json:"positive_hosted"`
	PositiveOwn          int         `json:"positive_own"`
	PositiveUnattributed int         `json:"positive_unattributed"`
	Providers            []Provider  `json:"providers"`
	Attributed           int         `json:"attributed"`
	TopOne               int         `json:"top_one"`
	TopThree             int         `json:"top_three"`
	HHI                  *float64    `json:"hhi"`
	WithoutLeader        Counts      `json:"without_leader"`
	Algorithms           []Algorithm `json:"algorithms"`
	BaselineUnknown      int         `json:"baseline_unknown"`
	BaselineOther        int         `json:"baseline_other"`
}

// Provider describes one inferred service. PositiveOrgs can overlap across providers.
type Provider struct {
	Name         string `json:"name"`
	Hosts        Counts `json:"hosts"`
	PositiveOrgs int    `json:"positive_orgs"`
}

// Algorithm distinguishes targeted tests from ordinary client negotiation.
type Algorithm struct {
	Group      string `json:"group"`
	Targeted   Counts `json:"targeted"`
	Negotiated int    `json:"negotiated"`
}

// Change counts organisation and host links between consecutive runs.
// GainHosts and LossHosts count the corresponding distinct hostnames.
type Change struct {
	Protocol         string `json:"protocol"`
	Matched          int    `json:"matched"`
	Gains            int    `json:"gains"`
	Losses           int    `json:"losses"`
	StableYes        int    `json:"stable_yes"`
	StableNo         int    `json:"stable_no"`
	ProviderSwitches int    `json:"provider_switches"`
	Entered          int    `json:"entered"`
	Left             int    `json:"left"`
	Inconclusive     int    `json:"inconclusive"`
	GainHosts        int    `json:"gain_hosts"`
	LossHosts        int    `json:"loss_hosts"`
}
