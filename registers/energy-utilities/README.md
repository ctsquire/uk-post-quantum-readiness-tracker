# Energy and utilities

On 13 December 2026, **423 selected rows give 349 distinct review candidates**. Two already have entries in the sector directory, 345 await review, none were excluded after selection and two remain unresolved. One is a blank row. The UK population and coverage percentage are unknown.

[Memberships](memberships.csv) preserves the regulator label, role, printed identifier and reviewed key for each row. Read every column as text. The [manifest](manifest.json) lists download URLs, dates, SHA-256 fingerprints and counts. The sources describe administrative records. A holder may be inactive. Nothing here enrols an organisation, supplies a collection target or assigns a readiness result.

## What was counted

| Selected roles | Source rows | Distinct candidates within row |
| --- | ---: | ---: |
| Electricity supply | 107 GB + 20 NI | 125 named + 1 gap |
| Gas supply | 86 GB + 22 NI | 103 |
| Electricity networks and system operation | 96 GB + 5 NI | 98 |
| Gas networks | 28 GB + 7 NI | 33 |
| Water | 25 England + 3 Wales + 23 Scotland + 1 NI | 49 |

Sixty keys occur in both supply groups. Count each key once across all roles. No other groups overlap in this snapshot. Retain separate source rows even for repeated roles. The candidate frame starts **after** selecting the sections below, so other licence types do not inflate the excluded count.

- **Included** requires a represented legal entity in the [sector directory](../../internal/dashboard/directory.json). Only EDF Energy Customers (02228297) and Octopus Energy (09263424) match. Neither Octopus Energy Operations company inherits that link.
- **Pending** means a named in-scope holder or operator still needs directory review. A local key may identify a listing without establishing a company number.
- **Unresolved** takes precedence where the holder is missing or the existing supplier review explicitly leaves a jurisdiction in question. Preserve the page 25 blank between Yu Energy Retail and E.ON UK as a gap and keep Eneco Energy Trade BV under its Ofgem key. Never assume 30167836 is a UK number.
- **Excluded** would require a recorded negative decision on a selected candidate. No such decision was made. Duplicate memberships are evidence for one candidate.

## Selection and identity decisions

