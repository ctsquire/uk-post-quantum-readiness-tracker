# Pharmaceuticals register · 13 December 2026

**The UK sector denominator is unknown.** This review covers identifiable manufacturing
and import authorisations, human wholesale licences and declared medicinal manufacturing
activities. Research businesses that develop medicines without manufacturing them can
fall outside all three sources. An authorisation can cover import, testing or packaging.
A declared industry code alone does not establish current production.

[Review records](review.csv) · [Counts and source fingerprints](manifest.json) · [Input dates and links](inputs.json)

| Decision | Records | Rule, applied in order |
| --- | ---: | --- |
| Unresolved | 38 | Hold a missing number, conflicting holder names, ambiguous identity or non-active company match for review. |
| Included | 2 | Manufacturing evidence and the same company number in the existing Pharmaceuticals website directory. |
| Pending | 2,083 | Other records with a manufacturing category or active medicinal manufacturing code. Review actual activity and legal identity before adding to the directory. |
| Excluded | 1,402 | Wholesale evidence alone. Exclusion applies to this screen and may change with better evidence. |
| **Total** | **3,525** | Distinct screening records, including unresolved references. |

These decisions concern representation in the [directory](../../internal/dashboard/directory.json).
They say nothing about website visits, assessment results or readiness. No hosts are selected.
Glaxo Operations UK Limited (`00711851`) has code 21200 and matches MHRA reference 4.
AstraZeneca plc (`02723534`) has both selected codes. Its inclusion uses those codes alone.
AstraZeneca UK Limited's licences stay with the separate holder. NHS bodies, universities,
retailers and other sectors can also appear here. Do not add sector counts together.

## What was reconciled

The Medicines and Healthcare products Regulatory Agency (MHRA) provides two kinds of
evidence. We read all rows of each available file below. The dates differ, so membership
in one release alone does not establish a new or cancelled licence.

| Source | Snapshot | Evidence |
| --- | --- | --- |
| [MHRA-GMDP manufacturing and import](https://cms.mhra.gov.uk/mhra/mia) | 12 Dec | 522 records with 682 site mentions. 314 human MIA, 186 investigational MIA(IMP), 21 veterinary ManA and one human record marked “UK No Data Found” in the number field. |
| [MHRA-GMDP wholesale](https://cms.mhra.gov.uk/mhra/wda) | 12 Dec | 1,746 records with 2,882 site mentions. Three repeated references leave 1,743 numbers. |
| [Human wholesale sites](https://www.gov.uk/government/publications/human-and-veterinary-medicines-register-of-licensed-wholesale-distribution-sites) | 4 Dec | 5,137 WDA(H) licence/site pairs across 1,742 numbers and 2,857 site IDs. 421 empty rows ignored. Third-party flag Yes on 2,264 rows. Blank or Null flags are unknown. |
| [Manufacturing specials sites](https://www.gov.uk/government/publications/human-and-veterinary-medicines-register-of-licensed-manufacturing-sites) | 4 Dec | Veterinary MANSA has 29 rows, 28 distinct licence/site pairs, 15 numbers and 26 site IDs. The page listed the key and MANSA only. Human specials (MS) remain a gap. |
| [Companies House basic data](https://download.companieshouse.gov.uk/en_output.html) | 12 Dec | 5,696,130 records across all seven ZIPs. 1,830 active companies and 168 other statuses declare a selected code. |

The frame includes UK-issued authorisations across the four nations without restricting
legal form. It does not establish place of production, UK incorporation or nationwide
coverage. Veterinary wholesale, separate ingredient registrations, overseas production,
unlicensed activities and development-only businesses are not systematically covered.
The monthly lists do not substitute for checking current licence validity.

### Identity and overlap

* Keep identifiers as text, including leading zeros. Use the numeric part of the MHRA
  reference as a holder bucket across categories. Keep every category and contributing
  feed. The wholesale publication describes the company and site numbers separately.
  A bucket is provisional because a reference is not a Companies House number.
  Never match on site names, addresses, brands or parent groups. Site mentions in the
  spreadsheets have no site IDs. Only the CSVs support distinct site counts.
* Screen all four Standard Industrial Classification (SIC) fields for 21100 (basic
  pharmaceutical products) and 21200 (pharmaceutical preparations). Only exact
  `Active` status enters through this route. Count each company number once. One
  split record in part 1 required joining a continuation with an empty first field.
* For a possible link, uppercase the full holder and company names, collapse whitespace
  and expand final LTD or LTD. to LIMITED. Only a unique name on both sides with an
  active match gets a provisional company link. Unmatched MHRA holders keep an
  `mhra-` key. Linked companies and SIC-only records use `ch-`. A missing licence
  gets a provisional `missing-` key from the first 16 hex characters of the normalised
  name's SHA-256. A name change can change that key.
* There are 14 name conflicts under a number, two ambiguous company matches, 21
  non-active matches and one missing number. The script also checks for a shared name
  across numbers. Unresolved references stay separate from independent SIC candidates.
  Unrecognised variants can therefore overcount entities. Even a unique name match
  requires confirmation before relying on it as proof of identity.
* Of 1,749 wholesale numbers, seven appear only in the spreadsheet and six only in
  the site list. Of 409 numbered manufacturing holders, 234 also appear in wholesale.
  This gives 1,924 numbered buckets plus one missing reference. There are 1,501
  provisional active company links, including 230 of the SIC companies. The union is
  1,925 + 1,830 − 230 = 3,525.

## Repeat or compare a month

Use Python 3.11+ and the standard library. From the repository root, run the offline tests.

```sh
python -B -m unittest discover -s registers/pharmaceuticals -v
```

1. Keep inputs and extracts outside version control. Under `work/mhra` save the two
   **unfiltered** Download exports as `mia.xlsx` and `wda.xlsx`. Save the monthly
   site CSVs as `wda.csv`, `mansa.csv` and, if published, `ms.csv`. Save all matching
   Companies House ZIPs with original filenames under `work/ch`. The manifest gives
   direct URLs, dates and raw SHA-256 values. Live exports change. Historical replay
   needs retained copies with the recorded hashes and the same directory revision.
2. For a new month copy `inputs.json` to `work/inputs.json`, update dates and asset
   URLs, and check the manufacturing page again. Supply an MS object like MANSA and
   remove `ms_gap` when available. Otherwise set `ms` to null and explain the gap.
   Check for new categories and publication changes. Do not silently carry forward
   an older file. For the pinned inputs omit `--inputs`.
3. Run into a new folder. The previous baseline defaults to this committed directory.
   For a monthly run point `--previous` at the last local output folder instead.

```sh
python -B registers/pharmaceuticals/refresh.py work/mhra work/ch work/new --inputs work/inputs.json
```

4. Review `changes.csv` for additions, removals and changes in the review fields.
   A link gained or lost can appear as a key replacement. Check the MHRA number
   before interpreting changes. With prior local extracts, `changes-sites.csv` and
   `changes-authorisations.csv` compare row multiplicities, including site IDs,
   third-party flags, authorisation dates and site mention counts. Name or address
   changes alone may not surface. Compare source hashes and investigate discrepancies.
   The script reports missing prior extracts, rejects missing required inputs, checks
   spreadsheet totals and ZIP part sequences, and exits unsuccessfully for source
   dates over 45 days old. For historical replay use `--check-date 2026-12-13`.
5. After review update the small evidence files, inputs, tests and documentation
   together. Keep raw files and site-level extracts local. A refresh never enrols
   candidates or rewrites historical observations.
