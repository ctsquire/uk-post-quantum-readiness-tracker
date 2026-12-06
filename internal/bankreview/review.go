package bankreview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
)

const fcaRegister = "https://register.fca.org.uk/"

type firm struct {
	FRN  string `json:"frn"`
	Name string `json:"name"`
}

type check struct {
	firm
	ID        string          `json:"tracker_id"`
	PRAName   string          `json:"pra_name,omitempty"`
	Endpoints []orgs.Endpoint `json:"endpoints"`
}

type notice struct {
	Title    string   `json:"title"`
	Issue    string   `json:"issue"`
	ReviewOn string   `json:"review_on"`
	FRNs     []string `json:"frns"`
	Sources  []string `json:"sources"`
}

type noticeReview struct {
	notice
	State string `json:"review_state"`
}

// Report records what the PRA listed and which entries need human review.
type Report struct {
	CheckedOn          string         `json:"checked_on"`
	PRAIndex           string         `json:"pra_index"`
	FCARegister        string         `json:"fca_register"`
	Banks              snapshot       `json:"banks"`
	BuildingSocieties  snapshot       `json:"building_societies"`
	Absent             []check        `json:"tracked_frns_absent_from_uk_lists"`
	DifferentNames     []check        `json:"tracked_name_differences"`
	UntrackedSocieties []firm         `json:"untracked_building_societies"`
	Notices            []noticeReview `json:"transfer_and_ownership_watch"`
	ReviewGuidance     string         `json:"review_guidance"`
}

var trackerFRN = regexp.MustCompile(`^FRN ([1-9][0-9]{5,})$`)

// Run compares the latest PRA lists with the tracker and reads the notice watch.
// A failed source check returns an error instead of a partial report.
func Run(ctx context.Context, orgDir, noticePath string, now time.Time) (Report, error) {
	now = now.UTC()
	list, err := orgs.LoadDir(orgDir)
	if err != nil {
		return Report{}, err
	}
	notices, err := loadNotices(noticePath)
	if err != nil {
		return Report{}, err
	}
	client := &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !officialURL(req.URL) {
			return fmt.Errorf("unexpected PRA redirect to %s", req.URL)
		}
		return nil
	}}
	page, err := get(ctx, client, praURL)
	if err != nil {
		return Report{}, err
	}
	bankURL, bankMonth, err := latestCSV(page, banks, now)
	if err != nil {
		return Report{}, err
	}
	societyURL, societyMonth, err := latestCSV(page, societies, now)
	if err != nil {
		return Report{}, err
	}
	if !bankMonth.Equal(societyMonth) {
		return Report{}, fmt.Errorf("PRA lists cover different months: %s and %s", bankURL, societyURL)
	}
	bankList, err := fetchSnapshot(ctx, client, bankURL, banks, bankMonth, now)
	if err != nil {
		return Report{}, err
	}
	societyList, err := fetchSnapshot(ctx, client, societyURL, societies, societyMonth, now)
	if err != nil {
		return Report{}, err
	}
	// Reject implausibly short publications before reporting widespread absences.
	if bankList.Count < 100 || societyList.Count < 25 {
		return Report{}, fmt.Errorf("incomplete PRA lists: %d UK banks and %d building societies", bankList.Count, societyList.Count)
	}
	return compare(list, bankList, societyList, notices, now)
}