**Great Britain.** Use the 30 September 2026 informal Ofgem [electricity](https://www.ofgem.gov.uk/data/list-all-electricity-licensees-including-suppliers) and [gas](https://www.ofgem.gov.uk/data/list-all-gas-licensees-including-suppliers) lists. Keys `gbe` and `gbg` distinguish the two. The role `dual` means domestic and non-domestic permission for that fuel. There are 62 electricity and 46 gas rows. The `business` role covers 44 named electricity holders, the gap and 35 gas holders. Include all five private network gas suppliers, even public bodies. Count all distribution and transmission sections, independent operators, interconnectors and the electricity system operator. Exclude generation, shipper licences, metering and wholesale trading registrations. GB REMIT and Companies House activity codes do not establish supply eligibility.

**Northern Ireland.** Use the Utility Regulator pages on the retrieval date. The [earlier electricity review](../../docs/coverage-regulated.md) explains names, numbers and licence decisions. Check both electricity ID sets against [regulated.json](../../data/coverage/regulated.json). The fresh NI HTML has a different file hash and the same 20 supply listings. Statkraft Markets GmbH (HRB37885) is the sole supply overlap between the two electricity lists. Under Other types of licence, take the five named network entries. Keep both NIE Networks roles. Moyle and [TI LirIC](https://www.uregni.gov.uk/news-centre/grant-electricity-transmission-licence-ti-liric-limited) also appear as GB interconnectors. Omit the generic licence, market operation, generation and demand-side units.

Use Current gas licence holders, including all seven conveyance entries and 22 supply entries. Exclude storage and avoid recounting names in explanatory text. Firmus holds two area entries. The four supporting licence PDFs in the manifest identify Electric Ireland as ESB Independent Energy (NI), ESB as the separate Electricity Supply Board, EP Commodities as 03437680 and Go Power as LCC Group following assignment from LCC Power on 1 October 2016. Both LCC companies retain electricity memberships. Keep Energia's NI and other customer solutions companies separate. The gas supply overlaps with GB are British Gas Trading, Ceres Energy, Flogas Enterprise Solutions (Irish 376223) and SSE Energy Supply. Premier Transmission and GNI (UK) also have GB interconnector entries.

**Identifiers.** Use `ch-` for UK register records including branches, `ie-` for reviewed Irish numbers and `de-` for German HRB references. Confirm name and registry court before any new HRB match. Other source keys are persistent local identifiers. Do not regenerate them from changed labels or merge on a trading name. Use Companies House only for identity checks, with no status or activity filter. Its seven ZIPs are supporting evidence, outside the population. Compare CompanyName and CompanyNumber as text. Ofgem abbreviates or misspells names including 13901266 (Independent Distribution Connection Specialists), 09075537 (National Grid Viking Link), 10872509 (Versa Energy) and 08246810 (Yü Energy Retail). Preserve those printed labels. Restore missing leading zeros only on checked gas records 02668566, 04683805, 05210198 and 00953066. Camden's printed 3 and the printed value none are not company numbers.

**Water.** This combines different types of regulator evidence. It cannot give a uniform UK licence total.

- England and Wales use all company rows in the Drinking Water Inspectorate (DWI) 2025 Annex A tables, by country of testing. These are reporting areas, not necessarily separate undertakers. Use the England key for ICW and the Wales key for AWI, MTX and MUA missing from the England legend. The legend alone does not qualify an entry. Count CAM with SST under South Staffordshire Water following the [Cambridge area transfer](https://www.ofwat.gov.uk/wp-content/uploads/2015/10/lic_lic_sst.pdf#page=158). Count BRL with SWB under South West Water following the [Bristol transfer](https://www.ofwat.gov.uk/wp-content/uploads/2022/08/SSW_Final_Decision_Document.pdf#page=4). The keys identify the operators, not the predecessor companies. Ofwat's live licence page returned a browser check. These annual tables do not enumerate all appointments, retailers, sewerage-only firms or later entrants.
- Scotland uses the Water Industry Commission for Scotland (WICS) active retail register, both pages, and Scottish Water as the network wholesaler. Omit past retailers. Link Veolia Water Projects to DWI code VWP. Keep other retailer names as local keys pending legal identity review.
- Northern Ireland uses the Utility Regulator's NI Water licence. No private supply census is implied.

## Reproduce and compare

Use Python 3.11 or later from this directory. The following offline commands need only the standard library. Choose a writable output location outside the register. The date below replays the historical review.

```sh
python -B -m unittest discover
python -B refresh.py --on 2026-12-13 --output previous.json
python -B refresh.py --previous previous.json --output current.json
```

For a monthly check omit `--on`. A future review or one over 40 days old fails before writing output. This allows a monthly review plus a short delay. It measures review age. Historical publication periods remain visible separately. Compare snapshots from consecutive reviewed revisions. The report lists added, missing and changed keys for candidates and sources. Inspect memberships and statuses in both files. Disappearance alone does not prove closure.

For independent extraction install `pypdf==7.3.1` in a local environment. Save each regulator download under its manifest key with no extra extension. Keep the Companies House ZIPs under their original names. Use the exact bytes for historical replay. Dynamic HTML and replaced downloads can prevent an exact match.

```sh
python -B refresh.py --on 2026-12-13 --inputs INPUT_DIR --companies ZIP_DIR
```

Check the publication pages for replacements before refreshing. The audit checks every file, reports missing or changed hashes and compares selected rows including multiplicity when all files are present. Missing files, extraction errors and differences require review. Inspect new headings, page counts, legal identities and linked licence terms manually even if labels match. Update dates, hashes, selected rows, counts, exceptions and tests together. The membership hash covers UTF-8 CSV with LF line endings. Review any new digest printed on mismatch before accepting it. Coordinate changes to the original supplier cohorts with their maintainer. Retain old snapshots locally or replay the prior revision. Keep downloads and generated JSON out of Git.

Contains public sector information licensed under the [Open Government Licence v3.0](https://www.nationalarchives.gov.uk/doc/open-government-licence/version/3/) where applicable.
