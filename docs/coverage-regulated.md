# Insurer and electricity supplier review

Reviewed 12 December 2026. The [membership file](../data/coverage/regulated.json) records decisions about eligibility and existing [directory entries](../internal/dashboard/directory.json). It adds no assessment or collection targets. See also the [36 council assessment decisions](council-assessment-review.md).

| Source population | As of | Eligible names | Website only | Pending | Excluded from insurer cohort |
| --- | --- | ---: | ---: | ---: | ---: |
| UK-incorporated insurers | 1 Dec 2026 | 272 | 2 | 270 | 225 |
| Great Britain electricity suppliers | 30 Sep 2026 | At least 106 | 2 | 104 named | — |
| Northern Ireland supply list | 12 Dec 2026 | 20 | 0 | 20 | — |

A pending firm qualifies for the named population but still needs review before a website can be listed. A website entry establishes identity and a published address. Service scope, control and readiness remain unassessed for every firm here. A complete source count applies only to the defined list on its stated date. These lists cannot establish a current count of firms taking new business.

## Insurance

Use the [Prudential Regulation Authority (PRA) list](https://www.bankofengland.co.uk/prudential-regulation/authorisations/which-firms-does-the-pra-regulate) and its [December CSV](https://www.bankofengland.co.uk/-/media/boe/files/prudential-regulation/authorisations/which-firms-does-the-pra-regulate/2026/insurers-list-2612.csv). The PRA advises checking the Financial Services Register for up-to-date authorisation.

Use the CSV for the count. On the review date the HTML tables omitted the final three firms in each of the first four CSV sections. The UK table ended at Westfield and omitted Wren, Xitus and Zurich Assurance. Keep all three in scope.

Count each firm reference number (FRN) once in the UK-incorporated insurance section. Ignore continuation lines for additional regulated activities. Retain closed books and run-off firms in this section because the list establishes authorisation regardless of new sales. Count group subsidiaries separately. All 497 FRNs are accounted for. Exclude the other sections as follows.

| Section | Excluded | Reason |
| --- | ---: | --- |
| UK branches of overseas insurers | 123 | Incorporated outside the UK |
| Gibraltar insurers | 54 | Branch or service permissions outside the incorporation rule |
| European Economic Area supervised run-off | 45 | Overseas branches running down existing contracts |
| Insurance special purpose vehicles | 3 | Authorised for risk transformation |

The only directory matches by unique legal name, ignoring case, are Allianz Insurance Plc (FRN 121849, company 00084638) and Aviva Insurance Limited (FRN 202153, SC002116). The CSV does not supply company numbers. Retain the directory’s evidence for these numbers. Do not transfer a match to a similarly named affiliate.

## Electricity supply

### Great Britain

Use pages 23–27 of the [Ofgem list](https://www.ofgem.gov.uk/sites/default/files/2026-06/List%20of%20all%20electricity%20licensees%20including%20suppliers.pdf). Use the date printed on the pages. The [publication page](https://www.ofgem.gov.uk/data/list-all-electricity-licensees-including-suppliers) records the update on 8 October. Ofgem describes this as an informal list.

Select electricity supply rows only. There are 62 named domestic and non-domestic licensees and 44 additional non-domestic licensees. Page 25 also has a non-domestic label with no holder or number between Yu Energy Retail and E.ON UK. Until clarified, leave the total uncertain and give no percentage. Exclude generation, networks, system operation, interconnection and metering unless the same party also holds a supply licence. Water and gas are outside this review.

Keep company numbers as text, including leading zeros. Match EDF Energy Customers (02228297) and Octopus Energy (09263424) by number and legal name. Both Octopus Energy Operations companies have different numbers. Leave their websites pending.

Preserve the Ofgem spelling for [Versa Energy](https://find-and-update.company-information.service.gov.uk/company/10872509), where the suffix appears as LTDY. Use a local key for the Nuclear Decommissioning Authority because Ofgem gives no number. Keep Eneco’s number separate until its jurisdiction is confirmed. Foreign registration and branch numbers identify records in this list. Recheck jurisdiction and, for German HRB numbers, the registry court before matching a number alone across lists.

### Northern Ireland

Use only the 20 entries headed Supply Licences on the [Utility Regulator page](https://www.uregni.gov.uk/electricity-licences) on the review date. No common effective date is stated. Exclude separate demand-side, generation and network categories. Read the cover, footnotes and grant terms of each linked licence alongside the [licence modification decision, page 1](https://www.uregni.gov.uk/files/uregni/documents/2025-09/Electricity%20Article%2014%20Decision%20-260925%20final.pdf#page=1) for identification. The older decision supplies numbers only where the identities reconcile.

- Click Energy is Project Plug, and Electric Ireland is ESB Independent Energy (NI). Keep the separately licensed Electricity Supply Board under a local key. LCC Power and LCC Group are two licensees trading as Go Power.
- Companies House confirms the earlier names for [TTEP Ballylumford Power](https://find-and-update.company-information.service.gov.uk/company/NI026040), [Perigus Energy Green NI](https://find-and-update.company-information.service.gov.uk/company/NI636379) and [Power NI Energy](https://find-and-update.company-information.service.gov.uk/company/NI027394). Retain one identity through each name change.
- Use the decision’s number for [SSE Airtricity Energy Supply (NI)](https://find-and-update.company-information.service.gov.uk/company/NI041956). The licence title omits the territorial suffix.
- Statkraft Markets GmbH appears under HRB37885 in both jurisdictions. Preserve both memberships with the same identifier. Count the company once in any combined view. There are 125 distinct named suppliers across these two dated lists.

## Repeat the checks

Run `python3 -B -m unittest scripts.test_regulated` from the repository root. The tests check the dated membership, the four directory links, exclusions, overlaps and council decisions without contacting any website.

For a new snapshot, record the dates and compare each source section with the prior identifiers and names. Reconcile exceptions and changes with the underlying licences or company register before updating the tests. Keep the prior snapshot in version control.

### 1 January 2027 source recheck

The Ofgem publication page still lists the same sole electricity PDF and an
8 October 2026 page update. A direct download on 1 January was 435,495 bytes
and its SHA-256 matched the original digest below exactly. The PDF still
states 30 September 2026 on its pages. This verifies the existing source,
not a new snapshot: keep its 106 named supplier rows, one gap and effective
date. The source was 93 days old; the monthly review correctly flags it as
stale. Do not reset `as_of` to the retrieval or review date. Check for a
new dated list or a separately reviewed, equivalent official release.

The PDF points to `licensing@ofgem.gov.uk` for queries. Ofgem's electronic
public register is a searchable collection of licence documents, not a
verified current holder list. Its [user guide, page 3](https://epr.ofgem.gov.uk/Content/ePR%20User%20Guide.pdf#page=3)
warns that documents covering multiple licence types may associate a company
with a type it does not actually hold. Do not count search labels as current
supply eligibility. No replacement dated list was identified on this check.

The SHA-256 digests of the original downloads for this review are below. The two electricity sources may change at the same URLs.

| File | SHA-256 |
| --- | --- |
| PRA CSV | `95f78142c154164254f14bb376f899c1cf3e48161eb138e9782e8cd376afb7dc` |
| Ofgem PDF | `9401f0a40cce3ffd2666f407bf9ae3739c0c574a96b62a9d0df0f0dd14693e81` |
| Utility Regulator HTML | `b0efc35f47352d41caf728c932da41f533d407aa9d676941833961d7767bc9ac` |

Contains public sector information licensed under the [Open Government Licence v3.0](https://www.nationalarchives.gov.uk/doc/open-government-licence/version/3/).
