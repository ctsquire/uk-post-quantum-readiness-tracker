# Retail register

On 12 December 2026, **469,423 active registrations declared an explicit retail
activity**. Two already appear in the retail website directory. The number of
retailers trading in the UK remains unknown. No entries are enrolled, scanned
or credited with an assessment by this register.

## From source to decisions

The [Companies House bulk release](https://download.companieshouse.gov.uk/en_output.html)
had 5,696,130 rows across seven files. Of 5,190,506 rows with status exactly
`Active` after trimming, 4,628,610 fell outside the screen, including 217,312
without an activity code. Other statuses are outside the frame, including
60,029 matching rows with a proposal to strike off. [Evidence](evidence.json)
records the input URLs, row counts, SHA-256 fingerprints, matching statuses,
code counts and directory matches. [Manifest](manifest.json) gives the totals.

The screen covers every current five-digit Standard Industrial Classification
(SIC) code in divisions 47 and 45 of the [Companies House list](https://resources.companieshouse.gov.uk/sic/).
It also catches legacy **four-digit** 50xx and 52xx declarations for review.
This deliberately broad historical screen retains even older repair codes
as unresolved until reviewed against the current classification.
Five-digit 50/52 transport codes and four-digit 45 construction codes do not
qualify. Any of the four slots counts. The [script](refresh.py) lists the codes.

| Decision | Distinct numbers | Rule in order of precedence |
| --- | ---: | --- |
| Excluded branch | 0 | A BR establishment cannot stand in for its legal operator. |
| Included | 2 | Division 47 or motor parts retail (45320), with an exact retail directory number match. |
| Pending | 469,421 | Same explicit retail codes, awaiting representation and operator review. |
| Unresolved | 41,248 | 41,132 with vehicle sales (45111, 45112, 45190) or motorcycles (45400) where retail cannot be isolated, then 116 with legacy codes only as evidence of possible retail. |
| Excluded activity | 51,225 | Only motor repair (45200) or parts wholesale (45310) matched the screen. |
| **Candidates** | **561,896** | Each company number has one decision. |

Division 47 includes automotive fuel, pharmacies, stalls and markets (478xx),
internet **or** mail order (47910, 202,097 registrations) and other non-store
sales (47990). The internet share cannot be separated. A web portal, shop name
or wholesale code alone does not establish retail. An explicit retail code wins
over ambiguous or unrelated activities. 74,173 registrations declared it only
after the first slot and 136,210 also declared a code outside the explicit
retail set. A repeated code counts once per number. Code counts overlap and
membership in other sectors is preserved.

The [directory at the baseline revision](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/blob/3e83b15e1676b82aa5cea77f8e8cb093c46e3fba/internal/dashboard/directory.json)
links Tesco to [Tesco Stores Limited](https://find-and-update.company-information.service.gov.uk/company/00519500)
(`ch-00519500`) and Sainsbury's to [Sainsbury's Supermarkets Ltd](https://find-and-update.company-information.service.gov.uk/company/03261722)
(`ch-03261722`). Both declare 47110. A brand, franchise, parent or sibling
cannot confer representation on another number. Stores and branches are not
separate operators. A directory ID missing from the screen is recorded as
`outside_frame` and never added to the candidate total.

The release covers registrations across UK jurisdictions without a size or
legal-form filter. It cannot locate trading activity by nation. It can miss
overseas sellers, branches without qualifying operator filings, sole traders,
ordinary partnerships and other traders outside Companies House. Active status
does not establish trading. Missing, broad or outdated declarations can omit
retailers or include non-traders.

## Reproduce and compare

Use Python 3.11+ from the repository root. Put every original dated
`BasicCompanyData-YYYY-MM-DD-partN_M.zip` in a local input directory.
Retain the original archives privately because the publisher may replace them.
Use a new output folder for each run.

```sh
python -B -m unittest discover -s registers/retail
python -B registers/retail/refresh.py work/input work/dec --day 2026-12-12
```

The pinned run checks the complete evidence and manifest including the hash
of the sorted `candidates.csv` (UTF-8, LF). This local file contains only
prefixed IDs, decisions, reasons and four code slots. Leading zeros survive.
Part 1 has one split record before its final three fields. The reader rejoins
that shape, rejects other field count errors and fails on missing parts,
duplicate candidate IDs or unknown current division 45/47 codes.
An unavailable release leaves a gap. Do not treat a failed refresh as zero.

For a new release replace the placeholders below with its date and paths.
Use the same rules for both months and review changes to directory membership.

```sh
python -B registers/retail/refresh.py INPUT NEW_OUTPUT --day YYYY-MM-DD --previous work/dec
```

The script checks the previous extract hash and date. `comparison.json` flags
nonconsecutive months. `changes.csv` shows arrivals, departures and changes
to decisions or code slots by ID. Leaving the frame does not prove closure.
There is no earlier extract for this baseline. Omitting the previous folder
reports unavailable changes. A release over 45 days old triggers a warning.
Review counts, gaps, code changes and hashes before updating the compact
JSON files and this note together. Keep ZIPs and generated CSVs out of Git.
