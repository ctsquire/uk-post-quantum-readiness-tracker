package orgs

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// MailAuthorisation ties a reviewed relationship to one authorised service
// for an inclusive range of dates. It contains no collection address.
type MailAuthorisation struct {
	OrgID             string
	RegisterID        string
	EvidenceSHA256    string
	ServiceID         string
	MailForSHA256     string
	ValidFrom         string
	ValidUntil        string
	AuthoritySource   string
	AttributionSource string
}

// Covers requires authority for the entire observation window in UTC.
func (a MailAuthorisation) Covers(start, finish time.Time) bool {
	return !finish.Before(start) && a.ValidFrom <= start.UTC().Format(time.DateOnly) && a.ValidUntil >= finish.UTC().Format(time.DateOnly)
}

// MailEvidenceDigest binds the entire reviewed record, independent of the
// whitespace and field order in the register file.
func MailEvidenceDigest(r MailEvidence) string {
	data, err := json.Marshal(r)
	if err != nil {
		panic(err) // MailEvidence contains only strings.
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

const mailAuthorisationHeader = "org_id,register_id,evidence_sha256,service_id,mail_for_sha256,valid_from,valid_until,authority_source,attribution_source"

var mailDigestRE = regexp.MustCompile(`^[0-9a-f]{64}$`)

// LoadMailAuthorisations validates the supplementary approval file against
// the original, unfiltered register. Older registers grant no authorisations.
func LoadMailAuthorisations(dir string, list []Organisation, evidence []MailEvidence) ([]MailAuthorisation, error) {
	filename := filepath.Join(dir, "evidence", "mail-authorisations.csv")
	data, err := os.ReadFile(filename) //nolint:gosec // same local directory as LoadDir
	if errors.Is(err, os.ErrNotExist) {
		return []MailAuthorisation{}, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filename, err)
	}
	if !utf8.Valid(data) || len(rows) == 0 || !slices.Equal(rows[0], strings.Split(mailAuthorisationHeader, ",")) {
		return nil, fmt.Errorf("%s: expected UTF-8 CSV with header %s", filename, mailAuthorisationHeader)
	}
	reviews := make(map[string]MailEvidence, len(evidence))
	for _, r := range evidence {
		if _, exists := reviews[r.OrgID]; exists {
			return nil, fmt.Errorf("%s: ambiguous evidence for %s", filename, r.OrgID)
		}
		reviews[r.OrgID] = r
	}
	index := ByID(list)
	today := time.Now().UTC()
	byService := make(map[string]string)
	byDigest := make(map[string]string)
	national := make(map[string]string)
	approvals := make([]MailAuthorisation, 0, len(rows)-1)
	for i, row := range rows[1:] {
		// The CSV reader checks each row against the header width.
		for _, field := range row {
			if field == "" || strings.TrimSpace(field) != field || strings.ContainsFunc(field, unicode.IsControl) {
				return nil, fmt.Errorf("%s: row %d: fields must be non-empty, trimmed and single-line", filename, i+2)
			}
		}
		a := MailAuthorisation{
			OrgID: row[0], RegisterID: row[1], EvidenceSHA256: row[2], ServiceID: row[3], MailForSHA256: row[4],
			ValidFrom: row[5], ValidUntil: row[6], AuthoritySource: row[7], AttributionSource: row[8],
		}
		if i > 0 && a.OrgID <= approvals[i-1].OrgID {
			return nil, fmt.Errorf("%s: duplicate or unsorted org_id %q", filename, a.OrgID)
		}
		r := reviews[a.OrgID]
		if err := a.validate(index, r, today); err != nil {
			return nil, fmt.Errorf("%s: row %d (%s): %w", filename, i+2, a.OrgID, err)
		}
		if prior := byService[a.ServiceID]; prior != "" && prior != a.MailForSHA256 {
			return nil, fmt.Errorf("%s: conflicting mail digests for service %s", filename, a.ServiceID)
		}
		if prior := byDigest[a.MailForSHA256]; prior != "" && prior != a.ServiceID {
			return nil, fmt.Errorf("%s: multiple service IDs for the same mail digest", filename)
		}
		byService[a.ServiceID] = a.MailForSHA256
		byDigest[a.MailForSHA256] = a.ServiceID
		if r.Category == "shared_national" {
			name := strings.ToLower(r.Service)
			if prior := national[name]; prior != "" && prior != a.ServiceID {
				return nil, fmt.Errorf("%s: multiple service IDs for %s", filename, r.Service)
			}
			national[name] = a.ServiceID
		}
		approvals = append(approvals, a)
	}
	return approvals, nil
}

func (a MailAuthorisation) validate(index map[string]Organisation, r MailEvidence, today time.Time) error {
	if r.OrgID != a.OrgID || r.Confidence != "documented" {
		return fmt.Errorf("documented contact evidence required")
	}
	if err := r.validate(index, today); err != nil {
		return err
	}
	// Respect the exclusion even if a caller passed a filtered inventory.
	if len(referenceOnly[a.OrgID][result.RoleMail]) != 0 {
		return fmt.Errorf("organisation has a reference-only mail exclusion")
	}
	if index[a.OrgID].Register.Identifier != a.RegisterID {
		return fmt.Errorf("register_id must match the organisation's register identifier")
	}
	if MailEvidenceDigest(r) != a.EvidenceSHA256 {
		return fmt.Errorf("evidence_sha256 does not match the reviewed record")
	}
	if !idRe.MatchString(a.ServiceID) || !mailDigestRE.MatchString(a.MailForSHA256) {
		return fmt.Errorf("expected a lowercase service ID and a lowercase SHA-256 mail digest")
	}
	from, startErr := time.Parse(time.DateOnly, a.ValidFrom)
	until, endErr := time.Parse(time.DateOnly, a.ValidUntil)
	if startErr != nil || endErr != nil || a.ValidFrom < r.Reviewed || until.Before(from) {
		return fmt.Errorf("expected YYYY-MM-DD dates with reviewed <= valid_from <= valid_until")
	}
	// Ignore fragments and tracking parameters when checking source independence.
	seen := make(map[string]bool)
	for _, source := range []string{r.Source, r.IdentitySource, a.AuthoritySource, a.AttributionSource} {
		if source == "" { // Optional identity citation.
			continue
		}
		if !publicCitation(source) {
			return fmt.Errorf("authority and attribution require public HTTPS links")
		}
		u, _ := url.Parse(source) // publicCitation has already parsed the link.
		key := strings.ToLower(u.Hostname()) + path.Clean("/"+u.Path)
		if seen[key] {
			return fmt.Errorf("contact, authority and attribution require separate sources")
		}
		seen[key] = true
	}
	return nil
}
