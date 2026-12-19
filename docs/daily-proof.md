# Daily publication evidence

The first eligible UTC schedule date is 13 December 2026. Earlier publications predate collection. Use the [Daily publication evidence summaries](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/actions/workflows/reliability.yml) for the consecutive count and download daily-proof.json from the same run for the collector and archive references.

Before a full append, the validator reads the exact directory at the promoted scanner commit. A missing, duplicate, extra, stale or changed visit fails validation. A failed connection or absent key exchange counts as a recorded attempt with unknown outcome. The publisher compares the raw record, exported JSON, sector totals and rendered visit history before deployment. A changed link in a later release cannot inherit an earlier visit.

After a scheduled scan and again for the previous UTC day, a read-only audit checks the original scheduled attempt, matching archive and deployment receipts, new raw metadata, collector directory and public run export. A UTC date with zero or multiple schedules, a retry, a failed job or unverifiable evidence interrupts the streak. A manual scan cannot fill a gap. Schedule delays can cross UTC midnight. The report uses the creation date of the scheduled job and includes delayed completions. A rerun of the audit can recheck delayed publication without collecting anything.

On 15 December 2026 there was no scheduled event. On 16 December GitHub
created two first attempts at [00:27](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/actions/runs/49683468965)
and [15:26](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/actions/runs/49832681871) UTC.
Both published, but neither can be credited to the 15th. The [schedule guard](../scripts/schedule_guard.py)
limits repeat collection. Even when it blocks the second run, two scheduled
events still make the date ambiguous. Keep the original receipts and UTC dates.

From the repository root with authenticated GitHub CLI and Python 3.11 or newer, run `python -B -m scripts.reliability YYYY-MM-DD` for a seven-day window ending on a recent UTC date. The query uses the latest 50 scheduled jobs. Unavailable evidence never counts. A successful audit of the latest day does not by itself satisfy the release gate. Require seven consecutive verified dates and independent review before signing off reliability.
