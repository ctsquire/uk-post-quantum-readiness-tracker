# Health and NHS bodies

On 13 December 2026 the four administrative sources matched the eight health
lists [reviewed on 12 December](../../docs/coverage-health.md). Of **287 distinct
candidates**, 239 were eligible. Of those, 199 had an assessment record and
40 awaited review. An assessment may have an unknown result. No observation,
website, endpoint or collection target follows from membership.

| Reviewed list | Included | Pending | Excluded | Unresolved |
| --- | ---: | ---: | ---: | ---: |
| England, trusts without foundation status | 61 | 0 | 29 | 0 |
| England, foundation trusts | 138 | 0 | 16 | 0 |
| Scotland, territorial boards | 0 | 14 | 0 | 0 |
| Scotland, national bodies | 0 | 8 | 2 | 0 |
| Wales, local boards | 0 | 7 | 0 | 0 |
| Wales, trusts | 0 | 3 | 0 | 0 |
| Wales, special authorities and hosted service reviewed | 0 | 2 | 1 | 0 |
| Northern Ireland, Health and Social Care trusts | 0 | 6 | 0 | 0 |
| **Total** | **199** | **40** | **48** | **0** |

## How to reproduce the count

Run from the repository root with Python 3.10 or newer. The first two commands
are offline. The last command reads only public directories and ODS records.
Choose fresh output paths each time.

```sh
python -B -m unittest discover -s registers/nhs-trusts
python -B registers/nhs-trusts/refresh.py --csv health-review.csv
python -B registers/nhs-trusts/refresh.py --live --ods current-ods.csv
```

The review CSV joins [the health subset of the coverage snapshot](../../data/coverage/health.json)
to [ODS facts](ods.csv) and [assessment identities](../../data/organisations/nhs-trusts.json).
Keep generated files local. The manifest pins the reviewed rows including the
local IDs, groups, tracker links, names and exclusion reasons. The script
rejects duplicate or missing identities, mismatched links and changed decisions.
Use the files at the same Git revision. The coverage and assessment inputs
for this review came from `3e83b15e1676b82aa5cea77f8e8cb093c46e3fba`.

Included requires an eligible body and a verified assessment link. Pending
means eligible without a link. Excluded records retain a reason. An ambiguous
identity or eligibility is unresolved. A future mismatch blocks verification
until reviewed and cannot silently change the published classifications.
The denominator applies only to the specified administrative lists. The total
for all UK healthcare organisations is unknown. Individual hospitals, general
practices, private providers and commissioning bodies outside these lists are
outside the comparison.

## Source decisions

[The manifest](manifest.json) records publishers, retrieval date and SHA-256
fingerprints of the fields used. The candidate union is 247 ODS codes plus
22 Scottish entries, two former Scottish bodies, 13 Welsh labels and six
Northern Irish trusts, less three codes also in Wales.

* **ODS** means the NHS Organisation Data Service. Require fewer than 1,000
  active primary role RO197 records and fetch each
  [organisation detail](https://directory.spineservices.nhs.uk/ORD/2-0-0/organisations/RCF)
  by appending its uppercase code to the organisations path. Preserve zeros.
  Check identity and primary role, then read the country, active
  [foundation role RO57](https://directory.spineservices.nhs.uk/ORD/2-0-0/roles/RO57)
  and organisation-level legal end. Exclude on or after that date, ignoring
  operational and relationship end dates. Of 244 English records, 45 had
  legally ended despite active listings. Keep all three Welsh codes in Wales.
* **Scotland** uses the 14 named territorial boards and eight other bodies
  in the directory. The latter include the Mental Welfare Commission and
  Public Services Delivery Scotland. Keep the two predecessors removed on
  8 May as exclusions. Proposed reforms alone do not change membership.
  The local digest matches the [December evidence in #186](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues/186).
  Hosted availability remains unresolved there.
* **Wales** repeats the same 13 labels twice. Deduplicate exact repeats,
  match Velindre NHS Trust to Velindre University NHS Trust (RQF), Public
  Health Wales to Public Health Wales NHS Trust (RYT), and keep the ambulance
  trust (RT4) under one ID with or without the University title. The
  [Welsh names and supporting review](../../docs/coverage-health.md#reproduce-the-health-lists)
  are aliases and legal-form evidence. Count Digital Health and Care Wales
  and Health Education and Improvement Wales separately. Exclude the shared
  services partnership hosted by Velindre.
* **Northern Ireland** includes five area trusts and the regional ambulance
  trust. Keep the latter separate from the Welsh and Scottish services.

## Monthly comparison

Use `--live` each month. The script reuses [the shared label extraction and
fingerprint function](../../scripts/coverage_review.py). Hash UTF-8 Python
`json.dumps(sorted(rows))` with default separators and escaping. Directory
rows are source labels after whitespace normalisation and Welsh deduplication.
ODS rows follow the CSV column order with a JSON boolean for RO57. The review
hash follows the generated review CSV column order. Neither CSV header enters
a hash. Contact fields and page furniture are omitted.

Inspect added and removed rows together for renames, moves, role changes or
new legal dates. The script also flags legal ends crossed since review.
A failed read, conflicting Welsh copies or fewer than half the expected rows
make a source unavailable. A changed or partial list requires investigation
before accepting removals. The live command exits nonzero on change, unavailable
data, a future review date or a snapshot over 90 days old. Age measures time
since local review. It cannot detect all stale publisher data. Directory label
matches alone cannot verify a reclassification, a legal successor or a change
in the Welsh-language aliases. Recheck the linked evidence manually.

Retain local IDs through spelling changes. Review successors separately.
After reviewing changes, reconcile the coverage crosswalk in a separate
review, refresh the ODS projection from the local export and update the
manifest date, fingerprints, totals and offline expectations together.
Git retains prior snapshots. Never promote new members automatically.
