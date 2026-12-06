# Dashboard rebuild benchmark

The benchmark uses 365 daily copies of one full saved run to isolate the cost of growing history at a fixed inventory. It measures the offline dashboard build from raw files through the completed website.

## Inputs

- Build and inventory revision `64812c9c76fef42bd5aa0cf5b1174d48f01d4659`. The register has 384 organisations (151 banks and building societies, 34 central government bodies and 199 NHS trusts) and 569 listed endpoint entries.
- Raw results revision `8297ec1cb791676d8e366b17997f0f412e964fed`, run `2026-12-05T132543Z`. This was the larger of the two available runs and had outbound mail checks enabled. Its 386 endpoint records per day comprise 257 website, 65 login and 64 mail records.
- Each fixture covers consecutive dates starting 5 December 2026. The generator changes run IDs and scan timestamps, preserving the observed data, including certificate dates. It stores each copy as gzip-compressed JSON Lines alongside its run metadata. The fixture exercises the full decode, assessment, export and rendering paths. A year of changing inventories and endpoint results could have a different cost.

| Daily runs | Records | Stored input bytes | Decoded input bytes |
|---:|---:|---:|---:|
| 1 | 386 | 100,787 | 1,022,916 |
| 30 | 11,580 | 3,023,746 | 30,687,480 |
| 365 | 140,890 | 36,792,452 | 373,364,340 |

Input byte counts include run metadata. Gzip sizes can vary with Python and zlib versions.

## Results

Measured on 6 December 2026 on Windows x64 (10.0.26300), local NTFS storage, an AMD Ryzen 7 5800X (8 cores, 16 logical processors) and 34.3 GB of RAM. The command used Go 1.26.11 with `GOMAXPROCS=4` and the default Go garbage collector settings. Each attempt started a new process and wrote a fresh output directory. The operating system's file cache was left in its normal state.

The table uses a timing-only pass measured with a monotonic clock around process start and exit. A separate pass used Windows' process memory API to record peak working set. The memory-instrumented pass ran on the same host and showed higher wall times as the shared host slowed during some repeats. Both passes excluded compilation, fixture creation, checkout, artifact packaging and upload.

| Daily runs | Timing pass (s) | Memory pass wall time (s) | Peak working set, three repeats (MiB) | Output bytes |
|---:|---|---|---|---:|
| 1 | 0.548, 0.328, 0.354 | 2.351, 4.360, 7.434 | 18.6, 18.0, 18.5 | 4,027,173 |
| 30 | 2.280, 2.249, 2.283 | 8.936, 106.791, 76.693 | 129.0, 102.5, 103.7 | 33,189,544 |
| 365 | 55.131, 54.817, 59.173 | 258.624, 80.113, 39.757 | 1,310.9, 1,074.6, 1,074.4 | 370,065,209 |

The two annual output trees checked byte for byte matched across all 754 files. Each annual build emitted 365 per-run exports and 384 organisation pages. The history contained 365 unique, ordered run IDs and every row accounted for all 384 organisations.

## Decision

