// Build a sector chart with visible counts on both kinds of level-2 segment.
package main

import (
	"log"
	"os"

	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/assess"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/dashboard"
	"github.com/ctsquire/uk-post-quantum-readiness-tracker/internal/orgs"
)

func main() {
	run := assess.RunSummary{
		RunID:         "2026-12-01T030000Z",
		Counts:        map[string][6]int{orgs.SectorBanks: {2: 20}, "all": {2: 20}},
		AtLeastCounts: map[string][5]int{orgs.SectorBanks: {2: 8}, "all": {2: 8}},
	}
	if err := dashboard.Build(os.Args[1], []assess.RunSummary{run}, dashboard.Options{}); err != nil {
		log.Fatal(err)
	}
}
