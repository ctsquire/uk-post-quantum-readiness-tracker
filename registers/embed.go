// Package registers holds dated sector screening results, independent of the collection list.
package registers

import "embed"

// Snapshots includes only the compact, reviewed summaries.
//
//go:embed */manifest.json
var Snapshots embed.FS

// TradingReviews contains all company filings reviewed for this source population.
//
//go:embed commodity-trading/reviews.json
var TradingReviews []byte
