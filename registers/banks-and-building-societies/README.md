# Banks and building societies

The [Prudential Regulation Authority (PRA) lists](https://www.bankofengland.co.uk/prudential-regulation/authorisations/which-firms-does-the-pra-regulate)
dated **1 December 2026** contain 187 distinct UK firms in the two selected tables.
The tracker currently represents 150 of the firms in these tables. The 6
December review selected 151; the [Co-operative Bank transfer decision](../../docs/bank-source-gaps.md#co-operative-bank-and-smile-transfer-1-january-2027)
on 1 January 2027 excluded FRN 121885 as a separate customer provider. The
source table dates and hashes remain unchanged until the next PRA review.
[Download the decisions](review.csv) or see the [source URLs, counts and SHA-256 hashes](manifest.json).
We retrieved both Bank of England files on 13 December.

| PRA table | Candidates | Included | Pending | Excluded | Unresolved |
| --- | ---: | ---: | ---: | ---: | ---: |
| UK-incorporated banks | 145 | 108 | 0 | 37 | 0 |
| UK building societies | 42 | 42 | 0 | 0 | 0 |
| Total | 187 | 150 | 0 | 37 | 0 |

## Who qualifies

Count each firm reference number (FRN) once. Keep the published name and legal
entity identifier (LEI) as text for comparison. The two UK tables have no
duplicate or overlapping FRNs. Brands, group relationships, shared sign-ins and
savings platforms create no additional firms. HSBC Bank and HSBC UK Bank have
separate FRNs and each qualifies independently. Membership in another sector
does not transfer eligibility or observations between legal entities.

Include every listed UK building society. For banks, require evidence of an
ordinary personal current or savings account with the UK firm taking the deposit.
Direct and intermediary offers qualify, including individual savings platform
products and accounts at the same firm's overseas branches. Existing accounts
can qualify while applications are paused. A product minimum is allowed.
Wholesale, charity-only, invitation-only and private wealth relationships alone
do not qualify. Clydesdale's personal deposits transferred to Nationwide, so
Clydesdale remains a candidate but is excluded. The Co-operative Bank's
customer business similarly transferred to Coventry on 1 January 2027. See the
[product evidence and 37 exclusions by FRN](../../docs/bank-source-gaps.md).

We counted three more tables in the bank file separately. The 120 UK branches
of overseas-incorporated banks, six Gibraltar branch or service entries and
six European Economic Area entries in supervised run-off all fall outside
the candidate population. Credit unions, electronic money firms and other
providers outside the two UK tables are also beyond scope.

The denominator is complete for those two tables only. The number of all
providers available to UK residents is unknown. The PRA may lag transfers and
does not identify products, owners or servicing arrangements. A qualifying
offer can change without any FRN changing. Exclusions reflect evidence available
on the review date. For example, the UK deposit-servicing login for Philippine
National Bank (Europe) remains uncertain. Inclusion says nothing about website
observations or post-quantum readiness.

## Reproduce the review

Run from the repository root with Python 3.10 or later. The offline tests
check the compact snapshot against the [coverage decisions](../../data/coverage/banks.json),
[organisation links](../../data/organisations/banks-and-building-societies.json)
and dated exclusion evidence. The snapshot hash uses UTF-8 with LF line endings.
Source hashes cover the original bytes.

```sh
s=registers/banks-and-building-societies
python3 -B -m unittest discover -s "$s"
mkdir -p work/pra
jq -r '.sources[].url' "$s/manifest.json" | while read -r url; do
  curl -fsS "$url" -o "work/pra/${url##*/}" || exit 1
done
python3 -B "$s/refresh.py" work/pra
```

The last command verifies the two files, joins all UK FRNs to the existing
decisions and checks the resulting rows against `review.csv`. Add
`--output work/rebuilt.csv` to regenerate a separate file. Keep the source
downloads and temporary extracts local.

## Monthly comparison

Reuse the [bank register review](../../docs/bank-review.md) workflow's JSON
artifact or run the same read-only import. Use a fresh directory for each run.

```sh
set -eu
s=registers/banks-and-building-societies
mkdir -p work
d=$(mktemp -d work/pra.XXXXXX)
go run ./cmd/pqtracker import banks > "$d/report.json"
jq -r '.banks.url, .building_societies.url' "$d/report.json" | while read -r url; do
  curl -fsS "$url" -o "$d/${url##*/}" || exit 1
done
python3 -B "$s/refresh.py" "$d" --report "$d/report.json" --output "$d/current.csv"
```

The comparison checks dates and UK row counts against the import. It prints
hashes, changes since the committed review, totals outside the frame, tracker
findings and transfer reviews due today or earlier. Check `checked_on` and
`previous_month_only` for publication lag. A missing file, conflicting date,
duplicate FRN, changed pinned file or publication older than the previous UTC
month fails the comparison. Keep the last verified snapshot and report a gap
until the source is available. Missing rows alone cannot prove closure.

Each current FRN gets one provisional decision. Unchanged firms retain their
reviewed **included** (eligible and represented) or **excluded** decision.
New societies are **pending** (eligible, awaiting a tracker link). New banks
and changes of table, published name or LEI are **unresolved** until checked.
Removed FRNs appear separately and leave the current count. Review even minor
name changes, all new offers and any transfers using the linked review guide.
After independent review, update the dated decisions and links through the
normal review process, refresh the manifest and regenerate the snapshot.
The comparison never enrols firms, changes an assessment or backfills history.
