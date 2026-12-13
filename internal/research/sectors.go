package research

import (
	"maps"
	"slices"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
)

// Group the entire assessed register before selecting pairs. A sector with
// no conclusive pairs still has a denominator and reasons for exclusion.
func sectors(orgs []assess.Org) []Sector {
	byID := make(map[string][]assess.Org)
	for _, org := range orgs {
		byID[org.Sector] = append(byID[org.Sector], org)
	}
	rows := make([]Sector, 0, len(byID))
	for _, id := range slices.Sorted(maps.Keys(byID)) {
		rows = append(rows, Sector{ID: id, Comparison: compare(byID[id])})
	}
	return rows
}
