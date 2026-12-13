# Technology register

The [12 December 2026 snapshot](manifest.json) contains **369,613 distinct
company numbers** with a selected activity. Two match the Technology website
directory. The number of technology providers operating in the UK is unknown.
This review changes no websites, collection targets or assessments.

## Population and decisions

Companies House publishes the [Free Company Data Product](https://download.companieshouse.gov.uk/en_output.html)
for live registrations across the UK. The date is the file label and retrieval
date. The publisher describes the contents as compiled through the preceding
month end. All seven parts contributed 5,696,130 records. The manifest records
each download URL, SHA-256 digest and row count. One split previous-name field
in part 1 required joining a continuation after column 52. It falls beyond the
four activity fields.

We screen for exact five-digit [Standard Industrial Classification (SIC) codes](https://resources.companieshouse.gov.uk/sic/)
in **any** of the four slots, before testing company status. This captures
software production and operation of computing services, including possible
cloud providers. The counts below include every status and overlap.

| Activity | Code | Distinct companies |
| --- | --- | ---: |
| Computer game publishing | 58210 | 5,717 |
| Other software publishing | 58290 | 23,271 |
| Leisure software development | 62011 | 11,732 |
| Business and domestic software development | 62012 | 131,569 |
| IT consultancy | 62020 | 176,784 |
| Computer facilities management | 62030 | 7,119 |
| Other IT services | 62090 | 100,036 |
| Data processing and hosting | 63110 | 24,870 |

A company counts once per code and once overall. **40,835** match only in
slots 2–4 and **80,477** declare several selected codes. For each candidate,
apply the first applicable rule.

| Decision | Count | Rule |
| --- | ---: | --- |
| Unresolved | 255 | Status missing, or Active with a conflicting non-trading (74990) or dormant (99999) declaration. All 255 have conflicts. |
| Excluded | 28,682 | A recorded status other than exactly Active, including 24,160 proposed for strike-off. This is a conservative eligibility rule. |
| Included | 2 | Active, no conflict and represented by the same number in the Technology directory. |
| Pending | 340,674 | Remaining active candidates require review of actual activity and representation. |

The [directory at the baseline revision](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/blob/3e83b15e1676b82aa5cea77f8e8cb093c46e3fba/internal/dashboard/directory.json)
identifies Sage (UK) Ltd (`ch-01045967`, 58290 and 62020) and Softcat plc
(`ch-02174990`, 62090). These are website entries. No observation or result
follows from the match. Keep leading zeros and prefixes, and never transfer a
parent's or affiliate's evidence. The manifest stores the directory matches
and hashes the sorted Technology IDs joined by LF without a trailing newline.
A future unmatched directory ID appears as `null` if absent from the source or
`outside` if present without a selected code. Neither expands the frame.

## Overlaps and gaps

* 117,632 candidates also declare a code outside this selection. Computer
  manufacture (26200, 397 overlaps) and telecoms (61100, 61200, 61300 or
  61900, 3,696 overlaps) alone describe equipment or connectivity. Resale,
  repair and web portals (63120) alone also fall outside the screen. Keep
  mixed activities, including consultancies, retailers and financial firms.
  Cross-sector totals can count the same company more than once.
* Hosting can include routine processing. Cloud software, managed facilities
  and outsourced services can use several codes. No code establishes cloud
  provision, principal activity, current trading or customer location.
* Across the whole source, 232,236 rows have no numeric SIC and 15,983 have
  only legacy four-digit codes. We make no conversion or name-based inference.
  Missing, outdated or generic declarations can hide relevant companies.
* Registration gives no complete geographic footprint. Providers selling into
  the UK without a registration here, sole traders, unregistered partnerships
  and in-house public or academic teams can be absent. Individual legal
  entities can serve multiple regions or belong to one corporate group.

## Reproduce or compare

Use Python 3.11+ from the repository root. Keep all dated multipart ZIPs in
`work/ch` and retain an archive locally because the publisher rotates downloads.
Use the same checkout as the manifest to reproduce historical directory IDs.

```sh
python -B -m unittest discover -s registers/technology -v
python -B registers/technology/refresh.py work/ch 2026-12-12 work/tech-dec
```

For a later release substitute its file date for `YYYY-MM-DD` and use a new
output folder.

```sh
python -B registers/technology/refresh.py work/ch YYYY-MM-DD work/tech-next --previous work/tech-dec
```

* The local `candidates.csv` contains sorted stable IDs, decision, status and
  four ordered codes. A blank means no numeric code in that slot. The script
  checks the entire generated manifest against the committed one for the
  same date. Missing parts, malformed records or repeated company numbers
  stop the refresh. Only use outputs with a completed `manifest.json`.
* The comparison checks the previous extract hash, frame and count.
  `changes.csv` shows old and new values for added, removed or changed IDs.
  Leaving the frame does not establish dissolution. Slot reordering counts
  as a change. `comparison.json` records both dates, hashes, unchanged totals
  and any missing months. December is the baseline. Without a previous
  extract, changes remain unknown.
* Check the publisher monthly. The CLI flags historical months. If a new
  release is missing or fails validation, keep the last verified date and
  mark the update unavailable. Review changes, counts and directory links
  before replacing the compact manifest and updating this note. Keep the
  ZIPs and generated CSVs out of Git.
