# Sector registers

[Browse all 15 reviews](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/registers.html) or [download the summaries](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/data/registers.json). Each sector below has its own sources, refresh steps, evidence and limitations. The manifest records candidate, included, pending, excluded and unresolved counts. The units vary by source and a company can appear more than once across populations. There is no combined UK denominator.

- [Banks and building societies](banks-and-building-societies/README.md)
- [Central government](central-government/README.md)
- [Health and NHS bodies](nhs-trusts/README.md)
- [Energy and commodity trading](commodity-trading/README.md)
- [Energy and utilities](energy-utilities/README.md)
- [Telecommunications](telecommunications/README.md)
- [Insurance](insurance/README.md)
- [Retail](retail/README.md)
- [Transport](transport/README.md)
- [Technology](technology/README.md)
- [Pharmaceuticals](pharmaceuticals/README.md)
- [Manufacturing](manufacturing/README.md)
- [Education](education/README.md)
- [Professional services](professional-services/README.md)
- [Local government](local-government/README.md)

The [daily membership rules](../docs/daily-membership.md) explain how to link reviewed records to the latest results and verify overlaps. Participant observations remain separate.

## Checking a change

Follow the relevant sector instructions to regenerate evidence. Review identifier matches, exclusions and any changes in scope. Run the sector's offline tests and rebuild the site. Run `python3 -B scripts/check_registers.py site` against the output directory to check published counts against the manifests. The [monthly report](../docs/register-changes.md) compares reviewed snapshots and flags stale sources. Changes to [assessment coverage](../docs/coverage.md) require separate review.
