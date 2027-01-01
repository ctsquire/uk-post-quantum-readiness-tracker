# Daily evidence by sector

Open [Sector registers](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/registers.html#daily)
or download [daily.json](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/data/daily.json)
on a release containing this change. The date is the UTC date of the latest
published run. An empty history has a null date. Missing evidence makes no claim
about readiness.

Each publication matches the latest assessment records, website visits and
optional [participant reports](participant-reports.md) by reviewed identifier.
This process does not add websites, send requests to organisations, change the
scanner, or assign new levels. The only optional network access in this step is
to GitHub for registered participants. A new reading requires an observation
from an existing approved source or a participant. The initial participant
register is empty.

## Reading the counts

- **Members** are records accepted for matching using the source-specific rules
  below. They can still be pending representation in the sector directory.
  A declaration or licence is evidence of membership under that rule only.
- **Pending review** is the part of the register's pending count still awaiting
  sufficient eligibility evidence. Excluded and unresolved records are omitted.
- **Assessments** include unknown results. A missing level in an assessment is
  null. An absent assessment has no level field. Preserve the lower-bound flag.
- **Visit links** are approved directory identities. A recorded visit includes
  an inconclusive attempt. A missing history record never becomes a visit.
- **National website coverage** uses the same current directory IDs and exact
  page links as the national index. `recorded_visits` includes
  `inconclusive_visits` and excludes missing records. `distinct_visits` counts
  the recorded IDs that match any approved membership once. The remaining IDs
  appear in `unmatched_visits`. A pilot visit can be in either group.
- **Trading** counts overlapping `source_records` separately from eligible
  companies. Of the pending records, `awaiting_directory` counts those already
  eligible and `pending_review` counts the rest. A missing visit for a listed
  company does not change its directory status.
- **Without a tracker record** counts memberships with neither an assessment
  nor a recorded visit for this run. An optional participant report is separate.
  An empty result list on an offline build means collection was disabled.
- **Unmatched assessments** lists published assessment IDs whose key is not
  yet in a released membership list. This happens when the inventory on main
  gains an organisation before the next release. A new GOV.UK slug with a
  matching register URL still needs a reviewed content ID before it can match.
  Add the key in the next list update. Missing or changed released identities
  and conflicting links stop publication.
- **Skipped participants** lists registered IDs outside the released list for
  that sector. The tracker makes no request for them. These IDs are separate
  from unavailable reports.

Only the top-level totals deduplicate tracker IDs. North London NHS Foundation
Trust appears in two sectors. Its education identifier 10099196 matches the
[OfS list](https://register-api.officeforstudents.org.uk/api/Download/) and
[ODS G6V2S](https://directory.spineservices.nhs.uk/ORD/2-0-0/organisations/G6V2S)
by legal name and headquarters address. The same organisation keeps one
assessment. Company numbers 01471587, 01672070 and 03261722 also appear in
multiple sectors. Never sum memberships as a UK company total.

## Initial membership

The [sector methods](../registers/README.md) identify source editions, selection
rules, gaps and refresh procedures. The starting snapshot is
[revision a1b67e5](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/tree/a1b67e55e41570168c977a0789544d0ac62faa45/registers).
The [index](../data/daily/index.json) records counts, dates and SHA-256 of each
uncompressed ID list with LF endings. The lists contain no network addresses.
Each sector in `daily.json` names its file under `list`, and the published
sector panel links to that file at the release commit. To find every member
counted under `without_tracker_record`, take the IDs on the list with no entry
in `links`, then add the entries that have no `level` and either no visit
status or a `missing` one.

| Sector | Members | Rule for matching |
| --- | ---: | --- |
| Banks and building societies | 150 | Eligible PRA firm reference numbers, reflecting the 1 January 2027 Co-operative Bank transfer decision |
| Central government | 46 | Current department or government content IDs, including the 12 awaiting assessment |
| Health | 239 | Eligible health register keys, including the 40 devolved bodies |
| Commodity trading | 5 | Positive individual filing decisions, including four awaiting a directory entry |
| Education | 474 | Provider evidence with UKPRN or a reviewed local key |
| Energy and utilities | 347 | Identified licence, network or water provider records |
| Insurance | 272 | UK-incorporated insurers by PRA number |
| Local government | 382 | Serving councils by Planning Data or national code |
| Manufacturing | 211,434 | Active declarations in the selected manufacturing divisions, excluding pharmaceuticals. This is a declaration-based population |
| Pharmaceuticals | 2 | Verified manufacturer identities. The other 2,083 still require activity or identity review |
| Professional services | 2 | Verified practice identities. Activity codes alone do not establish service provision |
| Retail | 2 | Reviewed legal operators. The other 469,421 require operator review |
| Technology | 2 | Verified providers. Other activity declarations require role review |
| Telecommunications | 8 | Reviewed operator and service evidence. Ten fixed-only roles still need confirmation |
| Transport | 45,978 | Reviewed CAA, ORR or corporate DVSA licence links. The remaining 7,362 lack this evidence |

Visit keys use exact company numbers or Planning Data IDs. The exceptions are the
two [education](../registers/education/README.md) company links and the two
insurance FRN links in [regulated coverage](../data/coverage/regulated.json).
Glencore UK and easyJet Airline are not substitutes for eligible affiliates.
No matching uses company names, common brands or parent ownership.

## Checking the lists against the evidence

A digest and a matching count cannot reveal one ID swapped for another. Run
`python3 -B -m scripts.membership_evidence` to compare the IDs themselves with
the reviewed decisions stored in `registers` and `data/coverage`. A website in
the pilot sample is not evidence of eligibility and is not used. CI runs it
for every change. It stops on a reviewed ID missing from a list and on a listed
ID without a reviewed decision.

The default check covers every ID in 13 sectors. Manufacturing and transport
come from bulk Companies House and licensing files that are not kept in Git,
so only the separately reviewed members are checked there (2 and 158 IDs),
and easyJet Airline is rejected as outside the transport register. The digest
still pins the rest. Replay those two with the sector's `refresh.py` and the
pinned source files before accepting a change to either list. Then supply both
local candidate extracts to verify every identifier across all 15 sectors:

```sh
python3 -B -m scripts.membership_evidence \
  --manufacturing-extract work/manufacturing/candidates.csv \
  --transport-extract work/transport/candidates.json
```

This offline check verifies each extract's fingerprint and decision counts
against its reviewed manifest before matching exact IDs. Transport includes
only reviewed CAA, ORR or corporate DVSA licence-linked companies, not the
wider activity-screen candidates. Both extracts are required for a full
check. Do not commit bulk source files or extracts; if they are unavailable,
report the partial evidence check rather than claiming full verification.

## Updating the lists

1. Refresh and review the sector evidence. Keep only the approved matching keys
   in `data/daily/<sector>.txt`, one ASCII ID per line in strict ascending order
   with a final newline. Keep leading zeros. For the large manufacturing and
   transport files use gzip with a zero timestamp and no original filename.
2. Update the index with the register date, member count, remaining pending
   review count and SHA-256 of the plain LF text. The two counts must sum to
   included plus pending. Review identifier changes independently. Never turn a
   website entry into an assessment. A new native assessment sector requires
   its own stable identifier mapping and tests in `assessment_keys`.
3. CI builds the report offline. For local verification use a fresh site
   directory. The default command makes no network requests.

```sh
python3 -B -m unittest scripts.test_daily_membership scripts.test_participant_reports scripts.test_daily_publication scripts.test_membership_evidence
python3 -B -m scripts.membership_evidence
go run ./cmd/pqtracker build -raw cmd/pqtracker/testdata/raw -out fresh-site
python3 -B -m scripts.daily_membership fresh-site
python3 -B scripts/check_registers.py fresh-site
```

Pages uses the promoted release for the code, sector lists and matching
exceptions. Promote those changes together. It reads the organisation inventory
and participant registrations at the main commit recorded in the build.
Only publication enables participant collection. Each archived site contains
the exact accepted report statuses and digests. Later refreshes can change
participant availability without modifying raw tracker history.
