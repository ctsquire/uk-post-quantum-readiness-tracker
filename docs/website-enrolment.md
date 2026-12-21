# Website enrolment

The daily website visit measures only organisations whose official website the
tracker knows. Enrolment adds eligible register members automatically, where a
public source links the member's own identifier to an official website.
Approved scope: [issue #207](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues/207),
and [issue #209](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues/209) for insurers.

## Who is enrolled

Only members of the reviewed [daily membership lists](daily-membership.md)
(`data/daily/<sector>.txt`). Pending, excluded and unresolved records are not.
Banks, central government and health keep their full assessments and are not
enrolled by this route.

| Member key | Source of the website | Directory key |
| --- | --- | --- |
| Planning Data entity (`planning:N`) | [Planning Data local-authority](https://www.planning.data.gov.uk/dataset/local-authority) `website` | `planning:N` |
| GSS code (`gss:…`) | [Wikidata](https://www.wikidata.org/) official website (P856) by GSS code (P836) | `gss:…` |
| UKPRN (education) | Wikidata P856 by UK Provider Reference Number (P4971) | `ukprn:N` |
| Company number (company sectors) | Wikidata P856 by Companies House company ID (P2622) | the number |
| Firm reference number (insurance, `pra-<FRN>`) | [FCA Financial Services Register API](https://register.fca.org.uk/Developer/s/) `Website Address` of the firm's principal place of business | `pra-<FRN>` |

The identifier must match exactly. Nothing is matched by name, brand or parent
company, and no domain is guessed. A member with more than one candidate site
(ignoring a leading `www.`) is held back as ambiguous. Social media, hosting,
encyclopaedia and URL-shortening hosts are refused. Each published website is
reduced to its HTTPS origin, `https://<host>/`, which is the exact address
visited. The entry's evidence link is the public page that makes the
association.

For insurers the evidence link is the public
[FCA register](https://register.fca.org.uk/s/) search for the firm reference
number (FRN), the identifier the Financial Conduct Authority and Prudential
Regulation Authority give each authorised firm. The website is taken only from
the firm's "Principal Place of Business" address; complaints contacts are
often run by a claims handler and are not used. The two insurers already linked
by hand in the reviewed directory are counted as reviewed links and not
enrolled again.

Wikidata is community-edited. A wrong association produces a visit to the
wrong site, never a readiness level, and each weekly pull request lists every
added, removed and changed host. Correct the source, or add the member key to the opt-out file
until it is fixed.

## What the visit does

One `HEAD` request a day over HTTPS, as described in
[daily directory visits](METHOD.md#daily-directory-visits). No redirects are
followed and no page content is stored. The user agent names the project and
links to this repository.

## Opting out

Add a host or a member key to [`data/enrolment/opt-out.txt`](../data/enrolment/opt-out.txt)
by pull request, or ask through the [private reporting route](../SECURITY.md).
The opt-out applies from the next refresh (merged automatically) and release. Until then, and
after a rollback to an older release, that release's list is still visited. Both the refresh
and offline check recognise a UK Provider Reference Number with or without
the `ukprn:` prefix. A bare eight-digit number also blocks an identical company
number. For an insurer use the full key, for example `pra-123`.
Host rules cover both the bare host and its `www.` variant. Use one
host or key per line. A missing file or invalid rule stops the check.
An opt-out here does not remove a previously released link. See
[Corrections and opt-outs](CORRECTIONS.md) for existing directory entries.

## Refreshing

The [weekly workflow](../.github/workflows/enrolment.yml) re-reads the sources
every Monday and opens a pull request on a new branch when the list or
summary changes. It runs CI on the proposed commit, then waits up to 30
minutes for pull request CI and the required checks. Before merging it requires

- the offline `--check` rebuild and the enrolment tests;
- no more removed or changed websites than the larger of 25 entries or 10% of
  the committed list ([`scripts/enrolment_guard.py`](../scripts/enrolment_guard.py)).
  Additions are not limited, because each needs its own public evidence;
- the required CI check passing on the exact commit merged;
- no change on `main`, since the refresh started, to the member lists, the
  opt-out file, the reviewed directory or the enrolment code. Otherwise it
  closes the proposal and starts a fresh refresh from the new `main`.

GitHub [requires approval for workflow runs](https://docs.github.com/en/actions/concepts/security/github_token)
on pull requests opened with `GITHUB_TOKEN`. Review the proposed files and
select **Approve workflows to run** on the pull request when prompted.
The refresh can then finish the merge while it is still waiting. If the wait
has expired, check that the enrolment inputs listed above are still current
and that all checks passed before merging. Start a fresh refresh on `main`
afterwards. If the inputs changed, start that refresh without merging.

For unattended runs, install a dedicated GitHub App only on this repository.
Grant **Contents** read access and **Pull requests** read and write access.
Set the Actions variable `ENROLMENT_APP_CLIENT_ID` to its client ID and the
Actions secret `ENROLMENT_APP_PRIVATE_KEY` to its private key. The workflow
uses the App token only to open the pull request. Keep branch rules in place.
Leaving the client ID unset selects the approval process above.

A failure opens or updates one issue titled
*Website enrolment automation needs attention*, assigned to the repository
owner. Follow the link to the failed job or, if unavailable, the workflow run.

- If `merge` failed, inspect the failed step. If a pull request was opened,
  review its required checks, approvals and the branch rules for `main`.
  Resolve the blocker, then start a fresh **Website enrolment refresh** on `main`.
- If the change limit stopped the refresh, review the removed and changed
  websites in the run summary. Correct the source or opt-out file if needed.
- For other failures, check the log for the step that stopped the run.

The next successful run closes the issue. The next merge job closes any
proposal an earlier failed run left open. Opening pull requests needs the
repository setting **Allow GitHub Actions to create and approve pull
requests**. The daily scan uses the list in the promoted release.

`--check` rebuilds the enrolment offline, using the committed entries as the
only source, and requires the same entries and summary. A hand edit that
breaks a rule fails it: wrong sector, a key already linked through the
reviewed directory, foreign evidence, a duplicate, an opt-out or inflated
counts. A changed URL with matching evidence cannot be detected offline: the
change limit and the pull request's change list cover it.

### FCA register credentials

The FCA register API is free but needs a registered email address and API key.
The workflow reads them from the repository's Actions secrets `FCA_API_EMAIL`
and `FCA_API_KEY`, and passes them only to the refresh step, which sends them
only as the `X-AUTH-EMAIL` and `X-AUTH-KEY` request headers. They are never
printed, logged, committed or put in a URL. The client sends credentials
only to the configured HTTPS endpoint and refuses redirects. A redirect
skips the source for that run. Normal CI never contacts the FCA.

Without the secrets, or when the register rejects them or keeps failing, the
FCA source is skipped: existing insurance entries are kept unchanged, the run
still succeeds, and the summary records the reason, such as
`"status": "skipped: no FCA credentials"` for insurance and under
`sources`. Insurers without a kept entry are then counted as `not_checked`.

Requests are paced at no more than 40 every 10 seconds, under the published
limit of 50. A rate-limit reply (HTTP 429) waits out the one-minute block and
retries. Server errors and dropped connections are retried with backoff.
An isolated malformed reply supplies no website for that firm. Five failed
lookups without a valid response, including HTTP 200 maintenance pages or
invalid data, cause the refresh to retain previously verified entries with
their original dates. Withdrawals still apply. A valid empty list resets
the failure count.

```sh
python3 -B -m scripts.enrol_websites            # network: rebuild the list
python3 -B -m scripts.enrol_websites --check    # offline consistency check
python3 -B -m unittest scripts.test_enrol_websites
```

The refresh writes `internal/dashboard/enrolled.json` and
[`data/enrolment/summary.json`](../data/enrolment/summary.json). Keep its
units apart:

- `entries`: distinct directory entries, one per member key, each listed
  under one sector.
- `distinct_urls`: the origins actually requested. Group companies can share one.
- `enrolled_memberships`: sector memberships linked. A key in two sectors
  counts in both. Per sector, `primary_entries` counts the entries listed
  under that sector.

Per sector it also counts links already in the hand-reviewed directory and
members held back as ambiguous, refused, opted out, without a published
website or without a source for their identifier type. When a source is
skipped, `status` records the reason and `not_checked` counts members without
a retained entry or another outcome. Each run records actual visits in its
raw metadata and in `daily.json`.

Before append, the daily scan checks that the run visited exactly the
reviewed directory plus the enrolled list shipped with the promoted
release. An addition, omission, duplicate or changed URL fails the run.

## Limits

Companies House publishes no website field, and Wikidata links only a few
thousand UK company numbers to websites. Most members of the large company
sectors therefore remain unmeasured. Closing these gaps needs another reviewed
source, an opt-in registration or reviewed manual evidence.

Insurers are enrolled only once a refresh runs with the FCA secrets. Until
then only the two hand-linked insurers are visited. Firms that publish no
website, or more than one, on the register stay unmeasured. The register is
maintained by the FCA from firms' own notifications, so a listed site can be
out of date: added hosts are listed in each weekly pull request, and any that
are not the member's own can be opted out.
