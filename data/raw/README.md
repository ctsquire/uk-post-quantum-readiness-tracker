# Raw scan results

Published scans are **not** stored here. They live on the [`scan-results` branch](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/tree/scan-results/data/raw), which only the Daily scan workflow writes to. This folder is where `pqtracker scan` writes when you run it yourself.

Layout (the same on both branches), one pair of files per scan, grouped by year:

- `<run-id>.run.json`: when and where the scan ran, scanner version, settings, and whether port 25 was open.
- `<run-id>.jsonl.gz`: gzip-compressed JSON Lines, one line per address checked. Older published runs use uncompressed `<run-id>.jsonl`; they remain in place. Both formats are read by the tracker.

These files are never edited by hand. The format is described in `internal/result/result.go` and [docs/METHOD.md](../../docs/METHOD.md).
