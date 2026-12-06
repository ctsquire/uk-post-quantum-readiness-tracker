package bankreview

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
)

func TestRepositoryTransferWatch(t *testing.T) {
	if _, err := loadNotices(filepath.Join("..", "..", "data", "bank-transfer-watch.json")); err != nil {
		t.Fatal(err)
	}
}

func TestLatestCSV(t *testing.T) {
	page := []byte(`
		<a href="` + csvPath + `2027/building-societies-list-2701.csv">List of PRA-regulated Building Societies - January 2027</a>
		<a href='https://` + praHost + csvPath + `2026/renamed-publication.csv?x=1&amp;y=2'>List of PRA-regulated Banks - December 2026<span> (CSV 0.1MB)</span></a>
		<a href="` + csvPath + `2026/banks-list-2611.csv">List of PRA-regulated Banks - November 2026</a>
	`)
	now := date("2027-01-03")
	u, month, err := latestCSV(page, banks, now)
	if err != nil || month.Format("2006-01") != "2026-12" || !strings.HasSuffix(u.String(), "renamed-publication.csv?x=1&y=2") {
		t.Fatalf("latest banks = %v, %v, %v", u, month, err)
	}
	if _, _, err := latestCSV(page, banks, date("2027-02-01")); err == nil {
		t.Fatal("accepted stale publication")
	}
	for _, attributes := range []string{
		"",
		`href='https://elsewhere.example` + csvPath + `latest.csv'`,
		`href='` + csvPath + `latest.pdf'`,
		`href='/unrelated/latest.csv'`,
	} {
		newer := "<a " + attributes + ">List of PRA-regulated Banks - January 2027</a>"
		if _, _, err := latestCSV(append([]byte(newer), page...), banks, now); err == nil {
			t.Errorf("fell back to an archive for current link with attributes %q", attributes)
		}
	}
}

func TestPRAUKBankTable(t *testing.T) {
	input := "BANK OF ENGLAND (PRA),,\r\n" +
		"List of PRA-regulated Banks as at  01 December 2026,,\r\n" +
		"Banks incorporated in the UK authorised to accept deposits,,\r\n" +
		",,\r\nFirm Name,FRN,LEI\r\n\"Example, Bank PLC\",121885,ABC\r\n" +
		",,\r\n,,\r\nBanks incorporated outside the UK authorised to accept deposits through a branch in the UK,,\r\nFirm Name,FRN,Head Office LEI\r\n" +
		"\"Foreign Bank\nLondon branch\",1004742,ABC\r\n"
	now := date("2026-12-06")
	bankList, err := parseCSV([]byte(input), banks, date("2026-12-01"), now)
	if err != nil || bankList.AsOf != "2026-12-01" || bankList.Count != 1 || bankList.firms["121885"] != "Example, Bank PLC" {
		t.Fatalf("bank list = %+v, %v", bankList, err)
	}
	for _, tc := range []struct {
		name, csv string
		kind      listKind
		month     time.Time
	}{
		{"swapped publication", input, societies, date("2026-12-01")},
		{"wrong month", input, banks, date("2027-01-01")},
		{"duplicate", strings.Replace(input, "ABC\r\n,,", "ABC\r\nDuplicate,121885,ABC\r\n,,", 1), banks, date("2026-12-01")},
		{"invalid FRN", strings.Replace(input, "121885", "???", 1), banks, date("2026-12-01")},
		{"UK firm after separator", strings.Replace(input, "ABC\r\n,,", "ABC\r\n,,\r\nSecond Bank,234567,DEF\r\n,,", 1), banks, date("2026-12-01")},
		{"future day in current month", strings.Replace(input, "01 December", "07 December", 1), banks, date("2026-12-01")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseCSV([]byte(tc.csv), tc.kind, tc.month, now); err == nil {
				t.Fatal("accepted an invalid PRA list")
			}
		})
	}
}

func TestPRASocietyTableEnd(t *testing.T) {
	day := date("2026-12-06")
	input := "List of PRA-regulated Building Societies as at 06 December 2026,,\n" +
		"Building Societies incorporated in the UK,,\nFirm Name,FRN,LEI\n" +
		"Example Society,123456,ABC\n,,\n,,\n"
	s, err := parseCSV([]byte(input), societies, day, day)
	if err != nil || s.Count != 1 {
		t.Fatalf("same-day publication with trailing separators: %+v, %v", s, err)
	}
	if _, err := parseCSV([]byte(input+"Second Society,234567,DEF\n"), societies, day, day); err == nil {
		t.Fatal("accepted an interrupted society table")
	}
}

func TestCompareKeepsTransferWatchSeparateFromFRNChanges(t *testing.T) {
	tracked := []orgs.Organisation{
		{ID: "source", Name: "Source Bank p.l.c.", Sector: orgs.SectorBanks, Register: orgs.Register{Identifier: "FRN 123456"}},
		{ID: "receiver", Name: "Receiving Society (Example brand)", Sector: orgs.SectorBanks, Register: orgs.Register{Identifier: "FRN 234567"}},
		{ID: "different", Name: "Example Bank (UK) Limited", Sector: orgs.SectorBanks, Register: orgs.Register{Identifier: "FRN 345678"}},
		{ID: "absent", Name: "Absent bank", Sector: orgs.SectorBanks, Register: orgs.Register{Identifier: "FRN 456789"},
			Endpoints: []orgs.Endpoint{{Host: "bank.example.test", Source: "https://example.test/login"}}},
	}
	bankList := snapshot{firms: map[string]string{"123456": "SOURCE BANK PUBLIC LIMITED COMPANY", "345678": "Example Bank Limited", "999999": "Out of scope"}}
	societyList := snapshot{firms: map[string]string{"234567": "Receiving Society", "567890": "New society"}}
	notices := []notice{{
		Title: "Announced transfer", Issue: "https://example.test/issue", ReviewOn: "2027-01-01",
		FRNs: []string{"123456", "234567"}, Sources: []string{"https://example.test/notice"},
	}}
	before, err := compare(tracked, bankList, societyList, notices, date("2026-12-31"))
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Absent) != 1 || before.Absent[0].FRN != "456789" || len(before.Absent[0].Endpoints) != 1 {
		t.Fatalf("absences lost firm or host evidence: %+v", before.Absent)
	}
	if len(before.DifferentNames) != 1 || before.DifferentNames[0].FRN != "345678" || before.DifferentNames[0].PRAName != "Example Bank Limited" {
		t.Fatalf("name checks = %+v", before.DifferentNames)
	}
	if len(before.UntrackedSocieties) != 1 || before.UntrackedSocieties[0].FRN != "567890" {
		t.Fatalf("untracked societies = %+v", before.UntrackedSocieties)
	}
	if len(before.Notices) != 1 || before.Notices[0].State != "scheduled" {
		t.Fatalf("premature review: %+v", before.Notices)
	}
	due, err := compare(tracked, bankList, societyList, notices, date("2027-01-01"))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(due.Notices)
	if err != nil || !strings.Contains(string(encoded), `"review_state":"review_due"`) || !strings.Contains(string(encoded), `"https://example.test/notice"`) {
		t.Fatalf("due notice lost status or evidence: %s (%v)", encoded, err)
	}
}

func date(day string) time.Time {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		panic(err)
	}
	return t
}
