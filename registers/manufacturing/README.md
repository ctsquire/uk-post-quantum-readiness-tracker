# Manufacturing

The 12 December 2026 Companies House files contain **211,434 active companies
declaring qualifying manufacturing activities**. Two have an exact company
number in the tracker’s manufacturing website sample. The other 211,432
await review. Neither declaring an activity nor having a website entry
establishes a readiness result. The total number of UK manufacturers is unknown.

## Reconciliation

The [manifest](manifest.json) records every input URL, SHA-256 fingerprint
and row count from the [Companies House Free Company Data Product](https://download.companieshouse.gov.uk/en_output.html).
The date identifies the file release. Companies House describes the data as
compiled through the previous month end. All seven parts were read, including
a row split after column 52 in part 1 (beyond the fields used here).

| Source rows | Count |
| --- | ---: |
| Status other than exactly Active, including proposals to strike off | 505,624 |
| Active with no declared code | 217,312 |
| Active with codes outside the screen | 4,759,574 |
| Repeated identical candidate rows | 0 |
| Distinct active candidate company numbers | 213,620 |
| **Total** | **5,696,130** |

Read all four Standard Industrial Classification (SIC) slots, regardless
of position. The screen accepts any of the 259 five-digit codes in
[Companies House section C](https://resources.companieshouse.gov.uk/sic/),
plus possible legacy matches below. The list in [refresh.py](refresh.py)
was reviewed on 13 December 2026 and grouped by two-digit division. Recheck
it against the publisher at each refresh. New five-digit codes in divisions
10–33 stop the run for review.

| Decision | Companies | Rule in order of precedence |
| --- | ---: | --- |
| Included | 2 | A division 10–20 or 22–33 declaration and an exact manufacturing tracker ID |
| Pending | 211,432 | Same qualifying activity with no matching manufacturing entry, awaiting review |
| Unresolved | 662 | No qualifying current code and a possible legacy manufacturing code |
| Excluded | 1,524 | Division 21 is the only section C activity and there is no legacy match |
| **Distinct candidates** | **213,620** | One decision per company number |

The qualifying divisions cover food through chemicals and rubber products
through machinery repair and installation. This keeps printing (18),
medical instruments (32) and industrial repairs (33) in scope.
Pharmaceutical manufacture (21100 and 21200) has a separate sector.
Of 1,830 declaring division 21, 306 also have qualifying manufacturing
codes. Those 306 qualify here once, even if also recorded elsewhere.
Preserve both memberships and deduplicate by company number across sectors.
Do not sum division counts or overlap categories. Among qualifying companies,
12,600 span multiple qualifying divisions, 68,969 also list a five-digit
code outside section C and 2,095 qualify only in slots two to four.

Four-digit codes beginning 15–37 are a conservative screen based on
[ONS UK SIC 2003 section D](https://cy.ons.gov.uk/file?uri=%2Fmethodology%2Fclassificationsandstandards%2Fukstandardindustrialclassificationofeconomicactivities%2Fuksicarchive%2Fsicea200tcm77231995.pdf).
Boundaries changed, including recycling. A legacy prefix alone cannot
establish current eligibility. Never pad these codes to five digits.

The [pinned website sample](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/blob/3e83b15e1676b82aa5cea77f8e8cb093c46e3fba/data/coverage/samples.json)
(Git blob `5c3e38d504c5a68d12fa458a05c71a7388b26b35`) supplies both
reviewed tracker IDs. Brompton Bicycle Limited (`01261512`, SIC 30920)
and Jaguar Land Rover Limited (`01672070`, SIC 29100) both qualify.
The manifest records each decision followed by the four slots. Preserve
leading zeros and prefixes. Each registration stands alone. Names,
subsidiaries, groups and common websites cannot transfer coverage.
Review changes to the sample and update the pin and ID list together.

Records cover Companies House legal forms with no size or location filter.
Sole traders and unregistered partnerships are missing. Registered companies
can manufacture overseas. An active registration can be dormant, and
self-declared codes can be incomplete, outdated or secondary. This screen
cannot count UK plants, establish domestic output or identify all firms
manufacturing under other declarations.

## Reproduce and compare

Use Python 3.11+ from the repository root. Save all same-date ZIPs with
publisher filenames in `work/ch`. Retain the original files privately
because the download page rotates. No network access is needed to run.

```sh
python -B -m unittest discover -s registers/manufacturing -v
python -B registers/manufacturing/refresh.py work/ch 2026-12-12 work/dec --verify registers/manufacturing/manifest.json
# Example for a later release, substituting its actual file date
python -B registers/manufacturing/refresh.py work/ch 2027-01-12 work/jan --previous work/dec
```

Use a fresh output directory. The script writes a sorted `candidates.csv`
(company number, decision and four code slots) and a manifest with its
SHA-256. Import columns as text. Identical candidate repeats collapse.
Conflicting candidate rows, missing parts, unexpected formats and failed
verification stop the command. Discard outputs of failed runs. Check the
part count against the publisher and review changes to totals and hashes
before replacing the committed manifest. Keep extracts and raw data local.
No enrolment, collection or historical assessment changes follow from this list.

The first release has no prior extract, so monthly change is unavailable.
With `--previous`, the script verifies the earlier extract against its
manifest, writes `changes.csv` with old and new values by number and reports
counts in `comparison.json`. Slot order changes count as changes. Leaving
the screen does not establish dissolution. Check `consecutive_months` before
interpreting a comparison as monthly. A warning flags snapshots older than
45 days at run time. If a release is missing, retain the last verified date
and report the gap.
