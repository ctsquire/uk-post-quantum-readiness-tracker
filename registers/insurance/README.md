# Insurance register

On 1 December 2026 the Bank of England’s Prudential Regulation Authority (PRA)
listed **497 distinct firm reference numbers (FRNs)** in its insurer CSV.
**272 qualified** under the existing UK incorporation rule. Of these, two had
reviewed website directory entries and 270 awaited review. The other 225
were excluded. No FRN or existing link was unresolved.

| PRA section | 1 Nov | 1 Dec | Decision |
| --- | ---: | ---: | --- |
| UK-incorporated insurers | 276 | 272 | Eligible, including closed books and UK run-off |
| UK branches of overseas insurers | 122 | 123 | Incorporated overseas |
| Gibraltar | 54 | 54 | Branch or service rights do not establish UK incorporation |
| European Economic Area supervised run-off | 45 | 45 | Overseas branches servicing existing contracts |
| Insurance special purpose vehicles | 3 | 3 | Authorised for risk transformation |
| All sections | 500 | 497 | One candidate per FRN |

The [manifest](manifest.json) pins both original downloads by effective date
and SHA-256. Use the CSV from the [PRA publication page](https://www.bankofengland.co.uk/prudential-regulation/authorisations/which-firms-does-the-pra-regulate).
The [December review](../../docs/coverage-regulated.md) found three missing
firms at the end of each of the first four HTML tables. The UK CSV includes
Wren, Xitus and Zurich Assurance. Neither list can establish the number of
firms currently selling insurance or current authorisation. The PRA directs
readers to the [Financial Services Register](https://register.fca.org.uk/) for
the latter. No denominator is available here for all UK insurance providers,
brands, brokers, individual syndicates or active sellers.

## How decisions work

Reuse the insurance cohort in [regulated.json](../../data/coverage/regulated.json)
for the reviewed FRNs, names, exclusions and website links. Each `pra-<FRN>`
keeps the number as text. Blank name and FRN cells with another activity
continue the preceding firm. Count a named FRN even without an activity
(Society of Lloyd’s, 202761). No FRN occurs twice or crosses sections in
either download. Separate subsidiaries and branches with distinct FRNs stay
separate. A brand or group name alone cannot identify a legal insurer.

* **Included** means a UK entry with a reviewed website link. The
  [directory](../../internal/dashboard/directory.json) supplies the company
  number, which the CSV lacks. Only Allianz Insurance Plc (121849, `00084638`)
  and Aviva Insurance Limited (202153, `SC002116`) match. Check the reviewed
  FRN and name, unique case-insensitive legal name, sector and company number.
* **Pending** means a qualifying FRN without a reviewed link. New qualifying
  entries stay pending even when their names look familiar.
* **Excluded** covers the four other sections, including any firm moving there.
* **Unresolved** flags a UK entry whose existing link changed or became ambiguous.

These are mutually exclusive register decisions. Neither a website entry nor
another group company’s result establishes an assessment for an insurer.
The script makes no requests and changes no tracker data.

## Reproduce and refresh

Run from the repository root with Python 3.10+ and curl. Use `curl.exe` for
curl in Windows PowerShell. Keep raw bytes and generated reports in ignored
`work/`. The offline tests need no downloads.

```sh
python -B -m unittest discover -s registers/insurance
python -B -m unittest scripts.test_regulated
mkdir -p work
curl -fLsS https://www.bankofengland.co.uk/-/media/boe/files/prudential-regulation/authorisations/which-firms-does-the-pra-regulate/2026/insurers-list-2611.csv -o work/nov.csv
curl -fLsS https://www.bankofengland.co.uk/-/media/boe/files/prudential-regulation/authorisations/which-firms-does-the-pra-regulate/2026/insurers-list-2612.csv -o work/dec.csv
python -B registers/insurance/refresh.py work/nov.csv work/dec.csv --month 2026-12 --full > work/insurance.json
```

Expect an empty `review_changes` array and six `monthly_changes`. Four UK
FRNs dropped out (110053, 202569, 202756, 618659). The overseas branch list
added AXA Health Insurance (1054056) and changed the name at 203084 from
Europ Assistance SA to REDION S.A. UK BRANCH. Absence alone cannot explain
why an entry disappeared.

Each month download the previous and current CSVs from the publication page.
Pass them in that order and omit `--month` to require the current calendar
month. Use an explicit year and month for historical runs. Omit `--full`
for just the counts, fingerprints and changes. The comparison reports name
and section changes by FRN against both the previous month and the reviewed
cohort. A missing side is JSON `null`. Activity-only changes are outside scope.

Missing files, stale dates, changed pinned bytes, duplicate FRNs and malformed
or missing sections stop the comparison with a nonzero exit. Report the
affected month as unavailable and retain the last dated review. A structurally
valid new file can still omit firms. Treat `pinned: false` counts as provisional.
Check changes and section totals against the publisher, investigate gaps and
record URLs, dates and hashes before updating the review, manifest and tests
together in a reviewed change. Keep prior versions in Git. Never automatically
enrol firms or transfer measurements.

Contains public sector information licensed under the
[Open Government Licence v3.0](https://www.nationalarchives.gov.uk/doc/open-government-licence/version/3/).
