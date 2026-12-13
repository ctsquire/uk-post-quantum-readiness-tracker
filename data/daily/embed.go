// Package daily checks reviewed affiliations against the eligible sector lists.
package daily

import (
	"bufio"
	"compress/gzip"
	"embed"
	"fmt"
	"io"
	"maps"
)

//go:embed *.txt *.txt.gz
var lists embed.FS

// CheckMembers verifies exact membership keys. Scan each requested roster
// once, keeping only the requested keys in memory, even for large sectors.
func CheckMembers(sector string, ids map[string]bool) error {
	f, err := lists.Open(sector + ".txt")
	compressed := err != nil
	if compressed {
		f, err = lists.Open(sector + ".txt.gz")
		if err != nil {
			return err
		}
	}
	defer func() { _ = f.Close() }()
	var input io.Reader = f
	if compressed {
		r, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		defer func() { _ = r.Close() }()
		input = r
	}
	ids = maps.Clone(ids)
	s := bufio.NewScanner(input)
	for s.Scan() {
		delete(ids, s.Text())
	}
	if err := s.Err(); err != nil {
		return err
	}
	for id := range ids {
		return fmt.Errorf("unknown member %q in sector %q", id, sector)
	}
	return nil
}
