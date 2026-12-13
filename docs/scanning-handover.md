# Handover: automatic website enrolment and daily visits (issue #207)

Branch `issue-207-website-enrolment`, PR #208 against `main`. PR #206 is merged and `main` has been merged into this branch.
FCA enrolment for insurers: issue #209, PR #210 against this branch (merge #208 first).
Do not merge to main or cut a release from this branch. Only the maintainer merges.

Review fixes (13 December 2026): the scan and seven-day proof verify visits
against the release's `enrolled.json` as well as `directory.json`; opt-outs
are mandatory and alias-safe; summary units are separated; the weekly refresh
is read-only apart from a small propose job; `--check` rebuilds the enrolment
offline; unchanged links keep their dates; sector pages name each enrolled key
in its own register. Cutting and promoting a release is still the
maintainer's step, and no enrolled website is visited until then.

## Goal

Automatic enrolment and genuine daily measurements of eligible organisations
across all 15 UK sectors. The tracker already makes one HTTPS `HEAD` request a
day to each directory website and records the negotiated key exchange
(`cmd/pqtracker/websites.go`). Before this work only 58 hand-reviewed entries
existed. This branch enrols eligible members of the reviewed `data/daily/`
lists wherever a public source links the member's own identifier to an
official website.

Approved scope is recorded in [issue #207](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues/207).

## Data format shared by the script, scanner and dashboard

`internal/dashboard/enrolled.json` is a JSON array, sorted by sector then key:

```json
{
 "sector": "education",
 "key": "ukprn:10007825",
 "name": "Guildhall School of Music and Drama",
 "source": "https://www.gsmd.ac.uk/",
 "evidence": "https://www.wikidata.org/wiki/Q1419737",
 "checked": "2026-12-13",
 "shared": true
}
```

- `key` is the member key from `data/daily/<sector>.txt`, namespaced so that
  identifiers from different schemes never collide: company numbers as they
  are (`01234567`, `SC123456`), `ukprn:<UKPRN>` for education,
  `planning:<entity>` and `gss:<code>` for councils, and `pra-<FRN>` for
  insurers (firm reference number, from the FCA register; issue #209).
- `source` is the exact URL visited: always `https://<host>/`.
- `evidence` is the public page linking the identifier to the website.
- `checked` is when the current link and evidence were first found. A refresh
  that finds the same link keeps the date.
- `shared` (optional) marks an origin used by more than one enrolled entry.
- No `group`, `number` or `planningID`: those belong to hand-reviewed
  `directory.json` entries only.

`data/enrolment/summary.json` gives totals (`entries`, `distinct_urls`,
`enrolled_memberships`) and per-sector counts: `members`, `enrolled_memberships`, `primary_entries`,
`reviewed_links` (already in `directory.json`), `ambiguous`, `refused`,
`opted_out`, `no_source` and `no_source_rule`. A sector whose source was
skipped (for insurance, when the FCA secrets are missing or rejected) also has
`status`, such as `skipped: no FCA credentials`, and `not_checked`.
`data/enrolment/opt-out.txt` lists hosts or member keys that must not be visited.

## Status

| Step | State |
| --- | --- |
| PR #206 review and fixes (`fd7de1a`, pushed to #206) | Done |
| Issue #207 with approved scope | Done |
| `scripts/enrol_websites.py`: fetch, truncation checks, ambiguity, refusals, opt-outs | Done |
| First refresh, 13 December 2026: 991 enrolled websites | Done |
| Offline tests `scripts/test_enrol_websites.py`, CI step and `--check` | Done |
| Go: `enrolled.json` beside `directory.json`, `key`/`evidence` fields, evidence link on sector pages | Done |
| Go: bounded concurrent visits (16), one request per unique URL | Done |
| `scripts/daily_membership.py`: `ukprn:` and `gss:` visit keys | Done |
| `.github/workflows/enrolment.yml`: weekly refresh opening a PR | Done |
| Docs: `docs/website-enrolment.md`, method update | Done |
| Live pilot, 13 December 2026 11:24 UTC: 8 sites (2 councils, 2 colleges, 4 companies) all connected with verified HTTPS and negotiated `X25519MLKEM768`, using the scanner's own visit code from a home connection | Done |
| Coverage check, homepage markup and browser tests updated for enrolled entries; CI dashboard step and the four Chrome tests pass locally | Done |
| PR #208 marked ready; GitHub CI confirmation and independent review | In progress |
| FCA register enrolment for insurers ([issue #209](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues/209)): `fca` source keyed `pra-<FRN>`, offline fixture tests, workflow passes secrets to the refresh step only | Code in review, stacked on #208 |
| Actions secrets `FCA_API_EMAIL` and `FCA_API_KEY` | Maintainer adds them; the first refresh with them enrols insurers |
| After merge: maintainer promotes a release so the daily scan visits the enrolled sites | Maintainer |

## Commands

From the repository root:

```sh
# Refresh enrolment from Planning Data, Wikidata and (with FCA_API_EMAIL and
# FCA_API_KEY set) the FCA register (network)
python3 -B -m scripts.enrol_websites
# Offline consistency check of the committed outputs
python3 -B -m scripts.enrol_websites --check
python3 -B -m unittest scripts.test_enrol_websites scripts.test_daily_membership
go test ./internal/dashboard/... ./cmd/pqtracker/...
go run ./cmd/pqtracker build -raw cmd/pqtracker/testdata/raw -out fresh-site
python3 -B -m scripts.daily_membership fresh-site
```

## Coverage still missing

After the first refresh on 13 December 2026. Three different units are in
play, and none of them is an observed visit:

- **Directory entries**: 1,049 (58 reviewed + 991 enrolled), one per member
  key. They point at 1,047 distinct URLs, since group companies can share one.
- **Sector memberships linked**: 1,075 (59 reviewed + 1,016 enrolled). A
  company in two sectors counts once in each. Transport, for example, has
  116 enrolled entries of its own and 141 enrolled memberships.
- **Observed visits**: none yet. Visits start only after a release containing
  this work is promoted, and each run records connected, inconclusive or
  missing per entry.

The table counts full assessments plus sector memberships with a website
link. A link is the precondition for a daily visit, not evidence of one.
Exact figures are in `data/enrolment/summary.json` (`entries`,
`distinct_urls`, `enrolled_memberships`, and per sector `primary_entries`)
and, per run, in `daily.json`.

| Sector | Members | Assessed or website-linked | Source | Still missing |
| --- | ---: | ---: | --- | ---: |
| Banks and building societies | 151 | 151 assessed | Full assessment | 0 |
| Central government | 46 | 34 assessed | Full assessment | 12 need assessment entries |
| Health | 239 | 199 assessed | Full assessment | 40 devolved bodies need assessment entries |
| Local government | 382 | 378 | Planning Data, Wikidata GSS | 4 (3 without a website, 1 ambiguous) |
| Education | 474 | 286 | Wikidata UKPRN | 188 (154 without a mapping, 24 ambiguous, 10 local keys) |
| Insurance | 272 | 2 | FCA register by FRN, pending FCA secrets | 270, until a refresh runs with the FCA secrets |
| Energy and utilities | 347 | 12 | Wikidata company ID | 335 (71 are licence records without a company number) |
| Manufacturing | 211,434 | 242 | Wikidata company ID | 211,192 |
| Transport | 45,978 | 144 | Wikidata company ID | 45,834 |
| Telecommunications | 8 | 2 | Wikidata company ID | 6 |
| Commodity trading | 5 | 1 | Wikidata company ID | 4 |
| Pharmaceuticals, professional services, retail, technology | 2 each | 2 each | hand-reviewed | 0 of the verified members; thousands still pending eligibility review |

Companies House publishes no website field, so company sectors depend on
public identifier-to-website mappings. Ways to close the gap, best first:

1. Insurance (272): the FCA source is built (issue #209) and waits for the
   maintainer to add `FCA_API_EMAIL` and `FCA_API_KEY` as Actions secrets.
   Never put the key in the repository.
2. Energy and telecommunications: Ofgem, Ofwat and Ofcom licensee pages often
   link each licensee's website. The member lists are small enough for a
   reviewed per-sector list with the regulator page as evidence.
3. Manufacturing and transport (about 257,000): no free source. Commercial
   datasets pairing company numbers with websites are paid and licensed. The
   opt-in route from #206 lets organisations enrol themselves.
4. Reviewed manual evidence for priority organisations.

Guessing domains from company names is out of scope: it would attach readings
to the wrong organisations.
