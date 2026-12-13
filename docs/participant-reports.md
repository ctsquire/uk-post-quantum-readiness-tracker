# Daily reports supplied by participants

An eligible organisation can publish one daily result from its own approved
measurement process. Participation is optional. The tracker keeps these reports
separate from independent assessments and website visits. A single reported
observation says nothing about other services or affiliates.

## One-time registration

1. Choose a public GitHub repository that only the participant's authorised
   publishers can update. Protect its default branch. Publish an official
   statement identifying the organisation, repository and scope of its report.
2. Ask for a reviewed change to
   [participants.json](../data/daily/participants.json). The reviewer must check
   eligibility, the exact sector and identifier, the organisation's delegation
   and the public repository's numeric ID. Use the repository's `id` field,
   not its owner's ID. Keep leading zeros in the organisation identifier.
3. Append one entry to the JSON array. The following example is fictional.

```json
[
  {
    "sector": "education",
    "id": "00000007",
    "repository_id": 42,
    "evidence": "https://example.org/measurement-delegation"
  }
]
```

After the first release with this feature, each publication reads registrations
from the same reviewed main commit as the organisation inventory. A withdrawal
takes effect at the next publication. Only register IDs present in the active
release. Promote new membership lists before registering their new participants.
A rollback can leave a registration outside the older release's list.
The tracker validates every registration, skips requests for those IDs and
lists them under `skipped_participants` in that sector's [daily evidence](daily-membership.md).
Other eligible participants can still report. The tracker checks eligibility
again at the next publication.

Each repository supplies one registration. An organisation appearing in
more than one sector must establish eligibility for each entry. Remove the
registration if the participant withdraws, control changes or the delegation
expires. A transfer can preserve a repository ID. Review ownership and the
public statement regularly.

## Daily publication

Have the participant's own process write a UTF-8 file named `pqtracker.json`
at the root of the default branch each UTC day, before the tracker publishes
that day's results. Retain previous versions in Git history for verification.
Use the exact five fields below. The maximum file size is 4,096 bytes.

```json
{
  "schema_version": 1,
  "sector": "education",
  "id": "00000007",
  "date": "2026-12-13",
  "observation": "hybrid"
}
```

Use `hybrid` for a reported exchange combining classical and post-quantum
key agreement, `classical` for a confirmed classical-only exchange and
`unknown` when the result is inconclusive. Omit identifying service details
and personal data. These are participant claims and do not change the
organisation's readiness level.

## What the tracker checks

The collector reads the [raw file using the GitHub contents API](https://docs.github.com/en/rest/repos/contents#get-repository-content)
by numeric repository ID. It sends no credentials, follows no redirects and
never requests the evidence URL. An empty register makes no requests.
Registration errors stop collection before the first request. A missing,
malformed or mismatched report becomes `unavailable`. Only an exact match
for the run's UTC date counts. There is no carry-forward from an earlier day.
The SHA-256 digest identifies the exact accepted bytes. It does not authenticate
the measurement itself.

The collector sets a five-second socket timeout and stops starting new
requests when less than five seconds remain in a one-minute collection
budget. A timeout, [GitHub rate limit](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api)
or exhausted budget also yields `unavailable`. This unauthenticated channel
is for small numbers of opt-in participants. Check the unavailable counts
before adding more.

Run `python3 -B -m unittest scripts.test_participant_reports` for offline checks.
