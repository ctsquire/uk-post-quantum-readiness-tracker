package dashboard

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
)

// Only the renderer imports this file. Its URLs are evidence links.
//
//go:embed directory.json
var directoryJSON []byte

type company struct {
	Sector  string
	Group   string
	Company string
	Number  string
	Source  string
	Checked string
}

type sectorOption struct {
	orgs.Sector
	Status string
}

var companyNumber = regexp.MustCompile(`^([A-Z]{2}|[0-9]{2})[0-9]{6}$`)

func directory(data []byte) ([]company, []sectorOption, error) {
	var entries []company
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&entries); err != nil {
		return nil, nil, fmt.Errorf("company directory: %w", err)
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) || len(entries) == 0 {
		return nil, nil, fmt.Errorf("expected a single non-empty directory array")
	}

	status := map[string]string{}
	for _, s := range orgs.Sectors() {
		status[s.ID] = "Planned"
		if s.Assessed {
			status[s.ID] = "Measured"
		}
	}
	seen := map[string]bool{}
	for _, c := range entries {
		u, err := url.Parse(c.Source)
		_, dateErr := time.Parse("2006-01-02", c.Checked)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || dateErr != nil ||
			strings.TrimSpace(c.Group) == "" || strings.TrimSpace(c.Company) == "" || !companyNumber.MatchString(c.Number) ||
			seen[c.Number] || status[c.Sector] == "" || status[c.Sector] == "Measured" {
			return nil, nil, fmt.Errorf("invalid or duplicate directory entry %q in sector %q", c.Number, c.Sector)
		}
		seen[c.Number] = true
		status[c.Sector] = "Directory only"
	}
	var options []sectorOption
	for _, s := range orgs.Sectors() {
		options = append(options, sectorOption{s, status[s.ID]})
	}
	return entries, options, nil
}
