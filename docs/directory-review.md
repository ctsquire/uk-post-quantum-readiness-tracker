# Monthly directory review

The [Directory register review workflow](../.github/workflows/directory-review.yml)
compares [approved directory identities](../internal/dashboard/directory.json)
with public records at 09:17 UTC on the tenth of each month. It also finds
English metropolitan district councils outside the sample. It never changes
the directory, approves a candidate, visits a listed website or starts a scan.

## Run and inspect

In GitHub Actions, enable the workflow and use **Run workflow** on the default
branch for an extra comparison. No account or API key for either register is
needed. Pull requests run only offline tests. The collection job has read
access to repository contents. Only the reporting job can write issues.

For a local comparison use Node.js 22 or later. From the repository root run
the following commands. The first command uses fixtures. The second contacts
the two public registers and writes `directory-review.json` in the current
directory. Neither command writes GitHub issues.

```sh
node --test .github/scripts/directory-review.test.cjs
node scripts/directory-review.cjs
```

Open the Actions summary for counts and download the **directory-review**
artifact for the comparison date, individual results and register links.
On 12 December 2026 all 22 companies and partnerships and both councils
matched. The comparison found 34 other active metropolitan district councils.
These counts describe that run only. The [council review](councils.md) records their subsequent inclusion.

## Read the evidence

- The [Companies House URI service](https://www.gov.uk/guidance/companies-house-data-products#uniform-resource-identifiers-uri)
  publishes a JSON record by company number, including prefixes and leading
  zeroes. Check the legal name and status against the linked company profile.
  A missing result means the service returned HTTP 404 for that number.
- The [Planning Data API](https://www.planning.data.gov.uk/docs) supplies
  [English local authorities](https://www.planning.data.gov.uk/dataset/local-authority),
  including historical entries. The review matches the Planning Data entity
  number, checks the name and flags future start dates or end dates on or
  before the review date. A missing result means the number was absent from
  the returned list. Some records come from alternative sources and changes
  can take time to appear. Contains public sector information licensed under
  the [Open Government Licence v3.0](https://www.nationalarchives.gov.uk/doc/open-government-licence/version/3/).
- A changed name or status other than active needs investigation. The comparison
  ignores case, repeated spaces, full stops and common legal suffix abbreviations.
  A missing record alone cannot establish closure.
- Discovery covers current metropolitan districts (type `MD`), the council
  type already sampled. It compares all such records with approved identifiers.
  Candidates can be longstanding omissions. Discovery does not cover companies,
  other council types or the rest of the UK.

## Handle a partial review

Unavailable results make the run fail after saving the report. Check the
linked records manually and rerun the workflow after service recovery.
The comparison rejects redirects, invalid responses, inconsistent identities
and incomplete council pages. It expects 300 to 500 council records in a
single response. Revisit the query and tests if the dataset changes size
or starts using multiple pages. Three consecutive company request failures
stop further lookups. A register with no successful identity matches is
treated as unavailable.

An incomplete register leaves its previous issue unchanged. Review any
individual changes for that register in the artifact. The other register
can still produce an issue.

## Record decisions

Each register has at most one bot-managed review issue. Unchanged findings
leave the issue untouched, including a manual closure. Changed findings
update the same issue and reopen it if needed. A complete comparison with
no findings resolves the issue. Keep notes in comments or outside the
managed section. The issue links to the run when findings last changed.
Use Actions for the latest comparison.

Before proposing edits, verify the group relationship, sector eligibility
and first-party website evidence under the [method](METHOD.md#sector-coverage).
The registers cannot establish those facts or how a service handles encryption.
Record the decision and sources, then follow [CONTRIBUTING.md](../CONTRIBUTING.md)
for a separately reviewed change.
