# UK principal councils

On 13 December 2026 we matched **382 serving councils** to official area codes.
All 444 decisions agree with the [12 December review](../../data/coverage/councils.json).
The [crosswalk](councils.csv) lists each candidate once. The [manifest](manifest.json)
gives the source URLs, fingerprints and retrieval date.

| National list | Candidates | Included (website only) | Pending | Excluded | Unresolved |
| --- | ---: | ---: | ---: | ---: | ---: |
| Planning Data, England | 379 | 36 | 281 | 62 | 0 |
| mygov.scot, Scotland | 32 | 0 | 32 | 0 | 0 |
| Welsh Government council tax contacts | 22 | 0 | 22 | 0 | 0 |
| nidirect, Northern Ireland | 11 | 0 | 11 | 0 | 0 |
| UK | 444 | 36 | 346 | 62 | 0 |

Included means represented in the existing [website directory](../../internal/dashboard/directory.json).
The remaining eligible councils await a separate service review. No council has a full
assessment. The register adds no collection targets and says nothing about readiness.
The four lists cover principal councils only. Parish, town and community councils are outside
this frame. Only the English source includes historical and regional records.

## Counting and matching

* England retains each Planning Data entity number as `planning:<number>`. We apply
  [the existing review rules](../../scripts/review_councils.py) from the start date
  up to but excluding the end date, with blank bounds open. We exclude 50 ended
  records first, then 11 active combined authorities and the Greater London Authority.
  The two North East Combined Authority records have different IDs and exclusion reasons.
* The [government breakdown](https://www.gov.uk/guidance/local-government-structure-and-elections)
  agrees with 21 counties (CTY), 164 non-metropolitan districts (NMD), 63 unitary
  authorities (UA, including Scilly), 36 metropolitan districts (MD), 32 London boroughs
  (LBO) and the City of London Corporation (CC). Counties and districts deliver different
  services in overlapping areas. Both count. Each NMD's `county_code` joins to one CTY's
  `ons_code`.
* The Office for National Statistics (ONS) December 2026 district table matches every
  code and name in the April 2025 v2 table used by the earlier review. That covers 296
  English districts and 65 areas elsewhere. The December county lookup returned only
  England and Wales (318 rows). It verifies all 164 district-to-county links and the
  21 upper-tier codes. We checked the remaining nations against the UK district table.
  We preserve Planning Data's original `planning_area` and use the updated Barnsley
  (E08000016 → E08000038) and Sheffield (E08000019 → E08000039) codes for ONS joins.
  Excluded rows have no current ONS match assigned.
* The other three lists use `gss:<code>` for Government Statistical Service area codes.
  The review script matches each directory label once, stripping council titles and
  using four explicit aliases for Edinburgh, Comhairle nan Eilean Siar, Swansea and
  Cardiff. A second language label does not create a second council.
* Codes identify areas. Recheck legal continuity before applying any change. Planning
  dates are source values, including apparent 1905 starts and 2020 starts for North
  and West Northamptonshire. They cannot reliably reconstruct historical service dates.
  Never transfer observations to a successor.

The [10 December reorganisation update](https://www.gov.uk/guidance/local-government-reorganisation-list-of-programme-announcements)
lists seven provisional decisions and thirteen areas under review. Proposed and shadow
councils do not deliver the services counted here. Surrey County Council and its eleven
districts still count. [The Surrey order](https://www.legislation.gov.uk/uksi/2026/264/contents/made)
provides for East and West Surrey to take over on 1 April 2027. The script stops on that
date until the list, identities, geography and expected totals have been reviewed.

## Website evidence

All 36 metropolitan district IDs and names match the directory. We checked each
[GOV.UK finder page](../../docs/councils.md) against its existing destination, keeping
Planning Data's full name for Wirral. All 36 hosts match the directory. Eight finder
links use HTTP where the directory uses HTTPS. For Liverpool, North Tyneside,
South Tyneside and Walsall the Planning Data host differs. The directory follows
GOV.UK in all four cases. The CSV records these distinctions. Append `finder_slug`
to `https://www.gov.uk/find-local-council/` to inspect a page. No council site was
visited and no redirects or service behaviour were tested.

## Monthly comparison

From the repository root with Python 3.10+ and curl, use a new folder for each retrieval.
The second command replays those files offline. The last two commands need no downloads.

```sh
python -B registers/local-government/refresh.py work/council-review --fetch
python -B registers/local-government/refresh.py work/council-review
python -B -m unittest discover -s registers/local-government
python -B -m unittest scripts.test_councils
```

Fetch reads only the official lists, ONS tables, two guidance pages and the 36
GOV.UK references. It leaves redirects disabled and records the local retrieval day
after all responses succeed. Keep the folder private and ignored. Only the compact
CSV and manifest are candidates for a reviewed update.

* Exit 0 means the decisions and crosswalk agree with both reviewed records.
  The date can advance. Raw SHA-256 changes are printed separately because page
  markup can vary between reads, as it did for Scotland on 13 December.
* Exit 1 flags differences or inputs older than 35 days. Inspect the CSV diff,
  guidance and source changes. Reconcile additions and removals against the
  [primary review](../../docs/coverage-councils.md) before updating either snapshot.
* Exit 2 means the comparison is unavailable, for example after a failed download,
  missing label, truncated table, changed identity or unexpected total. Disregard
  old output in the folder. Keep the previous date and leave the new denominator
  unknown. Both local reads matched all 32 Scottish councils. Hosted availability
  remains with [#186](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues/186).

`sha256` covers response bytes. `text_sha256` covers the guidance text after stripping
tags, decoding entities and collapsing whitespace. `links_sha256` covers the Python
`json.dumps` UTF-8 encoding of rows ordered by numeric Planning ID, each containing
that ID, finder slug, finder name, original destination and Planning Data hostname.
A changed guidance or link fingerprint requires review even if counts stay constant.

Contains public sector information licensed under the
[Open Government Licence v3.0](https://www.nationalarchives.gov.uk/doc/open-government-licence/version/3/).
