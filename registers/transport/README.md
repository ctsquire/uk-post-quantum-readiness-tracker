# Transport register review, 13 December 2026

**One of 56,136 candidate records matches the transport website directory.** British Airways plc (01777777) has a website entry only. There are 53,339 pending, 726 excluded and 2,070 unresolved. The UK transport population and readiness rate remain unknown. This review changes no assessment, directory entry or collection target.

## What counts

Count each linked company number once, preserving prefixes and leading zeros. Keep an unresolved road licence or rail heading under its own source identifier until the link is reviewed. These records could refer to the same organisation as another candidate. The numbers describe distinct review records, so do not use them as an estimate of distinct operators.

| Source | Records entering the union | Decision |
| --- | ---: | --- |
| [Civil Aviation Authority (CAA)](../../docs/coverage-airlines.md) | 87 | Rechecked all 22 Type A and 64 Type B headings and one Air Transport exclusion against the [reviewed IDs](../../data/coverage/airlines.json). |
| [Office of Rail and Road (ORR)](https://www.orr.gov.uk/rail/access-and-licences/operator-licences-and-exemptions/current-licences) | 76 | All four GB company indexes. [Rail links](rail.csv) give 72 company matches and four unresolved headings. |
| [Driver and Vehicle Standards Agency (DVSA)](https://www.data.gov.uk/dataset/2a67d1ee-8f1b-43a3-8bc6-e8772d162a3c/traffic-commissioners-goods-and-public-service-vehicle-operator-license-records) | 47,892 | All eight GB areas. 45,826 companies and 2,066 unresolved licences. |
| [Companies House monthly snapshot](https://download.companieshouse.gov.uk/en_output.html) | 8,318 | All seven parts dated 12 December, 5,696,130 rows. 7,596 active companies declaring selected activities and 722 with other statuses. |
| [Translink legal information](https://www.translink.co.uk/legal-information) | 7 | All seven numbered subsidiaries listed by the Northern Ireland group. Four also pass the activity screen. Three declare dormant company code 99999 and are excluded. |
| Total before overlaps | 56,380 | Merging by company number removes 244 extra memberships. |

The [manifest](manifest.json) records individual source URLs, dates, SHA-256 fingerprints and membership counts. HTML and DVSA dates are retrieval dates. They do not establish a common effective date. Counts by role, code or licence prefix overlap. For example, two CAA companies hold GB road licences. One Translink subsidiary appears in all three of the road, activity and subsidiary lists.

A match to any eligible cohort takes precedence over an exclusion in another. **Included** requires the same company number in the transport directory. **Pending** means eligible and awaiting review. **Excluded** covers Aurigny (Air Transport only), the 722 non-Active status records and three subsidiaries without selected activities. **Unresolved** keeps uncertain identities separate. None of these states represents a measurement.

### Operator identities

- The directory's easyJet Airline Company Limited (03034606) falls outside this frame. EasyJet UK Limited (10886978) holds the licence and remains pending. BA Cityflyer and BA Euroflyer likewise retain separate records. The CAA page hash still matches the 12 December review.
- ORR roles come from document labels under each heading, including statements of national regulatory provisions. There are 47 passenger and 13 freight headings. A non-passenger licence alone does not establish freight activity. Retain network, depot and station roles too. This index indicates permissions and can lag the [definitive register](https://www.orr.gov.uk/public-register). It cannot establish current service or cover exempt operators.
- For rail, review current company names against Companies House, allowing case, punctuation, spacing, ampersand/and, Ltd/Limited, initial The and Co/Company. Recheck the selected active number on refresh. Babcock Rail and Glasgow Prestwick International Airport lacked exact current matches. Transport for Greater Manchester and Tyne & Wear Passenger Transport Executive require public body checks. Do not infer a company from a similar name. Use the heading, never a trading name such as Lumo.
- For GB road, collapse 179,643 rows by licence number to 68,902 licences. Retain 53,624 marked `lsts_valid` for Limited Company or Limited Liability Partnership. Other forms (including sole traders), suspended and curtailed licences are outside the candidate frame. Match the exact registration number to an Active record and check the name as for rail without dropping The or expanding Co. Keep 411 unmatched numbers, 723 other statuses and 932 name differences for review at licence level. No zero padding or group substitution. O and P indicate goods and public service vehicle licences respectively.

### Geography and activity

Use all four [Standard Industrial Classification (SIC)](https://resources.companieshouse.gov.uk/sic/) fields. Require status exactly Active for eligibility. The following screens cover company declarations only.

- Across the UK use 50100 and 50200 for sea and coastal passenger and freight, 52220 for water transport support, 52211 and 52212 for rail terminals and station facilities and 52213 for bus and coach station facilities. Water support can include non-port services. Inland carriers, airports and highway authorities have no dedicated screen here.
- For Northern Ireland company and LLP prefixes NI and NC also use 49100, 49200 and 49311 for passenger and freight rail, 49319 and 49390 for other passenger land transport and 49410 for road freight. Registration does not establish operating geography. The Translink list independently checks group membership only. It gives no licence evidence and the parent is outside the numbered list. GB licensing data does not cover NI. There is no all-operator NI licence denominator here.

Self-reported codes may be missing, out of date or secondary. These sources miss some unincorporated businesses, public bodies and overseas operators. A pending candidate needs individual review before any further action.

## Reproduce and compare

Use Python 3.11+ from the repository root. Keep source files and generated extracts private under ignored `work/`. The original road files include individual details. Retain only the manifest and reviewed links in Git.

1. Save each manifest URL as raw bytes. Use `caa.html`, `a-e.html`, `f-j.html`, `k-r.html`, `s-z.html` and `translink.html`. Use the eight original DVSA CSV filenames with spaces. Keep the Companies House ZIPs under their original filenames in a separate directory. Verify that the publisher indexes still list the same sections and areas. The CSV reader rejoins short Companies House rows only with an empty first field on the continuation and checks the final width.
2. Run the offline checks and replay the pinned inputs into a new directory.

```sh
python -B -m unittest discover -s registers/transport
python -B -m unittest scripts.test_airlines
python -B registers/transport/refresh.py work/dec work/ch work/dec-result --snapshot 2026-12-12 --retrieved 2026-12-13 --verify
```

3. Each month download fresh copies and use the actual snapshot and retrieval dates. For example, if these are the January dates, run

```sh
python -B registers/transport/refresh.py work/jan work/ch work/jan-result --snapshot 2027-01-09 --retrieved 2027-01-10 --previous work/dec-result
```

The script regenerates the manifest and a local `candidates.json` mapping IDs to state and evidence tags. The fingerprint hashes compact sorted-key JSON. Comparison checks the previous fingerprint and writes old/new pairs for additions, removals and changed evidence to `changes.json`. A missing side is null. Check unchanged source warnings, unresolved links, status changes and all new headings before accepting an update. Source files can rotate at the same URLs. Archive each local result for the next comparison. If the old inputs and result are unavailable, use `--baseline` in place of `--previous work/dec-result` and report the missing comparison.

Missing inputs or stale dates fail the run. The local freshness rule allows 45 days between snapshot and retrieval and, outside historical verification, between retrieval and today. A supplied date cannot guarantee a publisher refreshed its data. Review changed CAA headings through the existing airline process and changed ORR headings in `rail.csv` before rerunning. Preserve the last reviewed manifest if a source is unavailable and flag the gap. Never treat missing data as zero coverage.
