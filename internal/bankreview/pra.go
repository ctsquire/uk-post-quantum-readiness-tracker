// Package bankreview reports evidence for reviewing the curated bank list.
package bankreview

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	praHost = "www.bankofengland.co.uk"
	praPath = "/prudential-regulation/authorisations/which-firms-does-the-pra-regulate"
	praURL  = "https://" + praHost + praPath
	csvPath = "/-/media/boe/files" + praPath + "/"
)

type listKind struct {
	file, title, heading string
}

var (
	banks      = listKind{"banks", "Banks", "Banks incorporated in the UK authorised to accept deposits"}
	societies  = listKind{"building-societies", "Building Societies", "Building Societies incorporated in the UK"}
	csvLink    = regexp.MustCompile(`(?i)\bhref\s*=\s*["']([^"']+\.csv(?:\?[^"']*)?)["']`)
	frnPattern = regexp.MustCompile(`^[1-9][0-9]{5,}$`)
)

type snapshot struct {
	URL   string `json:"url"`
	AsOf  string `json:"as_of"`
	Count int    `json:"firm_count"`
	firms map[string]string
}

func officialURL(u *url.URL) bool {
	return u.Scheme == "https" && u.Host == praHost && u.User == nil
}

func latestCSV(page []byte, kind listKind, now time.Time) (*url.URL, time.Time, error) {
	base, err := url.Parse(praURL)
	if err != nil {
		return nil, time.Time{}, err
	}
	filename := regexp.MustCompile(`^([0-9]{4})/` + kind.file + `-list-([0-9]{4})\.csv$`)
	var latest *url.URL
	var month time.Time
	for _, match := range csvLink.FindAllSubmatch(page, -1) {
		u, err := base.Parse(html.UnescapeString(string(match[1])))
		if err != nil || !officialURL(u) {
			continue
		}
		m := filename.FindStringSubmatch(strings.TrimPrefix(u.Path, csvPath))
		if !strings.HasPrefix(u.Path, csvPath) || m == nil {
			continue
		}
		date, err := time.Parse("200601", m[1]+m[2][2:])
		if err != nil || date.Format("0601") != m[2] || !date.After(month) {
			continue
		}
		latest, month = u, date
	}
	current := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	if latest == nil || month.Before(current.AddDate(0, -1, 0)) || month.After(current) {
		return nil, time.Time{}, fmt.Errorf("no current or previous month PRA %s CSV on %s", kind.title, praURL)
	}
	return latest, month, nil
}

func get(ctx context.Context, client *http.Client, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", address, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch %s: HTTP %d", address, resp.StatusCode)
	}
	const limit = 4 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", address, err)
	}
	if len(body) > limit {
		return nil, fmt.Errorf("response too large: %s", address)
	}
	return body, nil
}

func parseCSV(body []byte, kind listKind, month time.Time) (snapshot, error) {
	var s snapshot
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(body, []byte{0xef, 0xbb, 0xbf})))
	reader.FieldsPerRecord = 3
	rows, err := reader.ReadAll()
	if err != nil {
		return s, err
	}
	prefix := "List of PRA-regulated " + kind.title + " as at "
	s.firms = make(map[string]string)
	var headed, inTable bool
	for _, row := range rows {
		name, frn, lei := strings.TrimSpace(row[0]), strings.TrimSpace(row[1]), strings.TrimSpace(row[2])
		if strings.HasPrefix(name, prefix) {
			asOf, err := time.Parse("2 January 2006", strings.TrimSpace(strings.TrimPrefix(name, prefix)))
			if err != nil || s.AsOf != "" || asOf.Format("2006-01") != month.Format("2006-01") {
				return snapshot{}, fmt.Errorf("unexpected publication date in %q", name)
			}
			s.AsOf = asOf.Format(time.DateOnly)
		}
		if inTable {
			if name == "" && frn == "" && lei == "" {
				break
			}
			if name == "" || !frnPattern.MatchString(frn) || s.firms[frn] != "" {
				return snapshot{}, fmt.Errorf("invalid or duplicate PRA firm row %q", row)
			}
			s.firms[frn] = name
			continue
		}
		switch {
		case name == kind.heading && frn == "" && lei == "":
			headed = true
		case headed && name == "Firm Name" && frn == "FRN" && lei == "LEI":
			inTable = true
		case headed && name != "":
			return snapshot{}, fmt.Errorf("unexpected row before PRA firm headers: %q", row)
		}
	}
	if s.AsOf == "" || len(s.firms) == 0 {
		return snapshot{}, fmt.Errorf("missing date or UK firms table for %s", kind.title)
	}
	s.Count = len(s.firms)
	return s, nil
}

func fetchSnapshot(ctx context.Context, client *http.Client, u *url.URL, kind listKind, month time.Time) (snapshot, error) {
	body, err := get(ctx, client, u.String())
	if err != nil {
		return snapshot{}, err
	}
	s, err := parseCSV(body, kind, month)
	if err != nil {
		return snapshot{}, fmt.Errorf("%s: %w", u, err)
	}
	s.URL = u.String()
	return s, nil
}
