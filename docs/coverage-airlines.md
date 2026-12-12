# UK airline operating licence holders

On 12 December 2026, the [Civil Aviation Authority (CAA) list](https://www.caa.co.uk/commercial-industry/airlines/licensing/licence-types/airline-licence-holders/) named **86 UK operating licence holders**. Only British Airways plc already had a website in the directory. The other 85 await website and service review. No holder received a readiness assessment.

| CAA section | Holders | Website only | Pending | Excluded |
| --- | ---: | ---: | ---: | ---: |
| Type A | 22 | 1 | 21 | 0 |
| Type B | 64 | 0 | 64 | 0 |
| Air Transport | 1 | 0 | 0 | 1 |

Count each named Type A or Type B holder once, including charter, cargo, helicopter and air ambulance operators. Ignore the number of routes, permissions and trading names. Aurigny Air Services Limited appears in the separate Air Transport Licence section. It has no entry in either operating licence section and is excluded here.

The [membership file](../data/coverage/airlines.json) uses the date of review because the list gives no common effective date. The count covers these two CAA sections only. It cannot describe every transport company, foreign airline flying to the UK, or business providing services to airlines.

## Reconciling the two existing transport websites

- [British Airways plc](https://find-and-update.company-information.service.gov.uk/company/01777777) matches company 01777777 in the [website directory](../internal/dashboard/directory.json). The identically named [NF002699 record](https://find-and-update.company-information.service.gov.uk/company/NF002699) is closed. BA Cityflyer and BA Euroflyer have their own licences and remain pending.
- The CAA lists [EasyJet UK Limited](https://find-and-update.company-information.service.gov.uk/company/10886978), company 10886978. The directory’s [easyJet Airline Company Limited](https://find-and-update.company-information.service.gov.uk/company/03034606) is company 03034606. Keep its website in a separate sample covering the remaining transport entries from v1.0.1 outside the CAA operating list. This sample has no wider denominator. The licence holder stays pending.

These matches refer to named companies. A group relationship gives no evidence about a subsidiary’s website, mail or control of encryption. No collection addresses were added.

## Repeating the review

1. Read the company headings under each of the three sections on the CAA page. Retain the heading as published, collapsing whitespace. Record any Air Transport exclusions separately from the operating licence count.
2. Search [Companies House](https://find-and-update.company-information.service.gov.uk/) for each legal name before any “t/a” (trading as) suffix. Check candidates after allowing for case, spacing, punctuation and Limited or Ltd. Keep leading zeros and regional prefixes. The portion after `ch-` in a membership identifier gives the lower-case company number. The CAA page supplies names alone, so recheck any changed or ambiguous association before using the number.
3. Review exceptions using the company history. [DHL Air (UK) Limited](https://find-and-update.company-information.service.gov.uk/company/01671114) used the CAA name DHL Air Limited until May 2024. Keep that association under one number. The excluded Aurigny entry uses a local identifier.
4. Compare additions, removals and type changes with the dated file. Review the evidence for any new website separately. Run `python3 -B -m unittest scripts.test_airlines` to check the reviewed membership and both directory decisions offline. Update the pinned sets only after reviewing any changes.

The SHA-256 digest of the CAA HTML downloaded for this review was `4c5bc8cad9870b601449875bb1860e5e7d230e0f4a2d7fc09ce07edeeca4ee54`. The page may change at the same URL. The tests compare the holder names and identifiers independently of the page layout.
