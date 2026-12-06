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
	title, heading string
}

var (
	banks      = listKind{"Banks", "Banks incorporated in the UK authorised to accept deposits"}
	societies  = listKind{"Building Societies", "Building Societies incorporated in the UK"}
	anchor     = regexp.MustCompile(`(?is)<a\b([^>]*)>(.*?)</a\s*>`)
	href       = regexp.MustCompile(`(?i)\shref\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	htmlTag    = regexp.MustCompile(`<[^>]*>`)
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
	// Rank advertised publications before resolving the winning link. An unusable
	// current link must not turn an archived publication into the latest one.
	prefix := "List of PRA-regulated " + kind.title + " - "
	var attributes []byte
	var month time.Time
	for _, match := range anchor.FindAllSubmatch(page, -1) {
		label := html.UnescapeString(htmlTag.ReplaceAllString(string(match[2]), " "))
		label = strings.Join(strings.Fields(label), " ")
		suffix, ok := strings.CutPrefix(label, prefix)
		if !ok {
			continue
		}
		period, _, _ := strings.Cut(suffix, "(")
		date, err := time.Parse("January 2006", strings.TrimSpace(period))
		if err != nil {
			return nil, time.Time{}, fmt.Errorf("unexpected PRA publication label %q", label)
		}
		if date.After(month) {
			attributes, month = match[1], date
		}
	}
	current := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	if month.Before(current.AddDate(0, -1, 0)) || month.After(current) {
		return nil, time.Time{}, fmt.Errorf("no current or previous month PRA %s CSV on %s", kind.title, praURL)
	}
	link := href.FindSubmatch(attributes)
	if link == nil {
		return nil, time.Time{}, fmt.Errorf("missing PRA %s CSV link for %s", kind.title, month.Format("January 2006"))
	}
	latest, err := base.Parse(html.UnescapeString(string(link[1]) + string(link[2])))
	if err != nil || !officialURL(latest) || !strings.HasPrefix(latest.Path, csvPath) || !strings.HasSuffix(strings.ToLower(latest.Path), ".csv") {
		return nil, time.Time{}, fmt.Errorf("invalid PRA %s CSV link for %s", kind.title, month.Format("January 2006"))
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

func parseCSV(body []byte, kind listKind, month, now time.Time) (snapshot, error) {
	var s snapshot
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(body, []byte{0xef, 0xbb, 0xbf})))
	reader.FieldsPerRecord = 3
	rows, err := reader.ReadAll()
	if err != nil {
		return s, err
	}
	prefix := "List of PRA-regulated " + kind.title + " as at "
	s.firms = make(map[string]string)
	var headed, inTable, separator bool
	for _, row := range rows {
		name, frn, lei := strings.TrimSpace(row[0]), strings.TrimSpace(row[1]), strings.TrimSpace(row[2])
		if strings.HasPrefix(name, prefix) {
			asOf, err := time.Parse("2 January 2006", strings.TrimSpace(strings.TrimPrefix(name, prefix)))
			if err != nil || s.AsOf != "" || asOf.Format("2006-01") != month.Format("2006-01") {
				return snapshot{}, fmt.Errorf("unexpected publication date in %q", name)
			}
			if asOf.After(now) {
				return snapshot{}, fmt.Errorf("PRA publication date %s is after review day %s", asOf.Format(time.DateOnly), now.UTC().Format(time.DateOnly))
			}
			s.AsOf = asOf.Format(time.DateOnly)
		}
		if inTable {
			if name == "" && frn == "" && lei == "" {
				separator = true
				continue
			}
			if separator {
				if kind == banks && name == "Banks incorporated outside the UK authorised to accept deposits through a branch in the UK" && frn == "" && lei == "" {
					break
				}
				return snapshot{}, fmt.Errorf("unexpected row after separator in PRA %s table: %q", kind.title, row)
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

func fetchSnapshot(ctx context.Context, client *http.Client, u *url.URL, kind listKind, month, now time.Time) (snapshot, error) {
	body, err := get(ctx, client, u.String())
	if err != nil {
		return snapshot{}, err
	}
	s, err := parseCSV(body, kind, month, now)
	if err != nil {
		return snapshot{}, fmt.Errorf("%s: %w", u, err)
	}
	s.URL = u.String()
	return s, nil
}
