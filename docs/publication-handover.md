# Dashboard publication handover

The [daily scan workflow](../.github/workflows/scan.yml) is scheduled for 00:17 UTC. It stores a full run on the `scan-results` branch in `data/raw/<year>/` and then calls the [Pages workflow](../.github/workflows/pages.yml). A run consists of a `.run.json` metadata file and a `.jsonl.gz` or older `.jsonl` observations file with the same run ID. Pages checks the build revision, reads the stored history and deploys the resulting static site. A single-organisation diagnostic scan skips saving and publishing.

The earlier slot gives GitHub four additional hours to deliver a delayed event.
GitHub can [delay or drop scheduled events](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#schedule).
The workflow checks the UTC creation date before collection. A second scheduled
run on that date, a retry, or a run held across midnight stops before collecting.
A missing or incomplete Actions run list also stops collection. Manual runs are
separate and never qualify as scheduled evidence.

## What to monitor

Check the site's `data/latest.json` for `run_id` and `finished_at`. The latter is the UTC time recorded when that measurement completed. It stays fixed if the same run is rebuilt or published again. A completed run can include individual observations marked Unknown.

The dashboard warns when the embedded completion time is **48 hours old or older**, including when the page has sat open and no new site has been built. This allows a missed daily run and gives the next scheduled run time to finish. With JavaScript disabled, use the visible time and threshold. An HTTP 200 response or a green workflow can still accompany old data.

The same fields are available in `data/runs/<run_id>.json`. Keep them tied to raw measurements as [issue #63](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues/63) adds release and build provenance. A release tag, build timestamp or inventory revision can change independently of the latest run.

### Set up the independent check

A maintainer should run the script below with Python 3.10 or later on an always-on scheduler outside GitHub Actions. Schedule it hourly with at most one invocation running at a time and a state file on persistent storage. An existing maintainer-owned host or scheduled job service is sufficient. Keep the scheduler, state and destination accessible to a second maintainer.

```sh
python3 scripts/check_publication.py https://ctsquire.github.io/uk-post-quantum-readiness-tracker \
  --state /path/to/persistent-directory/publication-state.json
```

- Set `PQTRACKER_ALERT_URL` from the scheduler's secret store to an HTTPS endpoint that routes notifications to the maintainers' shared destination. The endpoint receives a JSON POST with `event` (`incident` or `recovered`), `incident_id`, `site`, `status` and, when known, `run_id` and `finished_at`. Failures include a `detail` field. The receiver should honor the `Idempotency-Key` header and return 2xx after accepting the event. This lets a retry after an interrupted acknowledgement reuse the same event key.
- An overdue run, missing or invalid export, future timestamp, or mismatch with the corresponding per-run export opens one incident. The state file suppresses further notifications until both public exports agree on a fresh run. A recovery notification uses the same incident ID. Retain the state file across scheduler restarts.
- Configure the scheduler to surface failed or missed invocations. Exit 2 indicates a state or delivery error in monitoring mode, and the next invocation retries a pending notification. Run with `--probe` in place of `--state …` to print an observation without contacting the destination. Probe exit 0 means fresh and exit 1 means stale or unavailable.
- Before relying on the destination, rehearse against a fixture URL and a test destination. Confirm one incident on an overdue fixture after repeated checks, and one recovery after replacing it with a fresh fixture whose per-run export agrees. Record delivery and acknowledgements in the maintainer handover.

## Restore publication

1. Confirm access to the repository, Actions runs and logs, the `scan-results` branch and **Settings → Pages**. Pages uses **GitHub Actions** as its source. Confirm that a successor can dispatch workflows, review any environment approvals and access the independent monitor. Keep a verified backup of `scan-results` and the production build and inventory revisions under maintainer control.
2. Compare the public run ID with the newest stored pair of files. If the pair is missing, inspect the **Daily scan** job for scheduling, scanner or branch-push failures. If the pair exists and Pages is behind, inspect the **Publish dashboard** jobs for CI, build, upload, environment approval or deployment failures. Keep the last published data visible while diagnosing.
3. Rebuild in a separate checkout using the known-good build revision and its matching inventory. Use the revision recorded for the successful Pages build with the current workflow, and the promoted release and matching inventory after #63. The following commands use a disposable checkout and a fresh output directory. The raw branch is read into a detached checkout.

   ```sh
   git switch --detach <known-good-build-revision>
   git fetch origin scan-results
   git worktree add --detach ../pqtracker-saved-results FETCH_HEAD
   make check
   go run ./cmd/pqtracker build -raw ../pqtracker-saved-results/data/raw -out ../pqtracker-rebuilt-site
   ```

   To rehearse with one saved run, copy both matching files below a temporary `<raw>/<year>/` directory and pass that directory as `-raw`. Use the full branch history for a normal production rebuild so historical views are retained. Check that the rebuilt latest and per-run JSON match the raw metadata and that the homepage shows the run ID, time and expected freshness.
4. When ready to restore production, dispatch **Publish dashboard** if a valid saved run already exists. If a new measurement is needed, dispatch **Daily scan** with an empty `only` field after fixing collection. The current Pages dispatch builds the resolved main revision. Use the promoted release procedure after #63, or restore a known-good production build through that procedure if a code change caused the failure. Preserve `scan-results` during rollback.
5. Run the probe against the public URL, load the dashboard and compare the served run ID and completion time with the expected saved run. The site may need a short time for caches to refresh. Confirm the monitor sends a single recovery notification once the new run is served. A rebuild of the same stale raw run can restore the site while the stale-data warning remains.

## Successor rehearsal

Have a second maintainer follow the rebuild steps against a saved run or the checked-in fixture at `cmd/pqtracker/testdata/raw`. Verify the run metadata, the stale notice without a rebuild, and the incident and recovery sequence using a test destination. Record the source revision, run ID and timestamp, the observed alerts, and any access gaps. The repository tests cover fixture behavior. Scheduler ownership, delivery to the chosen destination and a second maintainer's rehearsal are operational checks.
For a past result, follow the [publication archive lookup and recovery procedure](publication-archive.md).
