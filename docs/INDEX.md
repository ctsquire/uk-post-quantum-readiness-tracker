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
| Banks and building societies | 151 firms at launch. The 1 January 2027 transfer reduced the current scope to 150 distinct customer providers. Building societies and UK-incorporated banks offering qualifying personal accounts, reviewed against the PRA register. See the [bank review](bank-review.md). |
| Central government | 34 ministerial and non-ministerial departments in the reviewed GOV.UK register. Several use the same public site. |
| NHS trusts | 199 English trusts and foundation trusts in the reviewed Organisation Data Service list. Records with a legal end date are excluded. |

For the [other twelve sectors](METHOD.md#sector-coverage), we include [all 36 English metropolitan district councils](councils.md) and two reviewed examples in each of the other eleven sectors. Other members of the daily lists are [enrolled automatically](website-enrolment.md) where a public source links their exact identifier to an official website. The [catalogue](../internal/orgs/sectors.go) defines each boundary. Each example requires an identified UK legal entity or public authority, sector evidence and a first-party source. A brand can point to multiple legal entities. Use the displayed registration number to distinguish them. There is no size weighting, random sampling or claim of complete sector coverage. In particular, the samples for retail and manufacturing cannot represent all UK firms.

The [monthly directory review](directory-review.md) checks identity changes and proposes possible additions for review. A name match does not establish a takeover, a transfer of technical control or a change of sector. Review group associations, replacements and service evidence manually before changing a record. See the [correction policy](CORRECTIONS.md).

## Reviewed group affiliations

Search counts affiliations separately from daily websites and assessed organisations. These are relationships, so adding the three counts would double-count some organisations. A group page tells you about one public connection at most. It cannot establish a UK member’s readiness or who controls that connection.

The [13 December review](group-affiliations.md) covers 22 groups in all 15 sectors. The 37 sector memberships represent 36 distinct affiliations. Jaguar Land Rover Limited appears in two sectors. The homepage shows both links under one result. The totals describe a selection of publicly documented relationships. A missing affiliation means we have no published review for it.

The [commodity trading roster](../data/daily/commodity-trading.txt) and [filing reviews](../registers/commodity-trading/reviews.json) now have affiliation evidence for all five eligible companies. Two examples illustrate how website evidence works.

- [Mercuria’s entity list](https://mercuria.com/legal/entities/) identifies Mercuria Europe Trading Limited (08177676). Its [legal notice](https://mercuria.com/legal/) identifies the group website. There is no recorded website observation for this link.
- [Glencore’s group list](https://www.glencore.com/who-we-are/transparency/group-entities) identifies Glencore Commodities Ltd (01788823) and Glencore Energy UK Ltd. (04542769). The existing pilot entry for Glencore UK Ltd. (01170825) links to that exact group page. It is outside the eligible roster. Its saved visit stays under the pilot ID.

To add a reviewed relationship in any of the 15 sectors, edit [groups.json](../internal/dashboard/groups.json). Use the exact sector and member ID from [the daily lists](daily-membership.md), preserving case, prefixes and leading zeros. Check the legal name against the register. Record a plain-language relationship description, a public HTTPS source for each relationship, the exact group page, its supporting source and the date all sources were reviewed. Names or shared domains alone cannot establish affiliation. List each sector and member pair once. Group members may span sectors.

Leave out `directory_id` unless an existing reviewed entry for that group already links to the exact group page. Never substitute a member’s own page. Adding an affiliation does not authorise collection. Run the dashboard tests and check the page against the linked sources before review.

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

- [Research](RESEARCH.md) uses the assessed register to compare main websites with incoming email independently of readiness levels. The [research data guide](research-data.md) describes the full report in `data/research.json` and the run summaries in `data/research.csv`.
- [data/index.json](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/data/index.json) contains schema version 1, build provenance, counts of assessment and website sectors and a chronological `runs` array. Each row has a UTC `run_id`, `date`, and integer counts.
- [data/directory.json](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/data/directory.json) contains versioned sector histories and directory records. Each sector has assessment counts or visit counts. The first five assessment buckets are levels 0 through 4, the sixth is unknown. Minimum counts are a subset of each level. A missing visit has no matching observation. An unknown visit has a record but lacks a usable exchange.
- The separate `group_evidence` array in `data/directory.json` has one record per reviewed group. Its `members` carry sector keys, a `relationship` description and sources. Keep separate sector memberships for a company in multiple registers. For a count of distinct affiliations, count the same Companies House number once within its group. Treat other keys as specific to their sector. The scope is `group_website_only`. A non-null `observation` summarises the latest run’s existing directory record by run ID, date, UTC visit time and status. Match `directory_id` and `website` to the original entry’s ID and source for history. A null observation means there is no matching current record, including empty builds. Never count these summaries as extra visits or apply them to members. Only `entries` contribute to website counts.
- [data/latest.json](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/data/latest.json) and `data/runs/<run_id>.json` contain individual assessment records and any original website visits. [data/latest.csv](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/data/latest.csv) covers the assessment register. [data/history.json](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/data/history.json) preserves earlier clients' level counts.

For each index row, `exact + minimum + unknown = organisations`. Every past run is assessed against the current register, so `unknown` includes organisations with no record in that run, usually because they joined the register later. `not_scanned` counts that subset, and `organisations - not_scanned` gives the number the run covered. `data/history.json` has no such field. Use `not_scanned` or the [matched history](matched.md) before reading a rise as progress. The separate `level_2_or_higher` field counts confirmed levels 2–4, including lower bounds. For the directory, `hybrid + other + inconclusive = visits`. The number missing is `sample - visits`. A zero visit count leaves the hybrid share undefined.

Read the schema version before processing. Readers should ignore extra fields within version 1. Changes to units, field meanings or required fields need a new schema version. An empty history has an empty runs array and no latest assessment file.

To reproduce a publication, take the code, register and raw history revisions from [data/build.json](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/data/build.json). Use the published release version when building. Retain these revisions with the run ID when citing results. See the [publication handover](publication-handover.md) for the build process.
