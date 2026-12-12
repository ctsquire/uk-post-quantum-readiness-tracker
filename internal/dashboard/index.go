package dashboard

import (
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
)

// The two populations have different units and denominators. A visit
// never enters a level count, even if it used a hybrid exchange.
type publicIndex struct {
	SchemaVersion int `json:"schema_version"`
	assess.BuildSource
	AssessmentSectors int        `json:"assessment_sectors"`
	WebsiteSectors    int        `json:"website_sectors"`
	Runs              []indexRow `json:"runs"`
}

type indexRow struct {
	RunID          string `json:"run_id"`
	Date           string `json:"date"`
	Organisations  int    `json:"organisations"`
	Exact          int    `json:"exact"`
	Minimum        int    `json:"minimum"`
	Unknown        int    `json:"unknown"`
	Level2OrHigher int    `json:"level_2_or_higher"`
	Collected      bool   `json:"visits_collected"`
	Sample         int    `json:"sample"`
	Visits         int    `json:"visits"`
	Hybrid         int    `json:"hybrid"`
	Other          int    `json:"other"`
	Inconclusive   int    `json:"inconclusive"`
}

func (idx publicIndex) Latest() *indexRow {
	if len(idx.Runs) == 0 {
		return nil
	}
	return &idx.Runs[len(idx.Runs)-1]
}

func nationalIndex(runs []assess.RunSummary, p page) publicIndex {
	idx := publicIndex{SchemaVersion: 1, BuildSource: p.Opt.Build, Runs: make([]indexRow, 0, len(runs))}
	for _, sector := range p.Sectors {
		switch {
		case sector.Assessed:
			idx.AssessmentSectors++
		case sector.Status != "Planned":
			idx.WebsiteSectors++
		}
	}
	for i, run := range runs {
		row := indexRow{RunID: run.RunID, Date: run.Date, Organisations: len(run.Orgs), Sample: len(p.Directory), Collected: len(run.WebsiteVisits) > 0}
		for _, o := range run.Orgs {
			if o.Level == nil {
				row.Unknown++
				continue
			}
			if o.AtLeast {
				row.Minimum++
			} else {
				row.Exact++
			}
			if *o.Level >= 2 {
				row.Level2OrHigher++
			}
		}
		for _, e := range p.Directory {
			switch e.History[i].Status {
			case "missing":
				continue
			case "unknown":
				row.Inconclusive++
			case "hybrid":
				row.Hybrid++
			case "non_hybrid":
				row.Other++
			}
			row.Visits++
		}
		idx.Runs = append(idx.Runs, row)
	}
	return idx
}
