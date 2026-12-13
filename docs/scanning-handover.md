# Handover: automatic website enrolment and daily visits (issue #207)

Branch `issue-207-website-enrolment`, stacked on PR #206 (`issue-205-daily-membership`).
Do not merge to main or cut a release from this branch. Only the maintainer merges.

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
  `planning:<entity>` and `gss:<code>` for councils.
- `source` is the exact URL visited: always `https://<host>/`.
- `evidence` is the public page linking the identifier to the website.
- `shared` (optional) marks an origin used by more than one enrolled entry.
- No `group`, `number` or `planningID`: those belong to hand-reviewed
  `directory.json` entries only.

`data/enrolment/summary.json` gives per-sector counts: `members`, `enrolled`,
`reviewed_links` (already in `directory.json`), `ambiguous`, `refused`,
`opted_out`, `no_source` and `no_source_rule`.
`data/enrolment/opt-out.txt` lists hosts or member keys that must not be visited.

## Status

| Step | State |
| --- | --- |
| PR #206 review and fixes (`fd7de1a`, pushed to #206) | Done |
| Issue #207 with approved scope | Done |
| `scripts/enrol_websites.py` (fetch, truncation checks, ambiguity, refusals, opt-outs) | Done, first live run in progress |
| Offline tests `scripts/test_enrol_websites.py` | Next |
| Go: load `enrolled.json` beside `directory.json`, `key`/`evidence` fields, evidence link on sector pages | Next |
| Go: bounded concurrent visits, one request per unique URL | Next |
| `scripts/daily_membership.py`: `ukprn:` and `gss:` visit keys | Next |
| `.github/workflows/enrolment.yml`: weekly refresh opening a PR | Next |
| Small live pilot of the visit against a few enrolled sites | Next |
| CI green, PR ready for review | Next |

## Commands

From the repository root:

```sh
# Refresh enrolment from Planning Data and Wikidata (network)
python3 -B -m scripts.enrol_websites
# Offline consistency check of the committed outputs
python3 -B -m scripts.enrol_websites --check
python3 -B -m unittest scripts.test_enrol_websites scripts.test_daily_membership
go test ./internal/dashboard/... ./cmd/pqtracker/...
go run ./cmd/pqtracker build -raw cmd/pqtracker/testdata/raw -out fresh-site
python3 -B -m scripts.daily_membership fresh-site
```

## Coverage still missing

From the source survey on 13 December 2026, before the first full run. The
summary file holds the exact figures after each refresh.

| Sector | Members | Source | Expected enrolled | Gap |
| --- | ---: | --- | ---: | --- |
| Banks and building societies | 151 | Full assessment | n/a | none for assessment |
| Central government | 46 | Full assessment | n/a | 12 awaiting assessment entries |
| Health | 239 | Full assessment | n/a | 40 devolved bodies need assessment entries |
| Local government | 382 | Planning Data, Wikidata GSS | about 379 | 3 councils without a GSS website |
| Education | 474 | Wikidata UKPRN | about 310 | about 164 providers without a mapping |
| Insurance | 272 | none | 0 | PRA numbers have no free machine-readable website source; FCA register API needs a key |
| Energy and utilities | 347 | Wikidata company ID | about 11 | about 336 |
| Manufacturing | 211,434 | Wikidata company ID | about 240 | over 211,000 |
| Transport | 45,978 | Wikidata company ID | about 145 | over 45,800 |
| Commodity trading, pharmaceuticals, professional services, retail, technology, telecommunications | 2 to 8 each | Wikidata company ID | 0 to 1 each | most members |

Companies House publishes no website field, so company sectors depend on
public identifier-to-website mappings. Closing that gap needs a new reviewed
source (for example an opt-in registration, a regulator dataset with
websites, or reviewed manual evidence). Domain guessing from names is out of
scope because it risks visiting the wrong organisation.
