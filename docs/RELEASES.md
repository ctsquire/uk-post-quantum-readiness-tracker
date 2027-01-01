# Maintainer handover for production releases

A GitHub Release makes a tested version available for promotion. **Publish
dashboard** builds that version and deploys Pages. Only a successful explicit
promotion updates the active release. A daily scan or blank-tag refresh reads
the active pin from `production-state:release` (tag and full source commit).
Register updates still come from reviewed `main`.

After promotion, [check public search metadata and link previews](discoverability.md).

## What each selection verifies

The resolver checks the stable published release's `production-revision.txt`,
the commit reached through its Git tag and that commit's ancestry on `main`.
It looks up a completed, successful push run of this repository's
`.github/workflows/release.yml` for the same tag and source commit. That
workflow checks the source, runs the reusable repository CI, then publishes.
The required `ci / Lint, test, validate` job must have passed on that exact
attempt and commit. If the job name changes, update this check and its fixtures.
Review changes to both workflows on protected `main`.

After deploy, the recorder rechecks the build's selection and its expected
state parent, then pushes a child commit. `evidence/<tag>` holds four
space-separated fields: source commit, Git tag object ID (commit ID for a
lightweight tag), Release run ID and attempt number. Each tag keeps its
original evidence. Blank-tag refreshes, daily scans and rollbacks recheck
the stored attempt and tag object. A missing run, API failure or disagreement
stops selection. Keep qualifying Actions run records available for the
lifetime of each supported release.

A repository without state skips collection and refresh until the first
explicit promotion. For a pre-existing two-field pin, routine runs verify
the release and discover its qualifying run each time. Migrate by explicitly
promoting that same tag once. If its CI evidence is unavailable, obtain
maintainer authorisation for a replacement deployment and explicitly
dispatch another qualifying tag. The recorder preserves the
original source commit under `legacy/<old-tag>`. A later rollback to that
tag must match the preserved commit and pass the full evidence checks.
Subsequent selections of a verified tag use its stored run and attempt.

## Stage the production controls

