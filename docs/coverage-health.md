# Health bodies and government departments

The [12 December 2026 snapshot](../data/coverage/health.json) records 285 eligible
organisations across two sectors. Of these, 233 have assessment records and 52
await register review. An assessment can have an unknown result. The 85 excluded
records stay visible for audit. None of the pending or excluded records adds a
collection target.

| Administrative list | Assessed | Pending | Excluded records |
| --- | ---: | ---: | ---: |
| England, NHS trusts without foundation status | 61 | 0 | 29 |
| England, NHS foundation trusts | 138 | 0 | 16 |
| Scotland, territorial boards | 0 | 14 | 0 |
| Scotland, other national health bodies | 0 | 8 | 2 |
| Wales, local health boards | 0 | 7 | 0 |
| Wales, NHS trusts | 0 | 3 | 0 |
| Wales, special health authorities | 0 | 2 | 1 |
| Northern Ireland, Health and Social Care trusts | 0 | 6 | 0 |
| UK ministerial departments | 23 | 0 | 33 |
| UK non-ministerial departments | 11 | 9 | 4 |
| Scottish Government | 0 | 1 | 0 |
| Welsh Government | 0 | 1 | 0 |
| Northern Ireland Executive | 0 | 1 | 0 |

The review date applies to each row. A complete source list gives a denominator
only for its stated scope. The health lists have different responsibilities and
legal forms. The existing sector key `nhs-trusts` groups them for reporting.
Individual hospitals, GP practices and commissioning bodies outside these lists
are outside the comparison.

## Reproduce the health lists

* **England.** Fetch [active NHS Organisation Data Service (ODS) trusts](https://directory.spineservices.nhs.uk/ORD/2-0-0/organisations?PrimaryRoleId=RO197&Status=Active&Limit=1000).
  Check the response is below the limit. Follow each of the 247 individual ODS
  records using its code. Use the country field and the organisation's legal
  end date. Of 244 English entries, 45 had already legally ended even though
  the list marked them active. Record each date. Split by the active
  [foundation trust role RO57](https://directory.spineservices.nhs.uk/ORD/2-0-0/roles/RO57).
  Match the remaining 199 by code to the [trust register](../data/organisations/nhs-trusts.json).
  Keep the three Welsh codes in Wales only.
* **Scotland.** Use the [health bodies directory](https://www.gov.scot/publications/national-public-bodies-directory/pages/health-bodies/)
  updated 2 October 2026. Keep the 14 territorial boards separate from the eight
  other national bodies, which include a commission. The update on 8 May
  removed two entries and added Public Services Delivery Scotland. The
  [proposed two-board reform](https://www.gov.scot/publications/letter-to-healthcare-leaders-01092026/)
  has yet to replace the directory entries.
* **Wales.** Use the [Welsh Government overview](https://www.gov.wales/nhs-wales-health-boards-and-trusts)
  updated 26 November 2026 and its [accountability review, page 8](https://www.gov.wales/sites/default/files/publications/2025-01/ministerial-advisory-group-nhs-wales-accountability-review.pdf#page=8).
  Count the two special health authorities separately. Exclude the shared
  services partnership hosted by Velindre. Match the [Welsh names](https://www.llyw.cymru/arolwg-ar-gyfer-cadeiryddion-cyrff-cyhoeddus-yng-nghymru-hysbysiad-preifatrwydd)
  to the same identities below. The ambulance trust also uses the University title.
* **Northern Ireland.** Include all six [Health and Social Care trusts](https://www.nidirect.gov.uk/contacts/health-and-social-care-trusts),
  including the regional ambulance service.

| Snapshot ID | Welsh name |
| --- | --- |
| wales-aneurin-bevan | Bwrdd Iechyd Prifysgol Aneurin Bevan |
| wales-betsi-cadwaladr | Bwrdd Iechyd Prifysgol Betsi Cadwaladr |
| wales-cardiff-vale | Bwrdd Iechyd Prifysgol Caerdydd a’r Fro |
| wales-cwm-taf-morgannwg | Bwrdd Iechyd Prifysgol Cwm Taf Morgannwg |
| wales-hywel-dda | Bwrdd Iechyd Prifysgol Hywel Dda |
| wales-powys | Bwrdd Iechyd Addysgu Powys |
| wales-swansea-bay | Bwrdd Iechyd Prifysgol Bae Abertawe |
| ods-rqf | Ymddiriedolaeth GIG Prifysgol Felindre |
| ods-rt4 | Ymddiriedolaeth Brifysgol GIG Gwasanaethau Ambiwlans Cymru |
| ods-ryt | Ymddiriedolaeth GIG Iechyd Cyhoeddus Cymru |
| wales-heiw | Addysg a Gwella Iechyd Cymru |
| wales-dhcw | Iechyd a Gofal Digidol Cymru |

## Reproduce the government lists

Follow every page of the [GOV.UK organisations API](https://www.gov.uk/api/organisations)
and check the unique identifiers against the reported total. The review found
1,274 records over 64 pages. Select the ministerial and non-ministerial department
formats. Match the 34 live slugs to the [department register](../data/organisations/central-government.json).
Nine further non-ministerial departments have GOV.UK status `exempt` and await
review. The 37 closed departmental listings include historic names and former
devolved departments. These exclusions describe source records only.

The UK category records the government the department belongs to. Its services
can have a narrower remit. Keep the Scotland, Wales and Northern Ireland Offices
in this category. Use the separate `Devolved government` format to identify
[three national executives](https://www.gov.uk/government/publications/devolution-guidance-for-civil-servants/devolution-guidance-for-civil-servants).
All three have status `exempt`. England has no equivalent devolved executive.
Internal directorates, legislatures, executive agencies and other formats are
outside this scope.

## Updating

Use the lower-case ODS code after `ods-` and GOV.UK slug after `govuk-`.
Other IDs are local keys. Preserve them through spelling changes and review
successors separately. Record new gaps as pending. Check exclusions again,
update the review dates and totals and run the offline checks from the project
root with `python3 -B -m unittest scripts.test_health`. Git retains earlier
snapshots. The checks do not refresh the official lists.
