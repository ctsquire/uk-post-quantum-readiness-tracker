# Raw scan results

One pair of files per scan, grouped by year:

- `<run-id>.run.json`: when and where the scan ran, scanner version, settings, and whether port 25 was open.
- `<run-id>.jsonl`: one line per address checked, with everything observed.

These files are never edited by hand. The format is described in `internal/result/result.go` and [docs/METHOD.md](../../docs/METHOD.md).
