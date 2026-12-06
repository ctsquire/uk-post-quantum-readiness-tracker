# Verify a past Pages publication

The public `pages-archive` branch preserves the exact tar file sent to Pages. Each workflow run and attempt gets its own candidate record before Pages deployment. An independent job reads the completed attempt's Pages step and matches its job URL to the GitHub environment deployment. Its success record identifies the deployment, job, UTC success time and site digest. The successful Pages step's completion time starts the verified publication interval. The record also retains the environment success time when available. Between step start and completion the origin may already have switched, so lookup reports a gap. Later environment and release-recording steps can finish after visitors can see the new site. The release, code, assessment register and raw commit are in the candidate record. A null raw revision means the raw branch was absent.

## Find a visible result

With Python 3.12 or later and a current checkout of this repository, run the following commands. Choose a new output directory for each lookup.

```sh
git -c core.autocrlf=false clone --single-branch --branch pages-archive \
  https://github.com/ctsquire/uk-post-quantum-readiness-tracker.git archive
python3 scripts/pages_archive.py lookup archive 2026-12-06T14:45:00Z verified-site
```

Use a freshly fetched archive head when investigating recent publications. The command finds the latest verified deployment at or before the instant, checks the compressed pieces and the SHA-256 of the full tar, and extracts it. Open `verified-site/org/melton-building-society.html` and find the row containing `2026-12-06T133651Z`. Read the displayed level, including “at least”, and the reasons in that row. For another lookup substitute the organisation's register ID and scan ID. An absent page or row means the archived publication has no displayed result there. The archive describes the origin files. Individual visitors' caches cannot be determined from them.

Before the first archived publication, including the example date if it predates rollout, lookup reports a gap. The original 5 December build can be replayed with scanner/register `43440a1` and raw `8297ec1`. Label that result a **reconstruction**. On 6 December two retained Pages artifacts showed “at least 3” and “at least 2” respectively for Melton Mowbray with raw `16b799c` and equivalent register contents. Their build revisions were `64812c9` (392 files) and `8cd29ec` (394 files). A replay alone cannot certify a deployment.

## Recover an interrupted write

A failed archive preparation prevents deployment. Each prepared candidate is immutable and includes the deployment input bytes. A failed or interrupted confirmation leaves a visible gap from preparation until a later verified publication supersedes it. Failed Pages steps never produce a success entry. A new deployment attempt needs its own archive entry, even for identical bytes. Retry from the archive job with its dependent jobs, or rerun the entire workflow if the build artifact has expired. Retrying only the deployer refuses an archive entry from an earlier attempt.

Retry only the confirmation to record an already successful publication. From a checkout with its origin set to this repository, authenticate `gh` for read access to Actions and deployments and Git for write access to the archive branch. Set `GITHUB_REPOSITORY=ctsquire/uk-post-quantum-readiness-tracker` and run `python3 scripts/pages_archive.py confirm RUN_ID ORIGINAL_ATTEMPT`. This reads GitHub's evidence for that specific attempt. Repeating confirmation preserves the first entry. If GitHub can no longer establish the match, leave the candidate unresolved. A conflicting branch push fails safely and can be retried against the new head.

Allow the Pages workflow to fast-forward `pages-archive`. Protect the branch against deletion and force pushes and restrict other writers. Archive writes use a separate ref from raw history and production selection. The archive writer and lookup both use the repository copy of the script.
