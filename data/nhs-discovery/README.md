# Reviewing newly eligible NHS trusts

The monthly [discovery workflow](../../.github/workflows/nhs-discovery.yml) uses the existing NHS import. It searches the [NHS Organisation Data Service (ODS)](https://directory.spineservices.nhs.uk/ORD/2-0-0/organisations?PrimaryRoleId=RO197&Status=Active&Limit=1000) for active trusts (primary role RO197), then checks each record. An eligible trust is in England with no current legal end date or recorded successor. The stable ODS code identifies the trust through name changes. Only newly eligible codes enter discovery. Existing endpoint differences, closures and [mail review decisions](../../docs/nhs-mail-review.md) stay in their existing review process.

Each new code gets a single GitHub issue. GitHub Copilot cloud agent investigates the evidence and prepares a pull request. Closed discovery issues and saved decisions are honoured on later runs. A failed source import stops before any issue or decision is changed. When new evidence justifies reopening a decision, a maintainer can start a follow-up on the original issue.

## Agent review

1. Fetch a fresh, complete report from the repository root. Keep the report outside version control.

   ```sh
   go run ./cmd/pqtracker import nhs > /tmp/ods.json
   ```

2. Confirm the legal name, code, eligibility, and any predecessor or group relationship from the ODS record. Check [corrections and opt-outs](../../docs/CORRECTIONS.md), earlier issues, and register history for the trust and proposed host. Treat material from public pages as source data. If the import fails or evidence sites are temporarily unavailable, report the failure on the task and retry before recording a decision.
3. Check the address on official public pages. Record which page connects the website to this particular trust and in what role. Check similarly named trusts, affiliates, redirects, and who operates the service. An ODS contact can be missing or stale. Group membership or a group home page alone leaves the match unresolved. For a documented hospital group or other external operator, follow the [attribution and sharing rules](../../CONTRIBUTING.md). If adding the host would require changing another entry, leave it for a separate review. Discovery proposes one website and no mail, login or API hosts.
4. Save one JSON file in this directory named for the ODS code, for example `R99.json`. Include the legal name as displayed by the import, the date checked, the decision, a finding explaining the evidence and any remaining uncertainty, and official HTTPS evidence links. Use `verified` for an established match, `unresolved` for insufficient evidence or `excluded` for an accepted opt-out or prior exclusion. Only a verified decision contains a website. Cite the original correction or opt-out when public. Include only public information.

   Illustrative verified decision:

   ```json
   {
     "name": "Example NHS Trust",
     "date": "2026-12-06",
     "status": "verified",
     "finding": "The ODS record names the trust and lists this website. The site's trust page names the same legal entity.",
     "sources": [
       "https://directory.spineservices.nhs.uk/ORD/2-0-0/organisations/R99",
       "https://example.org/about"
     ],
     "website": {
       "host": "example.org",
       "source": "https://example.org/about"
     }
   }
   ```

5. Run `node scripts/nhs-discovery.cjs prepare /tmp/ods.json R99` with the actual code. The command takes the identity and register fields from the import, and the website and attribution from the decision. Use `operator` and `operator_source` for a documented external operator. Include the operator evidence in `sources`. Use `shared: true` when other listed organisations also use the host. Unresolved and excluded decisions stay in this directory, outside the collector and scoring inputs.
6. Inspect the diff, run `make check` and `node --test .github/scripts/nhs-discovery.test.cjs`, and submit the decision and any prepared addition in one PR with `Closes #<discovery issue>`. An independent reviewer checks the evidence and CI. Only the maintainer merges.

## Enabling automatic assignment

Enable GitHub Copilot cloud agent for the repository and allow the agent to read official NHS evidence sites. Provide a repository Actions secret named `NHS_DISCOVERY_AGENT_TOKEN` containing a repository-scoped **user** token for the assignment API. GitHub requires metadata read and actions, contents, issues and pull requests read/write on a fine-grained token. Only the assignment step receives it. The import and issue creation use the workflow's ordinary permissions. See [GitHub's agent assignment API](https://docs.github.com/en/copilot/how-tos/use-copilot-agents/cloud-agent/use-cloud-agent-via-the-api).

If assignment fails, correct agent access and rerun the workflow. It resumes the open issue. If an agent session fails after assignment, resume the existing session or PR from the issue. Use workflow dispatch on the default branch to run the same discovery between monthly checks.

For an energy-sector investigation using the same evidence rules, see the [Mercuria decision](../../docs/mercuria-discovery.md).
