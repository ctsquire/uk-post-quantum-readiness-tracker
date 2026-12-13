# How to read UK coverage

Open [UK coverage and gaps](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/coverage.html) and filter by sector and jurisdiction. The report uses the register snapshots embedded in the dashboard release. Drop-downs do not change denominators. The JSON includes the release, register and raw history revisions when provided. The latest observations can predate a register update.

## Counts

Each entry in data/coverage.json represents one source population. The field complete describes whether its **denominator** is known. A bounded list can have pending organisations, unknown outcomes or a review overdue by more than 90 days. The coverage page gives a review deadline 90 days after the snapshot date. For open samples and unresolved sources, eligible is null and a percentage is unavailable.

- Included equals assessed plus website. Eligible equals included plus pending when the denominator is verified. Exclusions have a separate count.
- Assessment coverage is assessed divided by included when included is positive. Exact, minimum and unknown describe assessment results for the latest run only.
- Recorded counts visits with a matching identity and exact URL. Conclusive counts visits with an observed exchange. An absent visit does not imply a failed connection. See [daily evidence](daily-proof.md).
- An entity can be licensed in more than one jurisdiction. In particular, a supplier appears on both electricity lists. Do not add register counts across populations. The release verifies that each tracker ID in its snapshot has exactly one assigned entry.
- [Matched history](matched.md) uses each original register and a fixed group across dates. Services and scoring rules can still change.

## Administrative evidence

Read the [bank decisions](bank-source-gaps.md), [public health and government lists](coverage-health.md), [principal councils](coverage-councils.md), [council review](council-assessment-review.md), [insurers and suppliers](coverage-regulated.md) and [operating licences](coverage-airlines.md). These counts refer to the assessment directory. Its transport and energy cohorts omit water, non-air transport and the wider energy industry. The other eight sectors retain two deliberately selected companies each. Their fixed company numbers, original source revision and outstanding gaps are in [samples.json](../data/coverage/samples.json). These are examples with no claim of representativeness. Monthly comparisons cover [approved administrative sources](coverage-review.md). Reassess the samples separately when the pilot list changes.

The [sector registers](../registers/README.md) cover broader candidate populations across all 15 sectors, including water and additional transport modes. Each review records its own unit, scope and unresolved cases. The [monthly comparison](register-changes.md) checks changes in reviewed counts and flags older sources. A register decision does not enrol a website or change an assessment.

## Reproduce the report

Use a checkout containing the original register commits. Build the dashboard normally, then run these checks with the same raw and site paths as the build.

    python3 -B scripts/check_coverage.py site
    python3 -B -m scripts.matched data/raw site

Serve the generated site over HTTP to view matched trends. The dated lists work offline. When replaying with a newer inventory, pass its data directory to the coverage check with `--inventory ../inventory/data`. Every released assessment must keep its ID, sector and register identifier. The check lists additions separately and verifies the latest results against the selected inventory. Additions do not change frozen denominators. See [daily matches](daily-membership.md) for records awaiting a list update. Updating only the administrative files never changes the set of sites visited.
