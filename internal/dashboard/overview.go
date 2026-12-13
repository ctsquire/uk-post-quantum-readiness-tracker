package dashboard

import (
	"fmt"
	"strconv"
)

type overviewSlice struct {
	Label, Colour           string
	Count                   int
	Percent, Length, Offset float64
}

func percentage(n, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(n) * 100 / float64(total)
}

func formatCount(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// Counts include lower bounds in the lowest demonstrated band. Keep unassigned
// organisations in the denominator, separate from a measured level zero.
func (p page) Breakdown() []overviewSlice {
	c := p.Latest.Counts["all"]
	parts := []overviewSlice{
		{Label: "Level 2 or higher", Colour: "blue", Count: c[2] + c[3] + c[4]},
		{Label: "Level 1", Colour: "teal", Count: c[1]},
		{Label: "Level 0", Colour: "amber", Count: c[0]},
		{Label: "No level assigned", Colour: "unassigned", Count: c[5]},
	}
	total := p.Index.Latest().Organisations
	offset := 0.0
	for i := range parts {
		part := &parts[i]
		part.Percent = percentage(part.Count, total)
		part.Offset = -offset
		part.Length = part.Percent
		if part.Count < total {
			part.Length -= min(.65, part.Percent/10)
		}
		offset += part.Percent
	}
	return parts
}

type overviewSector struct {
	ID, Icon, Colour string
	Total, Ready     int
	Share            string
}

func (p page) Performance() []overviewSector {
	var rows []overviewSector
	for _, id := range sectorOrder {
		if id == "all" {
			continue
		}
		c := p.Latest.Counts[id]
		ready := c[2] + c[3] + c[4]
		total := c[0] + c[1] + ready + c[5]
		if total == 0 {
			continue
		}
		row := overviewSector{ID: id, Icon: "org", Total: total, Ready: ready, Share: fmt.Sprintf("%.1f", percentage(ready, total))}
		switch id {
		case "banks-and-building-societies":
			row.Icon = "bank"
		case "central-government":
			row.Colour = "violet"
		case "nhs-trusts":
			row.Icon, row.Colour = "health", "teal"
		}
		rows = append(rows, row)
	}
	return rows
}
