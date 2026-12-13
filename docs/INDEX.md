# UK post-quantum readiness index

[National overview](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/) · [Sector directory](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/#sectors) · [Compare organisations](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/compare.html)

The index describes the public connections in this register. It cannot estimate a UK adoption rate, rank whole industries or certify internal systems. The unit of observation matters. Several organisations can use the same service, and one organisation can use several services.

## What the figures count

| Population | Denominator | What to read |
| --- | --- | --- |
| Assessed organisations | All entries in the current assessment register, including those with no assigned level | Count confirmed at level 2 or above, alongside exact levels, minimum levels and missing evidence |
| Website sample | Current reviewed identity and URL pairs | Visits recorded, hybrid exchange observed, other exchange observed, inconclusive visits and missing records |
| Web addresses | Distinct web hosts observed in the run | Protection on the public connection and evidence about who handles it |

These counts overlap. Never add them together. An organisation at level 2 met the lower levels and showed post-quantum support on its main website. A provider may handle that connection. Level 3 also requires evidence of control. Level 4 also requires support across all listed web and mail services. The [assessment method](METHOD.md#5-from-endpoints-to-levels) specifies the conditions.

**Worked example.** The 12 December 2026 run, assessed for this release, has 384 organisations. Of these, 289 have exact levels, 76 have minimum levels and 19 have no assigned level. The 228 confirmed at level 2 or higher include 76 with a minimum of 2. The 19 unknowns remain in the denominator. This run predates directory visits, so there are no observations for the current sample websites. A blank history supplies no evidence about their protection.

## Scope and inclusion review

| Assessment sector | Inclusion boundary at launch |
| --- | --- |
| Banks and building societies | 151 firms. Building societies and UK-incorporated banks offering qualifying personal accounts, reviewed against the PRA register. See the [bank review](bank-review.md). |
| Central government | 34 ministerial and non-ministerial departments in the reviewed GOV.UK register. Several use the same public site. |
| NHS trusts | 199 English trusts and foundation trusts in the reviewed Organisation Data Service list. Records with a legal end date are excluded. |

For the [other twelve sectors](METHOD.md#sector-coverage), we include [all 36 English metropolitan district councils](councils.md) and two reviewed examples in each of the other eleven sectors. Other members of the daily lists are [enrolled automatically](website-enrolment.md) where a public source links their exact identifier to an official website. The [catalogue](../internal/orgs/sectors.go) defines each boundary. Each example requires an identified UK legal entity or public authority, sector evidence and a first-party source. A brand can point to multiple legal entities. Use the displayed registration number to distinguish them. There is no size weighting, random sampling or claim of complete sector coverage. In particular, the samples for retail and manufacturing cannot represent all UK firms.

The [monthly directory review](directory-review.md) checks identity changes and proposes possible additions for review. A name match does not establish a takeover, a transfer of technical control or a change of sector. Review group associations, replacements and service evidence manually before changing a record. See the [correction policy](CORRECTIONS.md).

## Version 1 methodology review

| Check | Decision |
| --- | --- |
| Missing evidence | Keep a missing result separate from level 0. A result of at least 1 cannot be counted as reaching 2. |
| Shared services | Preserve shared and third-party labels. A positive website result can satisfy level 2. It cannot establish organisational control on its own. |
| Corporate groups | Only combine entries associated with the same reviewed group. A link to a group page supplies no score for a subsidiary. |
| Historical comparability | Apply today's register and rules to each original run. Match visits on both stable identity and exact URL. Never transfer a result after a link change. |
| Sampling and time | Report each scan independently, including multiple runs on one date. Gaps are not interpolated. One connection can differ from the experience of other visitors. |
| Publication | Reconcile level counts, lower bounds, visit totals and run IDs against the per-run data before publication. Check both old and new raw formats. |

The index keeps the existing five-level method. It adds no score for a website-only sector. [Limitations](LIMITATIONS.md) explain the effect of shared infrastructure, one observation location and incomplete mail data.

## Data contract

All paths below are relative to the [published site](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/).

- [data/index.json](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/data/index.json) contains schema version 1, build provenance, counts of assessment and website sectors and a chronological `runs` array. Each row has a UTC `run_id`, `date`, and integer counts.
- [data/directory.json](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/data/directory.json) contains versioned sector histories and directory records. Each sector has assessment counts or visit counts. The first five assessment buckets are levels 0 through 4, the sixth is unknown. Minimum counts are a subset of each level. A missing visit has no matching observation. An unknown visit has a record but lacks a usable exchange.
- [data/latest.json](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/data/latest.json) and `data/runs/<run_id>.json` contain individual assessment records and any original website visits. [data/latest.csv](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/data/latest.csv) covers the assessment register. [data/history.json](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/data/history.json) preserves earlier clients' level counts.

For each index row, `exact + minimum + unknown = organisations`. The separate `level_2_or_higher` field counts confirmed levels 2–4, including lower bounds. For the directory, `hybrid + other + inconclusive = visits`. The number missing is `sample - visits`. A zero visit count leaves the hybrid share undefined.

Read the schema version before processing. Readers should ignore extra fields within version 1. Changes to units, field meanings or required fields need a new schema version. An empty history has an empty runs array and no latest assessment file.

To reproduce a publication, take the code, register and raw history revisions from [data/build.json](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/data/build.json). Use the published release version when building. Retain these revisions with the run ID when citing results. See the [publication handover](publication-handover.md) for the build process.
