# Professional services

On 13 December 2026 the screen found **389,249 distinct Companies House numbers**.
Two were already represented in the tracker’s website directory. The number of
eligible UK practices is unknown. These figures measure register coverage only.
They say nothing about website observations, assessment results or readiness.

## Company screen

All seven [Companies House files](https://download.companieshouse.gov.uk/en_output.html)
dated 12 December yielded 5,696,130 rows. We checked all four Standard Industrial
Classification (SIC) fields, including secondary activities. The candidate frame
is the union of numbers declaring any selected code, numbers with an exact name
lead from a current practice list below, and the two reviewed directory numbers.
Company numbers stay as text, including leading zeros and jurisdiction prefixes.

| Cohort | Declared activities | Included | Pending | Excluded |
| --- | --- | ---: | ---: | ---: |
| Legal | Barristers (69101), solicitors (69102), other legal (69109) | 0 | 22,229 | 1,412 |
| Accountancy | Accounting and audit (69201), bookkeeping (69202), tax (69203), plus reviewed audit firms | 2 | 59,914 | 3,513 |
| Consulting | Financial management (70221), other management consultancy (70229) | 0 | 289,583 | 22,166 |

Rows overlap. For example, 7,402 numbers belong to accountancy and consulting
alone and 112 to all three. The [manifest](manifest.json) partitions the union
under `intersections` and retains counts per code and status. Another 63 numbers
have name evidence alone and no assigned cohort.

Each company receives one decision.

* **Included (2)** requires a reviewed eligible entity already represented by
  company number. Both active UK limited liability partnerships (LLPs) match the
  [existing directory](../../internal/dashboard/directory.json) and the Financial
  Reporting Council (FRC) firm list by exact legal name. Deloitte LLP is
  `OC303675` / `C009201919`. PricewaterhouseCoopers LLP is `OC303525` /
  `C001004062`. Neither has a selected SIC code. A change to these links
  requires review. A related company such as `NI635334` gets no group credit.
* **Excluded (26,563)** covers every status other than exactly `Active`, including
  21,833 proposed strike-offs. This conservative rule can omit trading bodies.
* **Pending (362,621)** covers other active SIC hits. Review the entity’s own
  evidence of offering the relevant service to clients and any applicable
  authorisation before inclusion. A declared activity can be incidental,
  historical or internal to a group.
* **Unresolved (63)** covers active name-only leads without a reviewed link.
  The refresh stops if either reviewed pair fails its checks.

## Practice evidence

The review loaded each list in full. Counts are source entries. An unmatched
practice may lack incorporation, use a trading name or be outside the UK.

| Publisher and population | Rows | Reviewed links | Other exact name leads | Unmatched |
| --- | ---: | ---: | ---: | ---: |
| [FRC](https://www.frc.org.uk/library/supervision/audit-firm-supervision/pie-auditor-register-firms-list/) UK public interest entity auditors | 37 | 2 | 30 | 5 |
| [Bar Standards Board](https://www.barstandardsboard.org.uk/for-the-public/search-a-barristers-record/the-entities-register.html) authorised bodies, England and Wales | 158 | 0 | 109 | 49 |
| Same register, licensed bodies | 18 | 0 | 11 | 7 |
| [Scottish Legal Aid Board](https://www.slab.org.uk/new-to-legal-aid/find-a-solicitor/solicitor-registers/) civil | 426 | 0 | 90 | 336 |
| Criminal | 286 | 0 | 33 | 253 |
| Children’s | 193 | 0 | 36 | 157 |

The Scottish lists are dated 1 October 2026, 73 days before retrieval. They
cover legal aid registration. No inference is made about current caseload.
The Bar Standards Board workbook also contains 73 former bodies, omitted from
matching. We use firm columns only and discard contact and practitioner details.
The FRC firm list includes registrations from different professional bodies.
Even a firm entry can represent a sole practitioner. Individual professionals
and unlinked practice rows never add to the company denominator.

Names are uppercased with whitespace collapsed. No punctuation, trading names
or legal suffixes are stripped. Across 1,118 entries there were 893 distinct
labels. These cannot identify distinct practices. Keep every scheme membership
and every matching company, including collisions. Only the two reviewed pairs
are confirmed. The practice file uses FRC registration numbers (including
`0274`) and, where no firm number is supplied, a scheme prefix plus SHA-256
of the normalised label. These local keys track labels only. Renames can
appear as removals and additions, and namesakes within a scheme share a key
and a row count. Do not add practice totals to company counts.

### Material gaps

* The [SRA firm service](https://www.sra.org.uk/datasharing) requires an API
  subscription key. We did not obtain that feed. The England and Wales cohort
  misses many solicitor practices and specialist regulators. Scottish firms
  outside legal aid have no Scottish practice list here.
* The [Law Society of Northern Ireland](https://lawsoc-ni.org/using-a-solicitor/find-a-solicitor/guidance-on-using-the-solicitors-directory)
  describes its directory as voluntary and incomplete. No comprehensive NI
  legal firm export was included. Companies House and the FRC still supply NI
  leads, including `NC001123` and `NI635334`.
* Non-public-interest auditors, other accountants and consultants may have only
  SIC evidence. Consulting here excludes IT, engineering, public relations and
  other specialist codes unless another selected activity is declared. No
  comprehensive management consultant regulator list is assumed.
* Unincorporated partnerships, sole traders, LLPs lacking a selected code or
  a matching label, and firms trading under unrelated names can be missed.
  Incorporation jurisdiction does not show where services are delivered.

## Reproduce and compare

Use Python 3.11+ from the repository root. Save the seven original ZIPs in
`work/ch` and the practice sources in `work/firms`. Use the part and PDF URLs
in the manifest. Save the FRC page as `frc.html`, the
[reviewed workbook](https://www.barstandardsboard.org.uk/asset/C85724AC%2D6000%2D4960%2D90DB7E9528942E38/)
as `bsb.xlsx` and the three PDFs as `civil.pdf`, `criminal.pdf` and
`children.pdf`. For a new month follow the publishers’ latest links.
Keep dated originals privately. Publishers replace files and historical
bytes may no longer be available.

```sh
python -B -m unittest discover -s registers/professional-services -v
python -m pip install pypdf==7.3.1
python -B registers/professional-services/refresh.py build work/ch work/firms work/dec --day 2026-12-12 --retrieved 2026-12-13
git diff --no-index registers/professional-services/manifest.json work/dec/manifest.json
```

Tests need only the standard library. The PDF reader is required for a full
build. Use an English date locale. Verify SHA-256 values, row counts and
decisions against the pinned manifest. One split CSV row in part 1 needed
joining at a leading empty field. Missing parts, changed layouts detected by
the parsers, duplicate candidate numbers and a mismatched FRC total stop the
build. Check source dates and totals manually as well.

Each month repeat the build with new dates and a fresh output directory.
Then run the following with the two saved builds.

```sh
python -B registers/professional-services/refresh.py compare work/dec work/jan
```

The comparison verifies both local CSV fingerprints and writes
`changes-companies.csv` and `changes-practices.csv` alongside the newer files.
It reports additions, removals and changes to recorded fields by key. Review
non-advancing dates, unchanged undated files, sources over 45 days old at
retrieval and refresh gaps over 45 days. The threshold is a review prompt.
Confirm fresh retrieval even if bytes match. A missing source means the
refresh is incomplete. Retain the previous dated manifest until resolved.
Keep all extracts local and commit only reviewed summary evidence.
