# Maintainer handover for production releases

A public GitHub Release makes a tested version available for promotion. The
**Publish dashboard** workflow selects the release used in production. Each
successful promotion adds a commit to the `production-state` branch with the
release tag and full commit ID. Daily scans and Pages refreshes use that
record. A merge to `main` can change the register or the automation. Scanner,
scoring and dashboard code continue to come from the promoted release.

## First deployment

1. Merge this workflow and wait for any earlier **Daily scan** or **Publish
   dashboard** runs using the old workflows to finish. In the repository's
   Pages settings, confirm the source is **GitHub Actions** and the
   `github-pages` environment permits deployment from `main`. The Actions
   token must be able to create and update `production-state` and
   `scan-results`.
2. Pick a reviewed commit on `main` that includes this release procedure. Make
   and push a new version tag at that commit. For example, replace
   `<commit>` below with the full commit ID.

   ```sh
   git tag -a v0.1.0 <commit> -m "Release v0.1.0"
   git push origin refs/tags/v0.1.0
   ```

3. Wait for **Release** to pass and confirm the published release includes
   `production-revision.txt`. The workflow tests that exact commit before
   publishing the binaries and revision file. Keep the release tag and assets
   fixed after publication.
4. In **Actions → Publish dashboard → Run workflow**, select `main` and
   enter the release tag. Pages checks that the published release and the
   Git tag agree on the tested commit, then builds from that commit and all
   stored runs. If there is no raw history, it publishes the empty dashboard.
   The schedule skips collection until this first promotion is recorded.
5. Confirm the workflow completed, including **Record active release after
   successful deployment**. Compare the deployed `data/build.json` with the
   release revision and `production-state`. Check that the latest run, if
   present, still appears. The next regular daily scan saves observations and
   refreshes Pages automatically. A manual full **Daily scan** also saves and
   refreshes. An organisation-only run is a diagnostic and does not publish.

For later releases, repeat the tag, CI, promotion and verification steps.
To rebuild from current saved observations without changing the active code,
run **Publish dashboard** from `main` with the tag field blank.

## Independent register and raw history

The register is the reviewed `data/organisations` directory on `main`. Merge
register corrections through the normal review process. Each scan and Pages
build takes a snapshot of `main` when it starts. The commit ID identifies the
exact register used by that job. A correction can appear at the next refresh
without a software tag. Keep register changes compatible with the currently
promoted code until any required reader changes have been released.

The dashboard and exports distinguish the scanner version and scan register
from the code and register used to assess a run. Each run ID identifies the
raw metadata and observations under `data/raw/<year>/` on the raw history
commit recorded by the build. Older records retain the scanner identity and
register information that was originally saved. All historical runs are
reassessed with the same promoted rules and the current assessment register
for a given build. A scan already running during promotion can finish with
the previous scanner. Its run metadata identifies that scanner, and its
saved results refresh Pages using the release active when publication starts.

## Failed release or promotion

- If release CI or release publication fails, keep using the active release.
  Fix the issue before creating a new tag. If a rerun left a draft with
  incomplete assets, check and clean up the draft before retrying.
- If resolution, dashboard build or Pages deploy fails, the workflow has not
  updated `production-state`. Check the failed step and dispatch a fresh run
  after fixing the cause. A blank-tag refresh continues to select the
  recorded release.
- If Pages succeeds but the final branch write fails, the site and saved pin
  can temporarily differ. Check `data/build.json` and `production-state`,
  resolve the write problem and dispatch the intended tag again. A refresh in
  that interval can redeploy the last recorded version.
- If collection saves raw results but publication fails, retry publication
  with a blank tag. The saved run is already in history.

## Rollback

Dispatch **Publish dashboard** on `main` with the last known-good release
tag. It builds that exact code against the current register and all saved
runs, and records it as active only after Pages succeeds. Verify
`data/build.json` and check the newest run and history. Leave
`scan-results` intact. Releases must retain support for stored formats if
they are to be used for rollback. If the older software cannot read a raw
format already published or the current register, ship a compatibility fix
as a new release with the desired scoring and rendering behavior.

## Actions jobs and artifacts

| Job | Repository token permissions | Handoff |
| --- | --- | --- |
| Daily scan · select | Contents read, Actions read | Supplies the expected scanner and current inventory revisions to the collector, validator and writer. |
| Daily scan · collect | Contents read | Runs the selected scanner. Only a full run uploads a candidate and exports its immutable artifact ID. |
| Daily scan · validate | Contents read | Downloads that ID, checks the expected source revisions and reads the candidate using the trusted reader on the workflow commit. |
| Daily scan · append | Contents write | Downloads the same ID, adds the validated pair to `scan-results` and exports the resulting commit. |
| Publish dashboard · build | Contents read, Actions read | Takes a fresh snapshot of the register and raw history, verifies the build metadata, then uploads a Pages artifact named for the run and attempt. A daily refresh requires the appended commit in that history. |
| Publish dashboard · deploy | Pages write, ID token write | Deploys the artifact named by its successful build in the same workflow run. |
| Publish dashboard · record | Contents write, Actions read | After a successful tag deployment, records that build's selected revision and evidence on `production-state`. |

The daily refresh call declares the combined permission ceiling required by
the reusable Pages workflow. The call has no runner. The called jobs receive
the individual permissions above. An organisation-only diagnostic stops
after collection. A blank-tag Pages refresh ends after deployment.

The two writer jobs initially use the repository's Actions token to preserve
the existing schedule. To switch their Git pushes to separate GitHub Apps,
use the `raw-history-writer` and `production-state-writer` environments.
Restrict each environment to protected `main`. In each, set the secret
`WRITER_APP_PRIVATE_KEY` and then the variable `WRITER_APP_CLIENT_ID` for
that environment's App. A configured App must issue a token for its writer
job to proceed. Test both identities in staging before activating production
ref rules. Each token needs Contents write for this repository. The recorder
reads Release evidence with the job's Actions token.
