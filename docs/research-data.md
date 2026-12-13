# Using the research data

Download the [full JSON report](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/data/research.json) and the [comparison CSV](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/data/research.csv) from the same build. Each covers every saved run, oldest first. Use `run_id` as the key. Several runs can share a UTC start `date`. An empty history gives an empty `runs` array and just the CSV header.

## Reproduce a run

Keep the report with the result you cite. Read `method_version` (currently the string `"1"`) and the JSON `build` object. The CSV repeats these values on each row. The optional run fields `scanner_version`, `scan_org_list_commit` and `finished_at` record the original collection software, register revision and completion timestamp. Missing metadata is omitted in JSON and blank in CSV.

To reproduce a publication, use three sibling checkouts of the repository. Check out `build_commit` in `source`, `org_list_commit` in `inventory` and `raw_commit` from the `scan-results` branch in `raw`. Set the shell variables below to those same revisions and the reported `release`. From `source`, use a fresh output directory as in the [publication workflow](../.github/workflows/pages.yml).

```sh
go run -ldflags "-X main.version=$release" ./cmd/pqtracker build \
  -orgs ../inventory/data/organisations -raw ../raw/data/raw -out ../site \
  -build-commit "$build_commit" -org-commit "$org_list_commit" -raw-commit "$raw_commit"
```

The build replays every run against one register and one set of rules. A later build can revise historical counts. Where a revision is missing, exact reproduction may be impossible.

## Organisation comparisons in both files

Each JSON run has a `comparison` object. CSV uses the same field names and flattens nested counts, so `website.yes` becomes `website_yes`. The [method](RESEARCH.md) explains the scope and evidence limits.

| Fields | What to count |
| --- | --- |
| `total`, `website` | Every assessed organisation once, including those sharing a main website. The separate website directory is excluded. |
| `mail`, `no_mail` | Mail counts cover `total - no_mail` organisations. One positive incoming server suffices. A negative requires conclusive negatives throughout. |
| `inconclusive` | Organisations with mail listed and at least one unresolved service result. |
| `paired` | Both service results are conclusive. Use this denominator for `both`, `website_only`, `mail_only` and `neither`. |
| `both_all_mail` | Subset of `both` where every in-scope mail result was positive. |

Throughout the files, count triples split the relevant sample into `yes`, `no` and `unknown`. Show all three. For a share among conclusive observations use `yes / (yes + no)`. A zero denominator leaves the share undefined.

For example, run this Python 3 code from the output directory to check the totals and print the proportion supporting both services for each run.

```python
import json
from pathlib import Path

report = json.loads(Path("data/research.json").read_text(encoding="utf-8"))
assert report["method_version"] == "1"
for run in report["runs"]:
    c = run["comparison"]
    n = c["paired"]
    assert n + c["no_mail"] + c["inconclusive"] == c["total"]
    assert n == c["both"] + c["website_only"] + c["mail_only"] + c["neither"]
    assert c["both_all_mail"] <= c["both"]
    share = format(c["both"] / n, ".1%") if n else "No conclusive comparisons"
    print(run["run_id"], c["both"], "of", n, share)
```

## Further breakdowns in JSON

**Shared websites.** Each run's `both_website_hosts` counts distinct main website hostnames among the organisations in `comparison.both`. For example, nine organisations sharing one main website can contribute nine to `both` and just one to `both_website_hosts`.

**Sectors.** Each `sectors` entry has a [register sector](research-sectors.md) `id` and a separate `comparison`. Use that sector's denominators.

**Services.** Each `services` entry counts distinct observed hostnames within a `protocol` (HTTPS or SMTP). Missing records and failed lookups without a host add no host. The `hosts` counts include conflicting results as unknown. The separate `shared` field counts names serving multiple organisations.

| Fields | Interpretation |
| --- | --- |
| `positive_cdn`, `positive_hosted`, `positive_own`, `positive_unattributed` | Partition of `hosts.yes` by content delivery network, hosted service, documented organisational control or unresolved attribution. |
| `providers` | Each inferred provider's `name`, `hosts` and distinct organisations served by its positive hosts (`positive_orgs`). Organisations can overlap across providers. |
| `top_one`, `top_three` | Counts of positive hosts for the leading named providers. Divide each by **all** `hosts.yes` to obtain shares. |
| `attributed`, `hhi` | Only positive hosts with named providers enter the Herfindahl–Hirschman Index. Sum `(100 × provider.hosts.yes / attributed)²` across providers. The maximum is 10,000. Zero attributed positives gives `null`. |
| `without_leader` | Host counts after removing every host of the provider with most positives, breaking ties by name. Unchanged when no positive host has a named provider. |
| `algorithms` | Per `group`, `targeted` counts results when offering only that group. Several groups can succeed on one host. `negotiated` counts the group selected on the ordinary connection. |
| `baseline_other`, `baseline_unknown` | Hosts where the ordinary connection selected a different group or lacked reliable group evidence, respectively. Together with the three `negotiated` counts, these cover every observed host once. |

**Changes.** Compare with `previous_run_id` when present. Each entry in `changes` counts organisation–host links within one protocol. Links observed only in the later or earlier run are `entered` or `left`. Among links present in both, `inconclusive` means either result was unresolved. The rest satisfy `matched = gains + losses + stable_yes + stable_no`. Gains move from no to yes and losses from yes to no. Compare them with `gain_hosts` and `loss_hosts` to see how many distinct hosts changed. `provider_switches` counts matched links where both inferred provider names were known and differed.
