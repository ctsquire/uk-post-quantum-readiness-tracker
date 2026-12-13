package dashboard

import (
	"fmt"
	"time"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
)

// The chart is a short preview. The table retains every run, including
// separate scans on the same day.
func (s sectorProfile) Recent() []sectorRun {
	return s.History[max(0, len(s.History)-12):]
}

func (r sectorRun) ShortDate() string {
	d, err := time.Parse(time.DateOnly, r.Date)
	if err != nil {
		return r.Date
	}
	return d.Format("2 Jan")
}

func (s scanKey) ScanLabel() string {
	start, err := time.Parse("2006-01-02T150405Z", s.RunID)
	if err != nil {
		return s.RunID
	}
	return start.Format("2 Jan 2006, 15:04:05 UTC")
}

func (r sectorRun) LevelTwo() int {
	return r.Counts[2] + r.Counts[3] + r.Counts[4]
}

func (r sectorRun) Unassigned() int {
	return r.Counts[assess.LevelUnknown]
}

func (r sectorRun) Share(n int) string {
	if r.Bar.Total == 0 {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", 100*float64(n)/float64(r.Bar.Total))
}
