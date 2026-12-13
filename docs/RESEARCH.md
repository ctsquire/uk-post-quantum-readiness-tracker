# How we compare websites and incoming email

[Research dashboard](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/research.html) · [Data and reproduction guide](research-data.md) · [Sector definitions](research-sectors.md)

Does an organisation whose main website supports post-quantum key exchange also have that protection on its incoming email servers? We compare the two public connections in the same scan. The results describe the connections the tracker could test. They cannot establish who made a change, how the organisation protects internal traffic or how far the UK has progressed towards migration.

## Which organisations count?

We use the [assessment register](INDEX.md#scope-and-inclusion-review) for banks and building societies, central government and English NHS trusts. We count each organisation once per run, even when several use the same service. The website-only directory lacks comparable mail checks. Logins, APIs and addresses kept for reference are outside this comparison. The analysis leaves [readiness levels](METHOD.md#5-from-endpoints-to-levels) unchanged.

1. Take the main website result (HTTPS) for each organisation.
2. Set aside organisations with no listed mail service in scope. This says nothing about whether they use email.
3. For incoming mail (SMTP with STARTTLS), one positive server establishes support on **at least one** route. A negative requires conclusive negatives across all listed domains and their checked servers. Otherwise the result is unknown. A failed lookup, blocked connection or missing record cannot establish a negative.
4. If either service is unknown, count the comparison as inconclusive. The remaining organisations form the paired sample. Each contributes to exactly one outcome — both, website only, email only or neither. Among those supporting both, also count how many showed support on **every** checked mail server across all listed domains.

**Worked example.** We used the [13 December 2026 register and scoring code](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/tree/538e5018f0cdf1a23b505eb2cbd303ff24e4f1e4) and [saved history](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/tree/5577196dd60f95bc2319c1795a869a348a31be77) for run `2026-12-13T191056Z`. Of 384 organisations, 259 had no listed mail service and another 37 comparisons were inconclusive. That left 88 pairs. Nine supported both, 52 the website only, none email only and 27 neither. Six of the nine showed support on every checked mail server. See the [sector breakdown](research-sectors.md#a-worked-example) for the effect of one shared website on these counts.

The separate website totals cover the whole register. Mail totals cover organisations with mail in scope. Compare the two services on the paired sample to keep the denominator the same. If no pairs qualify, the paired percentages are undefined.

The [paired coverage report](paired-coverage.md) separates published contacts from measured protection. The [review of the 37 inconclusive comparisons](mail-inconclusive.md) explains why the example above stays at 88 pairs.

The [expanded comparison](paired-coverage.md#expanded-comparison) leaves this baseline and the collection scope unchanged. Each additional pair requires separate authorisation covering the whole run and evidence linking the mail service to the organisation. Both services must have conclusive saved results for that organisation in the same run. We count a shared service once even when several organisations use it.

## What counts as support?

Key exchange sets up a shared secret for a connection. Each tested hybrid group combines a conventional method with the post-quantum method ML-KEM. We ask two questions about each group.

- **Could the server accept it?** A targeted test offers just that group. A host may accept several groups, so the counts overlap.
- **Did our ordinary client use it?** A successful baseline connection can record one selected group. A different recorded group goes into “other”. A missing group stays unknown. Client software and preferences can change the result.

Either a successful targeted test or a recorded hybrid negotiation on the baseline can establish overall support. A non-hybrid baseline alone cannot rule it out. We require negatives for all three targeted tests, except where the mail server conclusively offered no STARTTLS. In that case the connection could not use TLS, even if individual group results are missing. Older scans testing just one group can establish a positive while leaving the others unknown. See [how the tracker interprets failures](METHOD.md#3-how-each-handshake-ends).

## How concentrated is support?

For each protocol we count distinct observed host names. One shared mail server can appear under several domains and serve many organisations. It contributes one host. A missing record or a failed lookup without a host name contributes no host. If records for a host disagree on support, that result is unknown. A disagreement about attribution separately leaves the provider unidentified.

The [provider rules](METHOD.md#4-who-handles-the-connection) use host names, DNS aliases, response headers and network evidence. They identify some content delivery networks (CDNs), hosted platforms and mail services. A CDN protects the connection to its edge. We cannot see the next connection. We keep documented organisational control separate from inferred providers. A network owner's name or a named operator in the register alone does not identify a provider for this analysis.

We rank providers by positive host count, resolving ties by name. We keep the tracker's inferred service labels separate even when services such as Azure Front Door and Azure CDN share a corporate owner. An organisation with several positive hosts at one provider counts once for that provider. It may use other providers too. These measures describe dependence in this sample and cannot estimate commercial market shares.

| Measure | How to read it |
| --- | --- |
| Largest and top three shares | Divide the positive hosts at the leading provider or providers by **all positive hosts** for the protocol. Hosts without an inferred provider remain in the denominator. |
| Herfindahl–Hirschman Index (HHI) | Among **positive hosts with an inferred provider**, square each provider's percentage share and add the squares. Two equal providers give 5,000. One gives 10,000. With no attributed positives the index is undefined. |
| Excluding the leader | Remove all hosts attributed to the first ranked provider with positives. Compare the remaining positive, negative and unknown counts with the original counts. With no such provider the counts stay unchanged. |

Always read the HHI alongside the number attributed. If most positive hosts have no inferred provider, a high HHI could describe a very small fraction of the observations. Counting distinct names reduces repeated observations of a shared host, though different names can still point to the same infrastructure.

## What changed between runs?

The daily build replays saved scans against the current register and rules. An earlier run may lack evidence for addresses now listed. Revisions to the register or method can change the entire series. Keep the method version, run ID, build, register and raw history revisions with a quoted result. Record original scan information where available. See the [data guide](research-data.md) for the downloads.

We compare consecutive runs, including separate runs on the same day. We match each organisation ID, protocol and host name. A conclusive negative followed by a positive counts as a gain. The reverse counts as a regression. A link seen in only one run enters or leaves coverage. A link with an unknown result in either of two observations stays inconclusive.

One host change may affect many matched links. The distinct host counts show how many hosts account for those gains or losses. A change between two known provider labels can overlap a gain, loss or stable result and may reflect different attribution evidence. Even two conclusive observations cannot prove a permanent change. The tracker sees one address per host from one location at a time.

## Relationship to the Newcastle study

Konstantinos Loizou and Essam Ghadafi, Newcastle University, [*Measuring Post-Quantum TLS Deployment Across UK Internet Sectors*](https://arxiv.org/abs/2608.02147), arXiv:2608.02147v1 (2026). We independently adapted questions from [sections 3 and 4](https://arxiv.org/pdf/2608.02147). The tracker has no affiliation with or endorsement from Newcastle University.

| Design choice | Loizou and Ghadafi | Tracker |
| --- | --- | --- |
| Sample | 4,665 organisations across ten sectors on 30 June 2026, with duplicate domains removed | Repeated runs over three assessed sectors, retaining organisations that share services |
| Email | Highest-priority mail exchange (MX) host per organisation | Up to five servers per listed mail domain. Saved records do not reliably establish priority |
| Key exchange | Three hybrid groups and standalone MLKEM1024 | X25519MLKEM768, SecP256r1MLKEM768 and SecP384r1MLKEM1024. No standalone MLKEM1024 test |
| Paired comparison | Organisations reachable over both protocols | Conclusive support results on both services, including the any-mail rule above |
| Concentration | Section 4.3 reports HHI across reachable endpoints | HHI among distinct positive hosts with an inferred provider, separately by protocol |

The study's June snapshot stays outside the tracker's time series. Differences in rates could reflect any of these design choices. Neither sample supports a national adoption estimate.

The paper reports confidence intervals, paired and sector tests, and predictive models with grouped validation for shared mail hosts. Here the paired sample can be small and selective, and many outcomes depend on the same hosts or providers. Treating organisations as independent trials would give misleading precision. We report counts, paired outcomes and sensitivity to shared hosts and the leading provider. These describe the observed sample without assigning a causal effect to sector or provider. See [measurement limits](LIMITATIONS.md) before quoting a result.
