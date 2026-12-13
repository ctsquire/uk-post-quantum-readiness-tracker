# Website enrolment

The daily website visit measures only organisations whose official website the
tracker knows. Enrolment adds eligible register members automatically, where a
public source links the member's own identifier to an official website.
Approved scope: [issue #207](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues/207).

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

The identifier must match exactly. Nothing is matched by name, brand or parent
company, and no domain is guessed. A member with more than one candidate site
(ignoring a leading `www.`) is held back as ambiguous. Social media, hosting,
encyclopaedia and URL-shortening hosts are refused. Each published website is
reduced to its HTTPS origin, `https://<host>/`, which is the exact address
visited. The entry's evidence link is the public page that makes the
association.

Wikidata is community-edited. A wrong association produces a visit to the
wrong site, never a readiness level, and the weekly review shows every added or
removed host. Correct the source, or add the member key to the opt-out file
until it is fixed.

## What the visit does

One `HEAD` request a day over HTTPS, as described in
[daily directory visits](METHOD.md#daily-directory-visits). No redirects are
followed and no page content is stored. The user agent names the project and
links to this repository.

## Opting out

Add a host or a member key to [`data/enrolment/opt-out.txt`](../data/enrolment/opt-out.txt)
by pull request, or ask through the [private reporting route](../SECURITY.md).
The opt-out applies from the next refresh, merge and release. Until then, and
after a rollback to an older release, that release's list is still visited. Both the refresh
and offline check recognise a UK Provider Reference Number with or without
the `ukprn:` prefix. A bare eight-digit number also blocks an identical company
number. Host rules cover both the bare host and its `www.` variant. Use one
host or key per line. A missing file or invalid rule stops the check.
An opt-out here does not remove a previously released link. See
[Corrections and opt-outs](CORRECTIONS.md) for existing directory entries.

## Refreshing

The [weekly workflow](../.github/workflows/enrolment.yml) re-reads the sources
every Monday and opens a draft pull request on a new branch when the list or
summary changes. It starts CI on that commit itself, because pull requests
opened with the workflow token do not trigger it, and it leaves an open
proposal untouched until the maintainer merges or closes it. The daily scan
uses the list in the promoted release.

`--check` rebuilds the enrolment offline, using the committed entries as the
only source, and requires the same entries and summary. A hand edit that
breaks a rule fails it: wrong sector, a key already linked through the
reviewed directory, foreign evidence, a duplicate, an opt-out or inflated
counts. A changed URL with matching evidence cannot be detected offline, so
review added and removed hosts in the proposal's diff.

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
website or without a source for their identifier type. None of these counts
is an observed visit. Each run's visits are in its raw metadata and in
`daily.json`.

Before append, the daily scan checks that the run visited exactly the
reviewed directory plus the enrolled list shipped with the promoted
release. An addition, omission, duplicate or changed URL fails the run.

## Limits

Companies House publishes no website field, and Wikidata links only a few
thousand UK company numbers to websites. Most members of the large company
sectors therefore remain unmeasured. The insurance list uses PRA numbers, for
which no free machine-readable website source is used yet. Closing these gaps
needs another reviewed source, such as the FCA register API, an opt-in
registration or reviewed manual evidence.
