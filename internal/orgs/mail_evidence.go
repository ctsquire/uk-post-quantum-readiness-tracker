package orgs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/result"
)

// MailEvidence describes a public contact relationship. It supplies no
// measurement address and makes no assertion about control of encryption.
type MailEvidence struct {
	OrgID          string `json:"org_id"`
	RegisterID     string `json:"register_id,omitempty"`
	IdentitySource string `json:"identity_source,omitempty"`
	Category       string `json:"category"`
	Source         string `json:"source"`
	Reviewed       string `json:"reviewed"`
	Confidence     string `json:"confidence"`
	Service        string `json:"service,omitempty"`
	Relationship   string `json:"relationship"`
}

// LoadMailEvidence reads supplementary reviews from the same register checkout
// as list. Older checkouts and custom inventories may omit the file entirely.
func LoadMailEvidence(dir string, list []Organisation) ([]MailEvidence, error) {
	path := filepath.Join(dir, "evidence", "mail.json")
	data, err := os.ReadFile(path) //nolint:gosec // same local directory as LoadDir
	if errors.Is(err, os.ErrNotExist) {
		return []MailEvidence{}, nil
	}
	if err != nil {
		return nil, err
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if rows == nil {
		return nil, fmt.Errorf("%s: expected an array of mail reviews", path)
	}
	index := ByID(list)
	today := time.Now().UTC()
	reviews := make([]MailEvidence, len(rows))
	for i, row := range rows {
		r, err := decodeMailReview(row)
		if err != nil {
			return nil, fmt.Errorf("%s: row %d: %w", path, i+1, err)
		}
		if i > 0 && r.OrgID <= reviews[i-1].OrgID {
			return nil, fmt.Errorf("%s: duplicate or unsorted org_id %q", path, r.OrgID)
		}
		if err := r.validate(index, today); err != nil {
			return nil, fmt.Errorf("%s: row %d (%s): %w", path, i+1, r.OrgID, err)
		}
		reviews[i] = r
	}
	return reviews, nil
}

// Decode the flat object one key at a time so a second source, identity or
// confidence cannot silently replace the first, even with different casing.
func decodeMailReview(row json.RawMessage) (MailEvidence, error) {
	var r MailEvidence
	fields := map[string]*string{
		"register_id": &r.RegisterID, "identity_source": &r.IdentitySource,
		"org_id": &r.OrgID, "category": &r.Category, "source": &r.Source,
		"reviewed": &r.Reviewed, "confidence": &r.Confidence,
		"service": &r.Service, "relationship": &r.Relationship,
	}
	d := json.NewDecoder(bytes.NewReader(row))
	if start, err := d.Token(); err != nil || start != json.Delim('{') {
		return r, fmt.Errorf("expected a mail review object")
	}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return r, err
		}
		name, ok := key.(string)
		if !ok || fields[name] == nil {
			return r, fmt.Errorf("unknown or duplicate field %q", name)
		}
		value, err := d.Token()
		s, ok := value.(string)
		if err != nil || !ok || strings.TrimSpace(s) != s || strings.ContainsFunc(s, unicode.IsControl) {
			return r, fmt.Errorf("%s must be a trimmed single-line string", name)
		}
		*fields[name] = s
		delete(fields, name)
	}
	return r, nil
}

func publicCitation(s string) bool {
	return result.WebsiteHostname(s) != "" && !strings.ContainsFunc(s, unicode.IsSpace) && !strings.Contains(s, "@")
}

func (r MailEvidence) validate(index map[string]Organisation, today time.Time) error {
	o, ok := index[r.OrgID]
	if !ok || !idRe.MatchString(r.OrgID) {
		return fmt.Errorf("unknown or invalid org_id")
	}
	// Check the original register, before Inventory separates exclusions.
	if len(o.MailDomains) != 0 {
		return fmt.Errorf("organisation already has listed or reference-only mail")
	}
	// A bank may change its trading name or transfer accounts. Keep the
	// review attached to the legal entity recorded when it was checked.
	if (o.Sector == SectorBanks && r.RegisterID == "") || (r.RegisterID != "" && r.RegisterID != o.Register.Identifier) {
		return fmt.Errorf("register_id must match the reviewed organisation's register identifier")
	}
	if r.IdentitySource != "" && (r.IdentitySource == r.Source || !publicCitation(r.IdentitySource)) {
		return fmt.Errorf("identity_source must be a separate public HTTPS link")
	}
	if !publicCitation(r.Source) {
		return fmt.Errorf("source must be a public HTTPS link")
	}
	if date, err := time.Parse(time.DateOnly, r.Reviewed); err != nil || date.Year() < 1 || date.After(today) {
		return fmt.Errorf("reviewed must be YYYY-MM-DD no later than today (UTC)")
	}
	if r.Relationship == "" || strings.Contains(r.Relationship, "@") || strings.Contains(r.Service, "@") {
		return fmt.Errorf("explain the relationship without publishing email addresses")
	}
	confidence := "documented"
	switch r.Category {
	case "shared_national", "commercial", "group":
		if r.Service == "" {
			return fmt.Errorf("%s requires a service name", r.Category)
		}
	case "organisation_specific", "published_contact":
		if r.Service != "" {
			return fmt.Errorf("%s cannot attribute a named service", r.Category)
		}
	case "unverified":
		confidence = "indirect"
	default:
		return fmt.Errorf("unknown mail category %q", r.Category)
	}
	if r.Confidence != confidence {
		return fmt.Errorf("%s requires %s confidence", r.Category, confidence)
	}
	return nil
}
