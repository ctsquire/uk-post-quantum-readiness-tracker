# Higher education in the UK

On 13 December 2026, **539 list memberships resolved to 528 candidate records**.
Two eligible providers already appear in the tracker website directory, 470 are
pending, 54 are excluded and two have unresolved identities. The UK provider
denominator remains unknown. These counts describe the selected lists and
say nothing about a provider's security or assessment level.

## Which records count?

[The manifest](manifest.json) gives the publisher, download URL, retrieval
date and SHA-256 of every input. The date is when the files were retrieved.
The lists describe different periods and confer different statuses.

| Source and selection | Rows | Treatment |
| --- | ---: | --- |
| Office for Students (OfS), England, Register | 424 | Both approved categories, including providers without degree awarding powers |
| OfS removal sheets | 51 | 49 section 22 and two section 18 removals, excluded unless another current source establishes eligibility |
| Medr, Wales, 31 July 2026 spreadsheet | 13 | All 13 Core entries. No Alternative rows in this export |
| Scottish Funding Council, 2026–27 final allocations, Annex A | 19 | Each individual university budget, omitting the sector total |
| Northern Ireland Department for the Economy, recognised bodies | 4 | Three public providers plus one awarding body |
| Same department, August 2026 listed bodies | 17 | All entries including colleges and postgraduate provision. Two centre identities need review |
| GOV.UK, recognised bodies in Wales | 11 | Retain the award relationship, require separate provider evidence |

The Scottish cohort covers funded university institutions. Scotland's
[2018 recognition and listing orders](https://www.gov.scot/policies/universities/)
also name institutions elsewhere in the UK and cannot identify current Scottish
provision by themselves. Scottish college teaching and unfunded institutions
may be absent. The Welsh spreadsheet is an early register export and may lag
later online changes. The Northern Ireland list depends on validation arrangements
and may change between annual reviews. Unregistered providers, private provision,
franchises and teaching partners may be missing. No company incorporation filter
applies. A provider ID does not establish a separate legal entity or prove current
teaching at every site.

## How to read the evidence

[Evidence](evidence.csv) contains one row per membership. Count distinct
`id` values for each status. Keep all identifiers as text. The numeric IDs are
UK Provider Reference Numbers (UKPRNs). Use OfS legal names and identifiers
directly. Keep trading names and embedded colleges in their own columns,
separating lines with ` | `. Do not enrol campuses, brands, partner institutions
or parent groups by association. OfS conditions and penalties are outside the
membership frame. Removal dates are ISO dates converted from Excel serials.
Welsh company and charity numbers are retained where published.

[Reviewed links](review.csv) map each source role and exact source label
without a usable UKPRN to a provider ID or a stable local key. The supplementary
OfS 2026 teaching-provider index supplies only the UKPRN and name columns
of the All_subjects sheet. It supplies no eligibility decisions. Check the
reviewed name pairs by eye, including translated names, reordered names,
the Belfast college and the OfS removal for British Academy of Jewellery
Limited (UKPRN 10038772, recorded as “Not applicable” on the removal sheet).
The 13 `ni-` and `wa-` keys are local review references without confirmed
UKPRNs in this comparison. Preserve these across renames and document any
later replacement with a verified UKPRN.

- **Included** requires an exact reviewed OfS legal name and UKPRN matching
  a directory entry. BPP University Limited links 10031982 to 02609100.
  The University of Law Limited links 10039956 to 07933838. The leading zeros
  matter. See the [directory](../../internal/dashboard/directory.json) and
  its legal-entity sources at baseline commit `3e83b15`.
- **Pending** means provider evidence exists without a reviewed website
  entry. This includes eight Medr providers also on the Welsh recognised list.
  The Open University (10007773) has four memberships, one per nation.
  Its Welsh row records recognition only. These overlaps account for all
  11 extra memberships.
- **Excluded** covers the 51 removals and three records supported solely
  as awarding bodies in this frame. The Royal College of Nursing and
  University of Wales lack corresponding provider rows. The Presbyterian
  Theological Faculty, Ireland [awards Union Theological College programmes](https://www.union.ac.uk/about/union-and-ptfi).
  The college remains a separate listed provider.
- **Unresolved** covers the Health & Social Care Leadership Centre and
  Queen’s University Belfast International Study Centre. A centre name does
  not establish its operator. Neither inherits another organisation's entry.

## Offline checks and monthly refresh

Use Python 3.11 or later from the repository root. No third-party packages
are required. The tests replay decisions from the compact evidence.

```sh
python -B -m unittest discover -s registers/education
```

For a full replay, supply the six original files under the filenames in the
manifest. Retain these locally. The index alone is about 120 MB. A new download
from a changing URL may differ from the archived bytes. Same-date replay
checks every source hash. Repository text hashes use LF line endings.

```sh
python -B registers/education/refresh.py work/education-input work/education-replay --as-of 2026-12-13
```

For a new month, confirm the latest editions on the publisher pages before
downloading. Update dated URLs and titles if replaced. The following
PowerShell example saves the public inputs to a fresh local directory.
Reusing the pinned identifier workbook is fine. If replacing that edition,
review its hash, retrieval date and every name mapping first.

```powershell
$day = Get-Date -Format yyyy-MM-dd
$raw = New-Item -ItemType Directory -Path "work/education-$day"
$manifest = Get-Content registers/education/manifest.json -Raw | ConvertFrom-Json
foreach ($source in $manifest.sources) {
    curl.exe --fail --location --output (Join-Path $raw.FullName $source.file) $source.url
    if ($LASTEXITCODE) { throw "Missing source $($source.file)" }
}
python -B registers/education/refresh.py $raw.FullName "work/review-$day" --as-of $day
```

The output directory must be new. By default the comparison uses this
directory's committed evidence and manifest. Pass `--previous PATH` for
another saved baseline. Inspect `changes.json` for IDs added, removed or
changed, unchanged input hashes and gaps over 35 days. A changed hash may
reflect page formatting alone. Check publication dates even for fresh
downloads. On missing or stale data keep the previous date, report the gap
and withhold a new total. Review unexpected drops and source layout changes.
Resolve new or obsolete labels in the review file before rerunning, then
check the new evidence and manifest in a separate review. Never commit the
downloads or automatically change the directory, assessment or collection.
