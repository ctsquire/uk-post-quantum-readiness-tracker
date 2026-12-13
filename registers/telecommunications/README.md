# Telecommunications register

On 13 December 2026 the two Ofcom lists yielded **90 distinct provider labels**.
Two link to existing website entries. The size of the UK provider population
is unknown, so these counts cannot support a sector coverage percentage.
No record here enrols a company for collection or changes an assessment.

[Review decisions](review.csv) · [Sources, dates, SHA-256 hashes and counts](manifest.json)

## Population and overlaps

The unit is a named Ofcom reporting label. The 114 memberships below collapse
to 90 candidates by exact label, with one explicit alias for the complaints
table's EE aggregate (see `EE` in [refresh.py](refresh.py)). Keep the assigned
`tel-…` key across releases for the same reporting unit. Record a change of
label in review, and use a fresh key for a different unit. Company numbers
are separate string identifiers. Import them as text to retain leading zeros.

| Ofcom source and selection | Memberships | What the source establishes |
| --- | ---: | --- |
| [Connected Nations 2026](https://www.ofcom.org.uk/topic-and-subtopics/phones-and-broadband/coverage-and-speeds/research-statistics-and-data/connected-nations-2026), methodology annex A2, pp. 14–15, `fixed` | 59 | Combined fixed networks, broadband and voice providers. A2 does not split wholesale networks from retail services. |
| A2 `wisp` and `mobile-fwa` | 17 + 2 | Fixed wireless access from wireless internet providers and mobile networks respectively. |
| A2 `satellite`, `mno`, `additional` | 1 + 3 + 1 | Satellite provider, mobile network reporting groups and the separate O2 Business contribution. |
| A2 `neutral` | 8 | Shared infrastructure hosts. |
| [Ofcom complaints](https://www.ofcom.org.uk/phones-and-broadband/service-quality/telecoms-and-pay-tv-complaints), Q2 2026, `landline`, `broadband`, `mobile` | 8 + 7 + 8 | Providers with a numeric subscriber-based rate, including zero, in each table's own last quarter. Ignore historical blanks, industry averages, services without provider tables and pay TV. |

A2 names contributors to the UK report, including data relating to July
2026. It retains Airband apart from Voneus, FibreNest apart from OFNL and
Freedom Fibre apart from Truespeed (notes 8–11). Keep those distinctions.
The wireless group including County Broadband is one entry. The four
mobile networks reported separately in coverage data map to three A2
reporting groups after the Vodafone and Three merger (note 12).
BT/EE, Virgin Media O2 and VodafoneThree stay separate from retail labels.
Do not assign a group's observation to its brands or subsidiaries.

The [Ofcom mobile guide](https://www.ofcom.org.uk/mobile-coverage-checker/frequently-asked-questions)
distinguishes four network brands in the retail table from four providers
using another network (`hosted`, including virtual operators and resellers).
A retail service on someone else's network qualifies for review in its own
right. No inference of network ownership follows from retail service.
[Number allocations](https://www.ofcom.org.uk/phones-and-broadband/phone-numbers/numbering-data),
spectrum licences and [infrastructure rights](https://www.ofcom.org.uk/phones-and-broadband/telecoms-infrastructure/register)
are outside the frame. None establishes live service.

## Decisions

Apply these rules once per candidate. A reviewed link requires a telecom
source above and corroboration of a specific company. Check the exact
number, name and status `Active` across all seven 12 December Companies House
files (5,696,130 rows). No industry-code filter is used. The Companies House
status alone says nothing about service delivery.

* **Excluded (8)** covers neutral-host-only contributors. Providing shared
  infrastructure alone is outside the fixed or mobile service scope.
* **Unresolved (64)** means there is no accepted legal link, or a link fails
  the cross-check. Keep unverified brands, groups and ambiguous affiliates
  visible. For example, the CityFibre holding company on the charges list
  cannot resolve which company operates the network. Utility Warehouse's
  trading name needs separate verification. An unresolved supplier may be
  operating. Missing or changed companies return here for review.
* **Included (2)** requires a reviewed active company and the same number
  and legal name in the telecommunications website directory. BT
  (`01800000`) and Vodafone (`01471587`) are website entries only.
* **Pending (16)** covers the other reviewed active links awaiting individual
  review for representation. This includes fixed contributors whose precise
  operating role needs checking. No collection decision follows.

The `reference` field records the legal link. The pinned directory identifies
BT and Vodafone. Ofcom's [Code register](https://www.ofcom.org.uk/phones-and-broadband/telecoms-infrastructure/register)
confirms BT's change from plc to Limited. `srn` uses Ofcom's
[Shared Rural Network names](https://www.ofcom.org.uk/phones-and-broadband/coverage-and-speeds/cellular-coverage)
for EE, O2, Three UK and Vodafone. `decision` uses paragraphs 1.2–1.3 of
[Ofcom's giffgaff decision](https://www.ofcom.org.uk/siteassets/resources/documents/about-ofcom/bulletins/enforcement-bulletin/all-cases/cw_01230/confirmation-decision-under-section-96c?v=321243).
These historical sources support identity only. `fees-N` gives a page in
Ofcom's 2026/27 administrative charges list where the company matches
the label apart from case and Ltd or Limited. These are manually reviewed
links, never automatic matches. Billing is supplementary evidence only.
All Ofcom sources were consulted on 13 December 2026.

The UK lists can miss small, local, business-only, pay-as-you-go and
resold services. They are neither exhaustive by nation nor a register of
contracting entities. Overseas providers, partnerships, sole traders and
other bodies without a matching Companies House record can remain unresolved.
Never treat 90 labels as 90 companies, or changes in reporting as market exits.

## Reproduce and compare

Use Python 3.11+ and `pdftotext` on PATH (layout and UTF-8 support required).
Run from the repository root. The script works offline. Save the first
three manifest source URLs byte-for-byte as `annex.pdf`, `complaints.csv`
and `fees.pdf` in a local input folder. Save every Companies House ZIP
listed in `parts` under its original name. The monthly publication rolls
over, so retain the verified originals locally. If unavailable, report the
gap and do not substitute another release. Keep source files and generated
reports outside version control.

```sh
python -B -m unittest discover -s registers/telecommunications
python registers/telecommunications/refresh.py --ofcom work/ofcom --ch work/ch --output work/dec.json
python registers/telecommunications/refresh.py --ofcom work/ofcom --ch work/ch --snapshot YYYY-MM-DD --previous work/dec.json --output work/next.json
```

For a monthly refresh replace `YYYY-MM-DD` with the new Companies House
snapshot date. Use a new output path. The report records hashes, row
counts, linked names and statuses, candidate changes by ID and Ofcom hash
changes. It rejoins short CSV rows only when the continuation starts with
an empty field (one join in part 1). Missing parts, unexpected formats,
changed pinned inputs and discrepancies with Ofcom membership stop the run.
Classification changes write the comparison then exit nonzero for review.
A new month's ZIP hashes are proposals until checked against the publisher
and reviewed. Never publish an old report as a successful refresh.

Check the linked release pages for newer data each month. Age warnings use
45 days for Companies House, 215 days from the first day of the quarter's
last month and 400 days from annual publication or the charges year's
1 April start. These are review reminders. Use `--today 2026-12-13` to
replay the original freshness check. New Ofcom releases need a deliberate
update of URLs, hashes, dates, table formats, labels, membership totals
and company evidence. Inspect both columns and footnotes against the PDFs.
Review additions, removals, renames, combined units and changed links,
then update the decisions, dates and counts together and rerun the pinned
check. No refresh modifies the tracker directory or assessment files.
