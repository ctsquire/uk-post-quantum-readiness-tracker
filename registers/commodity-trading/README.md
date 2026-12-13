# Energy and commodity trading

On 13 December 2026 the two registers yielded **20,947 distinct source records**.
The number of UK traders is unknown. A company may appear in both registers,
under multiple activities, or in another sector such as utilities. These counts
cannot support a percentage of UK firms covered.

| Source and key | Included | Pending | Excluded | Unresolved | Candidates |
| --- | ---: | ---: | ---: | ---: | ---: |
| Companies House company number | 1 | 4 | 3 | 19,313 | 19,321 |
| Ofgem GB REMIT registration code | 0 | 0 | 160 | 1,466 | 1,626 |
| Total source records | 1 | 4 | 163 | 20,779 | 20,947 |

## What qualifies

We look for a UK legal entity that deals in physical commodities or commodity
contracts, manages trading for principals or intermediates access to physical
markets. The evidence must identify that entity and its role. The current
company decisions use accounts filed under its own number. Holding investments,
administrative support and securities-only dealing fall outside this definition.
A wholesaler, electricity supplier or generator can have other roles. Its
activity code or wholesale registration alone leaves its trading role open.

Each record receives one decision in [the manifest](manifest.json).

* **Included** means eligible and represented by the same company number in
  the [sector directory](../../internal/dashboard/directory.json).
* **Pending** means eligible with no such directory entry.
* **Excluded** means the documented role falls outside scope or the
  registration is for an individual or a resident outside the UK.
* **Unresolved** means evidence of role, residence or legal identity is missing
  or a reviewed company's name or declared activities changed.

Representation here concerns the directory only. The existing pilot remains
unchanged. No decision confers a website, licence, observation or assessment.
A group result never passes to an affiliate.

## Company decisions

[reviews.json](reviews.json) links each decision to the relevant PDF page
in the 2025 accounts and records the period end and SHA-256 of the filing
retrieved on 13 December 2026. The eight reviews cover the pilot, Mercuria,
related companies and a securities example. They are a targeted review.
The remaining companies need individual evidence.

| Company number | Entity and finding | Decision |
| --- | --- | --- |
| 00525037 | Shell International Trading and Shipping Company manages trading for other Shell entities and reports limited principal dealing. | Included |
| 03634752 | Shell Trading International trades oil, refined products and derivatives. | Pending |
| 01170825 | Glencore UK reports holding and corporate support functions. It remains in the pilot directory. | Excluded |
| 01788823 | Glencore Commodities buys and sells oil derivatives. | Pending |
| 04542769 | Glencore Energy UK buys and sells oil, gas and power. | Pending |
| 08177676 | Mercuria Europe Trading markets sponsored access to physical markets. This qualifies as intermediation. | Pending |
| 03769991 | Mercuria Energy declares 46120 and holds an investment in a business providing trading services. | Excluded |
| 01850105 | Shore Capital Stockbrokers attributes all revenue to equity dealing in note 20. | Excluded |

Mercuria Europe Trading, Glencore UK and Shell International Trading and
Shipping all declare 66120. Shell also matches 46711. No participant name in
this workbook contains “Mercuria”. The [earlier licence review](../../docs/mercuria-discovery.md)
concerns a different question. Mercuria Energy Europe Trading **03704235**,
the subject of a revocation, is outside this company screen. Its licence
history supplies no evidence about **08177676**.

## Reconcile the sources

