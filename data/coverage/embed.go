// Package registers contains dated administrative evidence only.
// It must never be used as the scanner's service inventory.
package registers

import "embed"

// Files is the register snapshot at the dashboard release.
//
//go:embed *.json
var Files embed.FS