Keep the current build. The Pages build job uses a public `ubuntu-24.04` runner with 4 vCPUs and 16 GB RAM. The GitHub-hosted job limit is six hours. The annual process peak used about 8.6% of that memory budget, leaving about 14.6 GB before other processes. The slowest annual build across both passes took 259 seconds, leaving about 5 hours 56 minutes of the job limit before other steps. The Windows working set and elapsed time provide a sizing comparison. An Ubuntu run using the recipe below would give a direct runner measurement. [Runner specifications](https://docs.github.com/en/actions/reference/runners/github-hosted-runners) · [Job limits](https://docs.github.com/en/actions/reference/limits)

Rerun the baseline when decoded history roughly doubles from 373 MB or when rebuild resource usage becomes material to the Pages job. If memory becomes a constraint, first assess one raw run at a time in chronological order so older decoded records can be collected. If retained summaries still dominate, write each per-run export during assessment, keep the full latest summary, and retain the fields used by the two historical views. Compare the per-run JSON, latest CSV and JSON, organisation histories and dashboard counts on identical inputs before landing either change.

## Reproduce

From a full clone, use a fresh scratch directory and build from the measured revision. Fetch the raw branch once before going offline so that Git has the pinned seed. The script needs Python 3 and reads the seed directly from Git. Run these commands in a Bash shell with Go 1.26 installed.

```sh
git fetch origin scan-results
git worktree add --detach ../pqtracker-rebuild-baseline 64812c9c76fef42bd5aa0cf5b1174d48f01d4659
cd ../pqtracker-rebuild-baseline
scratch=$(mktemp -d)
python3 - "$scratch/raw" <<'PY'
import gzip
import json
import subprocess
from collections import Counter
from datetime import date, timedelta
from pathlib import Path
import sys

source = "8297ec1cb791676d8e366b17997f0f412e964fed"
seed = "2026-12-05T132543Z"
prefix = f"{source}:data/raw/2026/{seed}"

def blob(suffix):
    return subprocess.check_output(["git", "show", prefix + suffix])

metadata = blob(".run.json")
records = blob(".jsonl")
rows = [json.loads(line) for line in records.splitlines()]
assert all(row["run_id"] == seed and row["started_at"].startswith(seed[:10])
           for row in rows)
run = json.loads(metadata)
assert all(run[key].startswith(seed[:10]) for key in ("started_at", "finished_at"))

root = Path(sys.argv[1])
root.mkdir(parents=True)
for count in (1, 30, 365):
    stored = decoded = 0
    for offset in range(count):
        day = date.fromisoformat(seed[:10]) + timedelta(days=offset)
        run_id = day.isoformat() + seed[10:]
        meta = metadata.replace(seed.encode(), run_id.encode()).replace(
            f'"{seed[:10]}T'.encode(), f'"{day}T'.encode())
        raw = records.replace(seed.encode(), run_id.encode()).replace(
            f'"started_at":"{seed[:10]}T'.encode(), f'"started_at":"{day}T'.encode())
        compressed = gzip.compress(raw, compresslevel=6, mtime=0)
        base = root / str(count) / str(day.year) / run_id
        base.parent.mkdir(parents=True, exist_ok=True)
        base.with_suffix(".run.json").write_bytes(meta)
        base.with_suffix(".jsonl.gz").write_bytes(compressed)
        stored += len(meta) + len(compressed)
        decoded += len(meta) + len(raw)
    print(count, count * len(rows), stored, decoded)

print("Seed records by role:", dict(Counter(row["role"] for row in rows)))
PY
GOTOOLCHAIN=local GOPROXY=off go build -o "$scratch/pqtracker" ./cmd/pqtracker
```

On Linux, GNU `time` measures the build process's wall time and peak resident set size (the largest amount of its memory held in RAM). Use a fresh output directory for each repeat. On Windows, run the same binary and arguments, using a monotonic clock and `GetProcessMemoryInfo` to record `PeakWorkingSetSize` on the child process.

```sh
export GOMAXPROCS=4
for count in 1 30 365; do
  for repeat in 1 2 3; do
    /usr/bin/time -f 'wall_s=%e peak_rss_KiB=%M' \
      "$scratch/pqtracker" build -raw "$scratch/raw/$count" -out "$scratch/site-$count-$repeat"
  done
done
```

## Memory retained during the build

- [`scan.ReadAll`](../internal/scan/store.go) sorts the metadata paths and decodes one raw file at a time into a slice of records. It appends each slice to the returned runs, so every run's decoded records are reachable by the time it returns. The gzip reader and line scanner are local to each file. Compression reduces stored bytes, while the decoded records still hold strings, slices and nested observations.
- [`cmdBuild`](../cmd/pqtracker/main.go) iterates those stored runs and accumulates a full `RunSummary` per run. While assessing, the raw records and the growing set of summaries overlap. Full raw slices are unnecessary once assessment finishes. Some values, such as host names, are carried into assessed endpoints as strings. When memory becomes eligible for collection and when the runtime returns it to the OS can affect the process peak.
- [`dashboard.Build`](../internal/dashboard/dashboard.go) uses full summaries for per-run JSON and the latest summary for the landing page, latest JSON and CSV. The index history bars, history table and history JSON use each run's date, ID and all-organisation level counts. Organisation histories additionally use the run's vantage and each organisation's level, reasons and assessed endpoint details. The renderer gathers these histories by organisation before writing pages, copying organisation structs whose slices still share the assessed endpoint data.
