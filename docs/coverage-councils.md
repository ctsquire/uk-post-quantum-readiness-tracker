# Principal councils across the UK

The [12 December 2026 snapshot](../data/coverage/councils.json) accounts for the principal councils delivering local services in each national register. The review date records when we read the source. The source may have been updated earlier.

| Register | Eligible | Website only | Pending service review | Excluded records |
| --- | ---: | ---: | ---: | ---: |
| [England, Planning Data](https://www.planning.data.gov.uk/dataset/local-authority) | 317 | 36 | 281 | 62 |
| [Scotland, mygov.scot](https://www.mygov.scot/contact-local-council) | 32 | 0 | 32 | 0 |
| [Wales, Welsh Government](https://www.gov.wales/local-authority-council-tax-contacts) | 22 | 0 | 22 | 0 |
| [Northern Ireland, nidirect](https://www.nidirect.gov.uk/contacts/local-councils-in-northern-ireland) | 11 | 0 | 11 | 0 |
| UK | 382 | 36 | 346 | 62 |

All four lists have a verified count for this date. The [36 English metropolitan districts](councils.md) have a hand-reviewed website entry. Other principal councils are [enrolled automatically](website-enrolment.md) where Planning Data or Wikidata links their identifier to an official website. No principal council has a full assessment. A pending council needs a separate review of its public services before inclusion. These records supply no evidence of readiness and cannot start collection.

## Counting councils

England has 21 counties, 164 non-metropolitan districts, 63 unitary authorities including the Isles of Scilly, 36 metropolitan districts, 32 London boroughs and the City of London Corporation. This agrees with [the government's breakdown](https://www.gov.uk/guidance/local-government-structure-and-elections), which shows Scilly separately. Counties and districts each count where both operate. We use the Planning Data entity number throughout, including for each website match.

We include a record from its start date up to but excluding its end date. A blank date leaves that end of the interval open. Of the 379 Planning Data records, 50 had ended, 11 were active combined authorities and one was the Greater London Authority. The snapshot preserves each exclusion and its reason. Parish, town and community councils fall outside the national lists used here. Check [reorganisation decisions](https://www.gov.uk/guidance/local-government-reorganisation-list-of-programme-announcements) before each refresh. For example, the new Surrey authorities take over on 1 April 2027. Proposed or shadow bodies do not count as additional serving councils.

We checked all 296 English district areas and all 65 areas elsewhere against the [Office for National Statistics April 2025 district table, version 2](https://www.arcgis.com/home/item.html?id=5779a9578f0e48ccacef6af41546b56b). This is a cross-check on boundaries. The 21 English counties sit above districts and are outside that table. Planning Data still gives earlier area codes for Barnsley and Sheffield. The review maps E08000016 to E08000038 and E08000019 to E08000039 for this check alone.

For Scotland, Wales and Northern Ireland we use Government Statistical Service (GSS) area codes with the prefix `gss:`. Each area matches exactly one national directory label. The [review script](../scripts/review_councils.py) removes council titles and records four explicit name matches, including Comhairle nan Eilean Siar for Na h-Eileanan Siar. English and Welsh versions of a name refer to one area. An area code identifies a geography. Check continuity of the body separately on a boundary change, merger or replacement. Keep historical records and never carry an earlier result over to a successor.

## Review a change

From the repository root, save only the official responses below under the ignored `work/` directory. Use a fresh folder for each review. Leave redirects disabled. Do not visit links in the responses or commit the downloaded files.

```sh
mkdir -p work/registers
curl -fsS 'https://www.planning.data.gov.uk/entity.json?dataset=local-authority&period=all&limit=500' -o work/registers/england.txt
curl -fsS 'https://www.mygov.scot/contact-local-council' -o work/registers/scotland.txt
curl -fsS 'https://www.gov.wales/local-authority-council-tax-contacts' -o work/registers/wales.txt
curl -fsS 'https://www.nidirect.gov.uk/contacts/local-councils-in-northern-ireland' -o work/registers/ni.txt
curl -fsS 'https://services1.arcgis.com/ESMARspQHYMw9BZ9/arcgis/rest/services/LAD_APR_2025_UK_NC_v2/FeatureServer/0/query?where=1%3D1&outFields=LAD25CD%2CLAD25NM&returnGeometry=false&f=json' -o work/registers/gss.txt
python3 -B scripts/review_councils.py work/registers --as-of 2026-12-12
python3 -B -m unittest scripts.test_councils
```

Use the actual review date for a new snapshot. The comparison runs offline and writes only `work/councils.json`. It prints a diff and exits with status 1 for changes, including a new review date. Incomplete data, a changed website identity, duplicate or unmatched labels, or unexpected counts stop the comparison. Disregard any old candidate on error.

Check changes in both directions, including newly excluded records, against the sources. Resolve any missing identity, changed type or geography before updating the mapping, expected counts and review date. If the source is unavailable, retain the earlier date and flag the unresolved change. Put the reviewed snapshot and test changes in a pull request. Keep service additions in a separate review.

Contains public sector information licensed under the [Open Government Licence v3.0](https://www.nationalarchives.gov.uk/doc/open-government-licence/version/3/).
