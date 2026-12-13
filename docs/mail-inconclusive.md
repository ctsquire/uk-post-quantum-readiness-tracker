# Why 37 comparisons were inconclusive on 13 December 2026

Run `2026-12-13T191056Z` yielded **88 pairs out of 384 organisations**.
Another 259 had no incoming email service in scope, including all 151 banks
and building societies. Of the remaining 37, email was unresolved for 35
and the website for two. No organisation in this group lacked both results.
Checking the saved observations found **no additional defensible pairs**.

## What the records show

Each row counts organisations once. The reasons describe what the tracker
observed and cannot establish why the connection behaved that way.

| Unresolved step | Central government | NHS trusts | Total |
| --- | ---: | ---: | ---: |
| Opening conversation with a mail server failed | 0 | 21 | 21 |
| Mail server returned an ambiguous encryption alert | 5 | 7 | 12 |
| Mail server address lookup failed | 0 | 1 | 1 |
| Both conversation and lookup failures on different mail routes | 0 | 1 | 1 |
| Website connection timed out | 0 | 2 | 2 |
| **Total** | **5** | **32** | **37** |

All expected records were present. For the 12 organisations with ambiguous
alerts, an ordinary encrypted connection worked. Each test of a hybrid
key exchange returned `unexpected_message`. That alert does not say whether
the server supports the method offered. Three other trusts had a definite
negative on at least one mail route and an unresolved result elsewhere.
None had a positive mail result to settle the question. The [pairing
rules](RESEARCH.md#which-organisations-count) therefore leave these cases open.

## How often did the same gaps recur?

Across 11 runs from 4 to 13 December, five departments and 28 trusts never
had a conclusive pair. Four more trusts in the table had paired earlier.
The two runs on 13 December yielded 84 and 88 pairs respectively. Only 80
organisations paired in both. Carrying earlier answers forward would mix
observations from different runs. On 7, 10 and 12 December the tracker’s
own outbound mail check failed and no pairs qualified.

In the last run, 15 distinct mail server names accounted for the unresolved
mail observations. Six names appeared for multiple organisations, affecting
32 of the 35. One name appeared for 20 organisations in each of the last
five runs that yielded any pairs. A repeated gap on a shared service can
affect many comparisons. Even distinct names can refer to the same equipment.
These counts cannot establish independent failures or a UK-wide rate.

## Reproduce this review

Follow the [saved-run build instructions](research-data.md#reproduce-a-run)
with [code and register at cfdfe0e](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/tree/cfdfe0e3aad69ae7cdc9874d91792367687d08a7)
and [history at 5577196](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/tree/5577196dd60f95bc2319c1795a869a348a31be77).
Use release `dev` and [coverage method](paired-coverage.md) version 1.

1. Check `comparison` and `gaps` in `data/paired-coverage.json`. For each
   file in `data/runs/`, start with organisations where
   `coverage.has_mail_listed` is true. Use `coverage.website_pq` and the
   individual mail results. One positive settles email. A negative requires
   every checked route to be negative. Compare organisation IDs across runs
   only after classifying each run separately.
2. For each unresolved service, check the endpoint reasons against the raw
   records for that run, organisation, role, host and, for mail, domain.
   Group the reasons per organisation as above. For sharing, count distinct
   organisation IDs per unresolved mail host name and count each affected
   organisation once across the shared names.