Apply these settings as a separately authorised maintainer operation, after
the resolver and [scoped jobs (#86)](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues/86)
are integrated. Track live verification in [rollout issue #112](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues/112).
Use synthetic observations and disposable refs. The writer identity checks
below can run in the current repository. Use an isolated deployment target
for a staged Pages deploy or rollback.

1. Capture the current `main`, `scan-results` and `production-state` tips,
   `release` contents, released tag object, peeled source commit, matching
   Release run/attempt URL, and deployed `data/build.json`. Keep a read-only
   mirror or bundle of the refs and tags offline. Record these IDs and the
   expected previous release in the rollout issue. Check Pages source is
   **GitHub Actions**, deploying from `main`. Review active rulesets and
   inherited rules with `gh api repos/{owner}/{repo}/rulesets`.
2. Create two distinct GitHub Apps. Give each repository **Contents: read
   and write** plus the mandatory metadata read permission. Install each on
   this repository only. Record both App IDs and installation IDs. Put each
   App's client ID in the environment variable `WRITER_APP_CLIENT_ID` and its private key in the
   environment secret `WRITER_APP_PRIVATE_KEY`. Use `raw-history-writer` for the raw App and
   `production-state-writer` for the recorder. Restrict both environments
   to deployments from the protected `main` branch. A writer job mints a
   short-lived installation token for this repository after artifact checks.
   Limit that token to its Git push. Read Release evidence using the job
   token with Actions read and Contents read. Inspect the writer-token step in each run. Once ref rules are active, a missing App setting must result in a denied push by the default workflow token. Confirm the collector and site
   builder cannot request either credential. Require review of changes to
   trusted workflow and writer code on `main`.
3. Configure separate **branch rulesets** targeting exactly
   `refs/heads/scan-results` and `refs/heads/production-state`. Restrict
   creation and updates. Give only the raw writer App bypass on the former
   and only the promotion recorder App bypass on the latter. Apply separate
   rules blocking deletion and force pushes on both refs with an empty
   bypass list. Include administrators in ordinary enforcement. Preserve
   normal PR protections on `main` and keep both Apps off its bypass list.
   Contents write is repository-wide, so protect other sensitive refs too.
4. For version tags matching `v*`, restrict creation to the maintainer's
   release identity. In a separate ruleset prohibit updates and deletion
   with no bypass. Enable immutable releases for new publications. Keep
   existing release assets and tags fixed. The release identity selects
   reviewed source on `main`. The Release workflow publishes only after CI.
   Keep both writer Apps off all tag bypass lists.
5. In staging, inspect effective rules for each branch using
   `gh api repos/{owner}/{repo}/rules/branches/BRANCH`. Exercise real
   server-side pushes to disposable protected refs. Record the authenticated
   App and ref for each successful fast-forward. Check each App is denied
   on the other's branch, ordinary writers are denied on both, the writers
   cannot force-update or delete either, and a version tag cannot be moved
   or deleted. A dry-run push does not establish server enforcement.
6. Exercise a diagnostic, a synthetic full append, a promotion, a blank-tag
   refresh and a rollback in staging. The diagnostic leaves both ref IDs
   unchanged. The full append adds one regular metadata file and its new
   compressed observation file for the same run. Inspect
   `git diff-tree --no-commit-id --name-status -r OLD NEW` and verify NEW
   has OLD as its only parent. Try a candidate that changes an old run and
   confirm rejection before push. Check a failed deploy leaves the pin
   unchanged, and compare a successful deploy's build provenance with the
   tag, register and raw tips it actually consumed.
7. Arrange a production maintenance window. Drain old writer/deploy runs,
   stage the two App environments and activate the rehearsed rules in
   coordination with #86. Confirm the jobs use their dedicated identities
   before resuming writes. Recheck effective production rules and app
   installations. With separate deployment approval, promote the existing
   verified legacy tag (or bootstrap below), check the state diff, then
   observe the next scheduled append and refresh. Attach run links, ref
   diffs, selected evidence and site provenance to the rollout issue.
   Close it when the expected writes and denials have been verified.

GitHub describes [rules and bypass actors](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets)
and [immutable releases](https://docs.github.com/en/code-security/concepts/supply-chain-security/immutable-releases).
The rules control who can advance each branch. The trusted writer checks
the exact staged tree for append-only history and pushes without force.

### Check writer identities in the current repository

Seed two branches, `rehearsal-112-raw` and `rehearsal-112-state`, and the
tag `rehearsal-112-version` with disposable synthetic history. The tag name
keeps the release workflow's `v*` trigger out of the rehearsal. Apply the
rules from steps 3 and 4 to these exact names. On each branch, grant the
corresponding App bypass only on the creation and update ruleset. Give the
tag update and deletion rules and the branch integrity rules no bypass actors.

With the two writer environments configured, dispatch **Rehearse protected
writers** on `main`. Each job mints its own App token. The jobs run in sequence,
push a child commit to their own test branch, and require GitHub to reject a
fast-forward on the other branch, rewrites and deletions on both branches,
and movement or deletion of the test tag. A successful job records the App
slug, installation ID, destination and commit in its summary. Compare them
with the expected installations and the rule insights before enabling
writer-only production updates. The workflow only writes to the three
disposable refs. Production migration and scheduled refresh have separate
evidence in step 7.

## Publish, refresh and roll back

1. For a new release, choose a reviewed commit on `main`, make a new
   version tag at that commit and push the tag with the release identity.
   For example, use `git tag -a vX.Y.Z <commit> -m "Release vX.Y.Z"` and
   `git push origin refs/tags/vX.Y.Z` with the intended version.
2. Wait for **Release** to pass. Compare the full source commit with
   `production-revision.txt`. For promotion or rollback, run **Publish
   dashboard** on `main` with the desired tag. The build consumes the
   selected release, a current register snapshot and all saved runs.
   Without history, it produces the empty dashboard. A blank tag rebuilds
   the active version without recording a promotion.
3. Verify the deployment and recorder both succeeded. Fetch the
   `production-state` tip and inspect `git show FETCH_HEAD:release` and
   `git show FETCH_HEAD:evidence/TAG` with the chosen tag. Compare
   `gh api repos/{owner}/{repo}/actions/runs/RUN_ID/attempts/ATTEMPT`
   and the deployed `data/build.json` with the release, inventory and raw
   revisions for the build. Check the newest run and history are present.

## Register and raw history

Each scan snapshots the reviewed `data/organisations` on `main`.
An inventory correction can appear at the next refresh without a software
release. Keep register changes compatible with the active software. A scan
already running during a promotion can finish with the previous scanner.

### Reviewed January 2027 inventory transition

The Co-operative Bank customer provider transferred to Coventry on 1 January
2027. Source revision 80c7038af55c2c365ac30a684fc9c282a389110b is the last
reviewed pre-transfer inventory. Older releases that still contain the former
FRN cannot publish using a new inventory that removes that identity because
their dated coverage lists are frozen. The collector continues to select and
record current main, not the historical snapshot.

For this one reviewed retirement the trusted Pages workflow uses the explicit
pre-transfer inventory with an older compatible release. It records both
selected and current commit identities in the deployment and labels every
generated HTML page and the machine-readable inventory-transition.json with
the retirement. The old assessment cannot assert a separate current provider.
It never transfers fresh observations to the old ID. Other missing or changed
released identities are errors, not an automatic fallback.

After a tested release containing the new roster is promoted, the same
workflow selects current main again and the notice disappears. Verify the
live build/register provenance and both transferred login endpoints, including
absence of the former ID. Remove this explicit compatibility bridge only when
rollback to releases containing the former identity is no longer supported.
Never change raw observations or reuse a tag.

Run metadata and observations live under `data/raw/<year>/` on
`scan-results`. Older observations retain their original format, scanner
identity and register information. Every build assesses all saved runs with
its selected release and register. The raw writer stages only the new pair,
runs `check-raw-append.py` from the trusted workflow checkout in the raw
worktree, commits that exact index and pushes a fast-forward. After a
concurrent change, refetch and revalidate against the new parent.

## Failure and recovery

- If release CI or publication fails, keep the active release. Inspect any
  incomplete draft before retrying. Use a fresh version tag for a corrected
  revision.
- If resolution fails, check GitHub API availability, the run attempt and
  ref rules against the last verified evidence. Restore access or promote
  another verified release. If the old attempt was deleted, release a
  reviewed compatible revision under a new tag with fresh CI.
- If build or deployment fails, the old pin remains active. If Pages
  succeeds but the recorder rejects a stale parent or cannot push, compare
  the deployed provenance with the current pin. Fix the credential or
  policy problem, then rebuild and deploy the intended tag from fresh
  state. A blank-tag refresh restores the recorded version.
- To recover the last verified release, use the saved state history to
  identify its tag, source and attempt. Check the current register and all
  stored raw formats are readable by that version. Dispatch that tag,
  compare the deployed build and new state commit, then verify a blank-tag
  refresh. If historical software cannot read today's inputs, release a
  compatible fix under a new tag.
- If collection saves results but publication fails, retry a blank-tag
  refresh. If raw integrity is in doubt, suspend writes, preserve both
  tips and compare against the offline copy. Investigate and approve a
  recovery separately. Release rollback leaves raw observations intact.

## Check a candidate against stored history

Pages builds with the selected release and the exact register and raw commits captured for that deployment. Before uploading, it compares every stored run and observation pair with the candidate's history and per-run exports. It checks the declared observation count and run identity, the distinct observed web host total, and the organisations in each per-run export against the selected register. A reader or register error stops the deployment.

To rehearse offline, extract the intended register and raw commits into separate directories. From the candidate source checkout run `go run ./cmd/pqtracker build -orgs /path/to/data/organisations -raw /path/to/data/raw -out /fresh/site`. Then run `python3 /path/to/main/scripts/check_replay.py /path/to/data/raw /fresh/site --register /path/to/data/organisations`. Use a fresh destination and pass `--empty` only for the initial deployment without a raw branch.

After a schema 3 run has been published, use a schema 3 compatible release (v0.5.0 or later) for rebuilds. Older readers reject the new metadata. Preserve raw history and use the archived Pages artefact for a presentation-only recovery.

For the historical boundary, reader and register `43440a1` can read `8297ec1` (plain JSON Lines). The gzip observations added in `16b799c` require a newer reader. Register `9eaa5fd` was used for that scan. Preserve each stored format and select a compatible release on rollback.

## Actions jobs and artifacts

| Job | Repository token permissions | Handoff |
| --- | --- | --- |
| Daily scan · select | Contents read, Actions read | Supplies the expected scanner and current inventory revisions to the collector, validator and writer. |
| Daily scan · collect | Contents read | Runs the selected scanner. Only a full run uploads a candidate and exports its immutable artifact ID. |
| Daily scan · validate | Contents read | Downloads that ID, checks the expected source revisions and reads the candidate using the trusted reader on the workflow commit. |
| Daily scan · append | Contents write | Downloads the same ID, adds the validated pair to `scan-results` and exports the resulting commit. |
| Publish dashboard · build | Contents read, Actions read | Takes a fresh snapshot of the register and raw history, verifies the build metadata, then uploads a Pages artifact named for the run and attempt. A daily refresh requires the appended commit in that history. |
| Publish dashboard · archive | Contents write | Preserves the exact tar downloaded by artifact ID on `pages-archive` before deployment. |
| Publish dashboard · deploy | Pages write, ID token write | Deploys the artifact named by its successful build in the same workflow run. |
| Publish dashboard · record | Contents write, Actions read | After a successful tag deployment, records that build's selected revision and evidence on `production-state`. |
| Publish dashboard · confirm | Actions read, Contents write, Deployments read | Matches the Pages job and environment evidence for the original attempt before confirming the archived tar. |

The daily refresh call declares the combined permission ceiling required by
the reusable Pages workflow. The call has no runner. The called jobs receive
the individual permissions above. An organisation-only diagnostic stops
after collection. A blank-tag refresh deploys and confirms the archive.

The raw writer and release recorder initially use the repository's Actions token to preserve
the existing schedule. To switch their Git pushes to separate GitHub Apps,
use the `raw-history-writer` and `production-state-writer` environments.
Restrict each environment to protected `main`. In each, set the secret
`WRITER_APP_PRIVATE_KEY` and then the variable `WRITER_APP_CLIENT_ID` for
that environment's App. A configured App must issue a token for its writer
job to proceed. Test both identities in staging before activating production
ref rules. Each token needs Contents write for this repository. The recorder
reads Release evidence with the job's Actions token.