func loadNotices(path string) ([]notice, error) {
	file, err := os.Open(path) //nolint:gosec // local path supplied by the command
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	var notices []notice
	dec := json.NewDecoder(file)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&notices); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := dec.Decode(new(json.RawMessage)); !errors.Is(err, io.EOF) || notices == nil {
		return nil, fmt.Errorf("%s: expected one array of notices", path)
	}
	for _, n := range notices {
		if _, err := time.Parse(time.DateOnly, n.ReviewOn); err != nil {
			return nil, fmt.Errorf("%s: invalid review date for %q", path, n.Title)
		}
		if strings.TrimSpace(n.Title) == "" || len(n.FRNs) == 0 || len(n.Sources) == 0 {
			return nil, fmt.Errorf("%s: notice requires a title, FRNs and sources", path)
		}
		for _, frn := range n.FRNs {
			if !frnPattern.MatchString(frn) {
				return nil, fmt.Errorf("%s: invalid FRN %q", path, frn)
			}
		}
		for _, address := range append([]string{n.Issue}, n.Sources...) {
			u, err := url.Parse(address)
			if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
				return nil, fmt.Errorf("%s: expected HTTPS URL for %q", path, address)
			}
		}
	}
	return notices, nil
}

func compare(list []orgs.Organisation, bankList, societyList snapshot, notices []notice, now time.Time) (Report, error) {
	day := now.Format(time.DateOnly)
	r := Report{
		CheckedOn: day, PRAIndex: praURL, FCARegister: fcaRegister,
		Banks: bankList, BuildingSocieties: societyList,
		Absent: []check{}, DifferentNames: []check{}, UntrackedSocieties: []firm{}, Notices: []noticeReview{},
		ReviewGuidance: "Check firm permissions on the FCA Register. For transfers, verify completion and scope in official notices, then verify each affected endpoint with public evidence. These snapshots do not establish ownership or detect all transfers.",
	}
	for frn := range bankList.firms {
		if societyList.firms[frn] != "" {
			return Report{}, fmt.Errorf("PRA FRN %s occurs in both UK lists", frn)
		}
	}
	tracked := make(map[string]bool)
	for _, o := range list {
		if o.Sector != orgs.SectorBanks {
			continue
		}
		m := trackerFRN.FindStringSubmatch(o.Register.Identifier)
		if m == nil || tracked[m[1]] {
			return Report{}, fmt.Errorf("%s: invalid or duplicate bank register identifier %q", o.ID, o.Register.Identifier)
		}
		frn := m[1]
		tracked[frn] = true
		praName := bankList.firms[frn] + societyList.firms[frn]
		c := check{firm: firm{FRN: frn, Name: o.Name}, ID: o.ID, PRAName: praName, Endpoints: o.Endpoints}
		switch {
		case praName == "":
			r.Absent = append(r.Absent, c)
		case !sameName(o.Name, praName):
			r.DifferentNames = append(r.DifferentNames, c)
		}
	}
	for frn, name := range societyList.firms {
		if !tracked[frn] {
			r.UntrackedSocieties = append(r.UntrackedSocieties, firm{FRN: frn, Name: name})
		}
	}
	for _, n := range notices {
		state := "scheduled"
		if day >= n.ReviewOn {
			state = "review_due"
		}
		r.Notices = append(r.Notices, noticeReview{notice: n, State: state})
	}
	sort.Slice(r.Absent, func(i, j int) bool { return r.Absent[i].ID < r.Absent[j].ID })
	sort.Slice(r.DifferentNames, func(i, j int) bool { return r.DifferentNames[i].ID < r.DifferentNames[j].ID })
	sort.Slice(r.UntrackedSocieties, func(i, j int) bool { return r.UntrackedSocieties[i].FRN < r.UntrackedSocieties[j].FRN })
	return r, nil
}

func sameName(trackerName, praName string) bool {
	want := nameKey(praName)
	if nameKey(trackerName) == want {
		return true
	}
	// The tracker appends some trading names in parentheses after the legal name.
	i := strings.LastIndex(trackerName, " (")
	return i >= 0 && strings.HasSuffix(trackerName, ")") && nameKey(trackerName[:i]) == want
}

func nameKey(name string) string {
	key := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, name)
	if stem, ok := strings.CutSuffix(key, "publiclimitedcompany"); ok {
		return stem + "plc"
	}
	if stem, ok := strings.CutSuffix(key, "ltd"); ok {
		return stem + "limited"
	}
	return key
}
