# Reading the matched assessment history

An increase in the number of organisations reaching a level can reflect changes
in who was assessed. The comparison in `data/matched.json` separates two questions.

* **Current at the time of the scan** (`current`) counts the organisations in
  the assessment register pinned by that scan. Membership can change every day.
* **Same organisations throughout** (`matched`) counts only the IDs present in
  every pinned register in the published series. A temporary removal also drops
  that ID from the entire comparison. An empty intersection gives no rate.

For example, replaying the nine scans from 4 to 12 December 2026 with release
v1.0.1 gives 40 of 63 organisations at level 2 or higher on the first day and
228 of 384 on the last. Among the 63 present throughout, those counts are 40
and 42. Within that same group the unknown count fell from 19 to 7. Better
evidence alone can change the result.

## Reproduce the download

Use a checkout containing all assessment register commits and a built site
that passed the [replay checks](../scripts/check_replay.py). From the project
root, run the following commands with the matching raw history and site paths.

```sh
python3 -B -m unittest scripts.test_matched
python3 -B -m scripts.matched data/raw site
```

The command reads only local files and Git objects. It writes
`site/data/matched.json` after validation. It compares the public index with
each run export and checks the scan register commit against the raw metadata.
A missing commit in a shallow clone stops the build. Fetch the pinned history
before retrying. The command never substitutes the working tree for a missing
register.

## Reading schema version 1

* The top-level provenance fields come from the public index. In production,
  `org_list_commit` here describes the **build** inventory. `registers` maps
  each **scan** commit to its sorted assessment IDs. `matched_ids` lists their
  intersection. Website-only entries have no assessment and are outside both series.
* Each `runs` row has the scan's `run_id`, date and `org_list_commit`. Look
  up that commit in `registers` for the then-current membership. `added_ids`
  and `removed_ids` compare consecutive scans. Both start empty.
* The `organisations` count in each series equals `exact` plus `minimum` plus
  `unknown`. A minimum is a lower bound. `level_2_or_higher` includes exact
  levels and lower bounds of at least 2. Keep unknowns in the denominator.
* `missing_ids` lists members of that scan register without an assessment in
  the replay, for example after an organisation leaves the build inventory.
  They count as unknown. The same rule applies within the matched group.
  A new ID contributes nothing before it joins. No score transfers between IDs.

An organisation can change name and retain its tracker ID. A change of ID
starts a separate series, even for a similar name. A change of sector or
source register identifier under the same tracker ID stops the comparison for
review. Neither historical names nor shared services establish identity.

This measures **membership** under one published replay. Service lists,
available evidence and scoring rules can change. The figures can differ from
the dashboard originally published on the day. A future removal can change
earlier matched totals, so compare dates using the same download and preserve
its build and raw revisions.
