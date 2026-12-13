# Central government register

On 13 December 2026, [GOV.UK](https://www.gov.uk/api/organisations?page=1)
returned 1,274 distinct organisation listings on 64 pages. The three formats
below account for 83 listings. Of these, 46 are live or exempt. The tracker
represents 34 and the other 12 await review.

| GOV.UK format | Candidates | Included | Pending | Excluded | Unresolved |
| --- | ---: | ---: | ---: | ---: | ---: |
| Ministerial department | 56 | 23 | 0 | 33 | 0 |
| Non-ministerial department | 24 | 11 | 9 | 4 | 0 |
| Devolved government | 3 | 0 | 3 | 0 | 0 |
| **Total** | **83** | **34** | **12** | **37** | **0** |

[Decisions by listing](decisions.csv) · [Source fingerprint and counts](manifest.json)

## Reading the evidence

Each row represents one GOV.UK content ID. The slug identifies its current
listing at `https://www.gov.uk/api/organisations/{slug}` and links it to the
`govuk-{slug}` entry in the [existing review](../../data/coverage/health.json).
Names may repeat. Keep predecessor and successor listings separate, even when
they share a name, website, service or parent. Membership of another sector
does not transfer here. Never add sector totals to infer unique legal bodies.

* **Included** means live with an exact register identifier and GOV.UK URL in
  the [sector list](../../data/organisations/central-government.json).
  The tracker ID links only that organisation.
* **Pending** covers exempt listings and any new live listing without a match.
  Exemption is a GOV.UK publishing status. All 12 pending here are exempt.
* **Excluded** covers closed listings, including former names and former
  devolved departments. Closure of a listing need not mean legal dissolution.
* **Unresolved** covers unexpected publishing statuses. Missing or ambiguous
  source identities prevent a complete comparison.

The Scotland, Wales and Northern Ireland Offices are UK ministerial departments.
Only the three separate [devolved executives](https://www.gov.uk/government/publications/devolution-guidance-for-civil-servants/devolution-guidance-for-civil-servants)
qualify as governments here. The script checks the content IDs for the Scottish
Government, Welsh Government and Northern Ireland Executive. England has no
equivalent. Jurisdiction describes the government, regardless of service area.

The other 1,191 listings fall outside the three formats. This scope does not
enumerate agencies, legislatures, internal directorates or every public body
or legal form. The wider population is unknown. GOV.UK can change during
pagination and does not supply a frozen historical edition here. The counts
describe register membership only. They imply no website, scan or assessment
result. No entry triggers collection.

## Monthly comparison

Run from the repository root with Python 3.10 or later and the standard library.
Use a fresh output directory each month. Only the middle command needs a network.

```sh
python -B -m unittest discover -s registers/central-government
python -B registers/central-government/refresh.py --out work/gov-2026-12
python -B registers/central-government/refresh.py --replay work/gov-2026-12
```

The download starts at page 1 and checks each next link, page size, index,
total, slug and content ID across **all** formats before selection. Keep
the numbered JSON responses locally. The source SHA-256 hashes the ordered
concatenation of the binary SHA-256 digests of those response bodies, including
the last page. Replay checks that fingerprint and uses the original retrieval
date with the current tracker. The separate evidence SHA-256 covers the
slug-sorted UTF-8 CSV with LF line endings. A later download may differ even
when the candidate rows are unchanged.

* Exit 0 means no candidate change and both dates are current. A change to
  the full directory fingerprint is reported separately.
* Exit 1 flags additions, removals, changed fields, unresolved decisions,
  conflicts with the tracker, future dates or a source or review older than
  35 days. This allows a few days beyond a monthly cycle.
* Exit 2 means comparison unavailable, for example after an incomplete
  response, duplicate, changed executive identity, reused slug, missing
  tracker link to the source or corrupt replay. Retain the last dated
  evidence and leave current totals unknown until the gap is resolved.

Without `--out` nothing is written. Review proposed files and changes by
content ID, investigate identity changes separately and update only the
reviewed CSV and manifest together after checking the counts and tests.
Keep raw pages out of Git. The offline checks also reconcile the existing
coverage decisions. Coordinate any genuine divergence with the shared
coverage maintainer. This script never updates either tracker list.
