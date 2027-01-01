# Monthly coverage register review

The [scheduled review](../.github/workflows/coverage-review.yml) runs on the 11th of each month at 08:41 UTC. It compares the dated snapshots in `data/coverage` with selected official sources. The [review script](../scripts/coverage_review.py) uses an exact list of allowed URLs, builds its own numbered GOV.UK page requests and refuses redirects. It never follows contact links, enrols a body, changes a service or assigns a result. The separate [directory review](directory-review.md) covers existing website identities.

The workflow summary flags differences, unavailable evidence and snapshots over 90 days old. Age is measured from the oldest source date in each comparison. A match cannot renew that date. Open samples and other unapproved sources are counted as skipped. They require manual review.

Download `coverage-review.json` from the workflow for the evidence. Compare added and removed values together, since a rename can appear as both. A failed request, unfamiliar layout, empty list or major drop in records needs investigation. An unavailable source fails the comparison job and leaves a report for the issue job. No report means no issue update.

## When a source is unavailable

The report and job summary give a `detail` for each source that could not be
read or recognised. It describes the response and never includes page content.

- **Site asked for a browser check** means the site's firewall refused the
  automated request. [Amazon's firewall](https://docs.aws.amazon.com/waf/latest/developerguide/waf-captcha-and-challenge-how-it-works.html)
  sends a challenge as HTTP 202, so it is not an HTTP error. Respect the refusal.
  Do not change the user agent, use a proxy or solve the check. Compare the
  source by hand, or ask the publisher for access or an open data release.
- **Not recognised as the register** means a page arrived without the expected
  list. Open the source and check whether its layout changed.
- **An HTTP status of 300 to 399** is a redirect, which the script does not
  follow. Confirm the new official address before updating the approved list.
- **Any other HTTP status**, including an empty page, is a refusal or a fault at
  the site. Check again another day before changing anything.
- **No complete response** means the connection failed, timed out or returned
  text that could not be decoded.

The first hosted review on 12 December 2026 could not read the two Scottish
sources, while the same script worked from a home connection. It recorded
`ValueError` for both, which means a successful status without the register.
Both sites use Amazon's content network, so a browser check aimed at cloud
servers is the likely cause. That run kept no status, so this is unconfirmed
until a later hosted report includes the detail.

For the Scottish-only follow-up, run `python3 -B scripts/coverage_review.py
check-scottish` from an ordinary local connection that is allowed to read the
official lists. This requests only those two approved URLs once, using the same
parser and refusal handling. It writes `work/coverage-review-scotland.json`
with the UTC observation time, source URLs, original snapshot dates and counts,
normalised digests, additions/removals, and explicit unavailable or stale
states. The command returns failure for any unavailable, changed or stale
comparison. Review the official register manually if the local request is
refused; do not attempt to circumvent a refusal.

The supplementary report cannot be passed to the issue synchroniser and does
not update evidence dates or close a hosted finding. The monthly hosted job
still compares all approved sources and fails on unavailable evidence. Use a
new hosted run of the current workflow (not a rerun of the old commit) to
verify access and review the downloaded comparison before completing issue
[#186](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues/186).
If either source still refuses hosted access, request publisher-approved access
or an equivalent official open data release; do not simply replace it with a
list of different scope. Keep the local result and the hosted availability
finding separate.

The [fresh hosted run on 1 January 2027](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/actions/runs/53152134427)
confirmed both Scottish requests returned HTTP 202, zero bytes and a browser
check at 14:31 UTC ([compare job](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/actions/runs/53152134427/job/164593552021)).
The supplementary direct local comparison at 14:28:54 UTC on that date
matched all 32 and 22 names respectively, with zero additions or removals
and the same normalised digests as December:

| Source | Names | SHA-256 of normalised names |
| --- | ---: | --- |
| Scottish councils | 32 | `bcca4ba149dd848f1fadf54035b1b1b75d6421eb77ca5ce233399954a522526c` |
| Scottish health | 22 | `90c5fd82f815362b492dfbceb4c924977aa4c85aa71b2c04bf40f887a486bed4` |

These are not hosted results and the snapshot dates remain 12 December 2026.
The official
[data.gov.scot catalogue API](https://data.gov.scot/help/technical-support/how-to-access-data-using-the-api)
is intended for programmatic access. Its catalogue searches for the public
bodies directory and health bodies returned no equivalent directory; NHS
workforce or geographic datasets have different membership scopes. For an
approved machine-readable release or automated access, the published contact
routes are the [mygov.scot and gov.scot publishing teams](https://servicemanual.gov.scot/enquiries),
the National Public Bodies Directory's contact, and the Open Data team via the
API help page. No access exception is established merely by contacting them.

The same hosted run flagged Ofgem's GB electricity snapshot as matched but
stale. The official PDF was rechecked and byte-identical; see the
[1 January source review](coverage-regulated.md#1-january-2027-source-recheck).
Its effective date remains 30 September 2026 and the stale finding stays open.

| Source | What changes the report |
| --- | --- |
| Planning Data | Entity number, name or eligibility at the comparison date. Both English tiers count. |
| Other national council lists | Changes to listed council names, including duplicates. |
| NHS Organisation Data Service | Active RO197 identifiers and names, including the three Welsh trust records and the source spelling for Velindre. Check foundation roles and legal dates separately. |
| Devolved health directories | Scottish headings, Welsh organisation labels and Northern Ireland trust names. Repeated Welsh navigation labels count once. |
| GOV.UK | Departmental and devolved slugs, names, types and publication status across all pages. |
| Prudential Regulation Authority | Latest dated bank, building society and insurer CSV listings. |
| Ofgem | Published update date or electricity register PDF link. |
| Utility Regulator | Northern Ireland supply licence labels. These can differ from legal names, so compare the sorted label list against the reviewed SHA-256 digest. |
| Civil Aviation Authority | Names in the Type A and B sections of the airline licence list. The separate website sample is outside this comparison. |

A listing can stay unchanged while a file or legal status changes. Review the underlying evidence before changing the snapshot. For a new release, update the approved source URLs, Ofgem update date or Northern Ireland digest together with the dated membership and tests in a reviewed pull request. Do not interpret an absent name as proof of closure.

Only the reporting job has issue write permission. It maintains one bot-authored issue. Matching repeated findings leave even a manually closed issue untouched. A changed finding reopens the same issue, and a complete clean report closes it. Notes outside the managed block stay intact. Register text appears only in the downloadable report. Pull requests run offline tests only.

Run `python3 -B -m unittest scripts.test_coverage_review` for offline checks. To compare the approved public lists without writing an issue, run `python3 -B scripts/coverage_review.py check` in a checkout containing the reviewed snapshots. The command creates a local `coverage-review.json` report. Keep this generated file out of the commit.
