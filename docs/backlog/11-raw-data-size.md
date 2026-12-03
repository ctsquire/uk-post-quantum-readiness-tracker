# Keep the repository small as daily raw results pile up
labels: task, infrastructure

## Goal
Daily scans keep every raw result without the repository becoming slow to clone.

## Context
- Each daily run writes `data/raw/<year>/<run-id>.jsonl`. At about 300 organisations and roughly 1,000 addresses (including mail servers), expect a few MB of JSON per day, so around 1 GB a year uncompressed.
- Options: store runs gzip-compressed (`.jsonl.gz`; JSON compresses about tenfold), and teach `scan.Write` and `scan.ReadAll` to read both forms; or keep the latest year in the repository and move older years to release assets, still linked from the README.
- Raw data must never be edited or dropped silently. Every published number has to stay traceable.

## Done when
- [ ] The size of the first week of real daily runs is measured and recorded here.
- [ ] A storage approach is chosen and implemented, with tests that old and new files both read back identically.
- [ ] `data/raw/README.md` and `docs/METHOD.md` explain where every run lives.
