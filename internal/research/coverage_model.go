package research

import (
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
)

// CoverageReport keeps current register evidence separate from historical measurements.
type CoverageReport struct {
	SchemaVersion int                 `json:"schema_version"`
	MethodVersion string              `json:"method_version"`
	Build         assess.BuildSource  `json:"build"`
	Target        int                 `json:"target"`
	StretchTarget int                 `json:"stretch_target"`
	Expanded      []ExpandedRun       `json:"expanded"`
	Register      RegisterSummary     `json:"register"`
	Evidence      []orgs.MailEvidence `json:"evidence"`
	Runs          []CoverageRun       `json:"runs"`
}

// RegisterSummary partitions the assessed register by email evidence and scope.
type RegisterSummary struct {
	Total         int          `json:"total"`
	InScope       int          `json:"in_scope"`
	ReferenceOnly int          `json:"reference_only"`
	Missing       int          `json:"missing"`
	Unverified    int          `json:"unverified"`
	Documented    int          `json:"documented"`
	OldestReview  string       `json:"oldest_review,omitempty"`
	NewestReview  string       `json:"newest_review,omitempty"`
	Services      []ServiceUse `json:"services"`
}

// ServiceUse counts documented relationships independently of hosts.
type ServiceUse struct {
	Service       string `json:"service"`
	Category      string `json:"category"`
	Organisations int    `json:"organisations"`
}

// CoverageRun describes a single scan under the current research rules.
type CoverageRun struct {
	RunID          string       `json:"run_id"`
	Date           string       `json:"date"`
	Comparison     Comparison   `json:"comparison"`
	Sectors        []Sector     `json:"sectors"`
	Causes         Causes       `json:"causes"`
	Gaps           Gaps         `json:"gaps"`
	Infrastructure []Dependency `json:"infrastructure"`
}

// Gaps partitions the inconclusive group. Missing records and partial
// negatives describe overlapping subsets of those comparisons.
type Gaps struct {
	WebsiteOnly      int `json:"website_only_unknown"`
	MailOnly         int `json:"mail_only_unknown"`
	Both             int `json:"both_unknown"`
	MissingRecords   int `json:"missing_records"`
	PartialNegatives int `json:"partial_negatives"`
}

// Dependency counts observed hostnames, which can share infrastructure.
type Dependency struct {
	Protocol            string `json:"protocol"`
	Hosts               Counts `json:"hosts"`
	SharedHosts         int    `json:"shared_hosts"`
	SharedOrganisations int    `json:"shared_organisations"`
	LargestHost         int    `json:"largest_host"`
	ControlledHosts     *int   `json:"controlled_hosts"`
}