[Companies House](https://download.companieshouse.gov.uk/en_output.html)
supplied 5,696,130 records across all seven parts dated 12 December 2026.
We require status exactly `Active` after trimming and at least one selected
Standard Industrial Classification (SIC) code in any of four fields.
[Source fingerprints and counts](sources.json) include the 2,448 matching
rows outside that status, including 2,030 proposed strike-offs. They are
outside the candidate frame. One split record in part 1 needed a continuation
beginning with an empty field.

| Declared activity | SIC and active counts |
| --- | --- |
| Trading electricity or mains gas | 35140 (2,753), 35230 (686) |
| Agricultural or industrial agents | 46110 (1,476), 46120 (2,025) |
| Grain, feed, hides and leather wholesale | 46210 (1,208), 46240 (269) |
| Sugar, confectionery, coffee, tea, cocoa and spices wholesale | 46360 (1,533), 46370 (4,170) |
| Petroleum, other fuels and metals wholesale | 46711 (927), 46719 (1,123), 46720 (2,259) |
| Securities and commodity contracts dealing | 66120 (2,253) |

Count each company number once, retaining all matching codes. **1,233**
companies match more than one. The 66120 subset sits entirely inside the
19,321. Self-reported codes can be broad or outdated. Companies using other
codes, unincorporated traders and traders outside this filing system can
escape this screen.

[Ofgem](https://www.ofgem.gov.uk/data/public-version-gb-remit-registration-database)
published the Great Britain wholesale energy market register (GB REMIT)
on 11 November 2026. All 1,626 codes enter the review. Five natural persons
are excluded first. Among 1,621 legal persons, 1,462 say exactly
`United Kingdom`, one uses mixed case and one says `England`. We therefore
handle **1,464** as UK resident. The original `uk_resident` field in
sources.json counts 1,467 exact labels including individuals. Two legal
persons have blank residence. The other 155 report overseas residence,
including Crown Dependencies. Unknown labels stay unresolved.

The workbook records residence and participation, without a company number
or specific commercial role. It covers GB wholesale energy, leaving gaps
such as Northern Ireland-only activity and other commodities. Residence
does not establish incorporation. All UK and unknown-residence records need
further evidence. **82** legal registrations have a case-insensitive company
name match after trimming. These are review leads only. We link zero across
registers. Require public evidence tying the exact registration code to a
legal identifier before linking. Preserve both source keys and memberships.

## Reproduce and compare

Use Python 3.11+ with the standard library from the repository root. Put the
seven ZIPs from the URLs in sources.json and the [Ofgem workbook](https://www.ofgem.gov.uk/sites/default/files/2026-10/ofgem-publicnationalregister.xlsx)
as `ofgem.xlsx` in `work/input`. Publishers can replace files. Keep the
originals locally for exact replay. Use a fresh output directory each time.

```sh
python -B -m unittest discover -s registers/commodity-trading
python -B registers/commodity-trading/build.py work/input work/december
```

The first command runs offline fixtures without downloads. The second checks
input hashes, source counts and the entire manifest against this checkout.
The manifest digests cover the parsed JSON of sources, reviews and the local
ledger using SHA-256 of sorted, compact Python JSON with ASCII escaping.
Use the same repository revision to reproduce the directory decisions.

The build writes `companies-house.csv`, `sic-66120.csv`, `gb-remit.csv`,
`sources.json`, `manifest.json` and `ledger.json`. Import company numbers as
text. Ledger keys start with `ch-` or `remit-`. For individuals the local
key uses SHA-256 of `gb-remit:` followed by the code. No names, raw codes
or residences of individuals are exported. Keep these pseudonymous keys,
ledgers, comparisons, extracts and original files local.

Each month obtain all parts and the workbook, check their publication dates
and use the three date flags together. This example compares the same inputs
a day later. Replace dates and paths for a new release.

```sh
python -B registers/commodity-trading/build.py work/input work/next --day 2026-12-12 --remit-published 2026-11-11 --as-of 2026-12-14 --previous work/december
```

Explicit dates generate a proposed snapshot. Inspect `changes.json` for
added and removed keys, changed fields, count differences and source or
review changes. A disappearance from the screen alone cannot establish
dissolution. Check changed source hashes, totals, new filings and any
`review-mismatch` or `reviews_outside_screen` entries before accepting.
The script carries forward reviews with unchanged name and codes. New
accounts still need manual review. Repeat the build after updating evidence.
Only promote the compact pins and reviewed decisions after checking the diff.

The manifest flags sources older than 45 days at review, allowing a monthly
cycle plus publication delay. Missing files, duplicate candidate IDs,
unexpected formats or failed replay checks stop the build. Keep the last
verified date visible and report the gap. Never substitute zero candidates
for an unavailable source.
