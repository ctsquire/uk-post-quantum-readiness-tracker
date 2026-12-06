# Resource-estimation research (work in progress)

`aggregate.py` summarises
the `certs` arrays in one raw JSONL run, separately counting leaf and chain
observations. These are observations, not distinct certificates or keys: a
certificate can appear more than once in a chain or across endpoints. Records
without certificates are counted separately. Unknown certificate metadata is
kept as unknown, not silently dropped.

`scan-2026-12-05-aggregates.json` was generated from
[`2026-12-05T132543Z.jsonl`](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/blob/8297ec1cb791676d8e366b17997f0f412e964fed/data/raw/2026/2026-12-05T132543Z.jsonl),
the most recent published run at the time of this work. Its Git blob is
`ae167952253d3bbbd5a47ce4e2411a7cb8ae5727` and SHA-256 is
`15d6c61e0046b8074e45b32f15ed481c29cec58a495104ff778e2bd70c7d6c4e`.
Issue #6 checked a sample; the comparison does not independently validate
every certificate observation or the uniqueness of certificate chains.

Regenerate from a checkout containing `origin/scan-results`:

```sh
git show 8297ec1cb791676d8e366b17997f0f412e964fed:data/raw/2026/2026-12-05T132543Z.jsonl | python research/aggregate.py
python -m unittest discover -s research -v
```

## Elliptic curves

`ecc.qs` accounts for the minimum-width logical circuit counts published by
Microsoft for P-256 and P-384, from Häner et al.,
[Improved quantum circuits for elliptic curve discrete logarithms](https://arxiv.org/abs/2001.09580).
The [Microsoft worked example](https://quantum.microsoft.com/en-us/insights/blogs/calculating-resource-estimates-for-cryptanalysis)
documents the count-to-estimator mapping and the four hardware models used
here. It uses the legacy QDK estimator's PSSPC layout, whose physical layout
overhead means its `algorithmicLogicalQubits` differs from the input circuit
width. The error budget is 0.333 for one run, matching the example; repeated
attempts and classical processing are not included. The profiles are assumed
hardware, not predictions of when such machines might be built.

Using Python 3.12, `pip install -r research/requirements.txt`, then
`python research/ecc_estimate.py` reproduces `ecc-estimates.json`. The pinned
legacy estimator is deprecated upstream, so future upgrades need comparison
and review rather than silent replacement. `test_ecc.py` checks the complete
saved output and the published P-256 example.

## RSA model

`rsa.qs` is Microsoft's Ekerå–Håstad resource-estimation sample at
[`2f390c2873f839ed84c0072bf06e8e4c686835ad`](https://github.com/microsoft/qdk/blob/2f390c2873f839ed84c0072bf06e8e4c686835ad/samples/estimation/EkeraHastadFactoring.qs),
with only its demonstration `Main` removed. The original license is in
`QDK-LICENSE.txt`. The algorithmic cost model follows
[Gidney and Ekerå](https://quantum-journal.org/papers/q-2021-04-15-433/),
with window sizes of 5 and the approximations noted in the sample. It uses
Q#'s repeat-estimate operation to account for repeated circuit sections.

`synthetic-rsa.json` contains randomly generated public moduli of the requested
sizes, created solely for this study. They are not from the scanner. The
generator uses 7, the same as Microsoft's reference sample. QDK traces an
abstract circuit for resource counting; it does not simulate a factoring run
or try to recover a private key. Counts may depend on the chosen model and
inputs and are not proof of performance for any particular real key. The
private factors were discarded and no private keys were retained.

`rsa_estimate.py` takes one bit size and generates a Q# logical trace, then
passes it through each hardware profile. `rsa-*.json` preserves the trace and
physical outputs. Run `python research/verify_estimates.py` to recompute all
20 cases and compare them with the saved files. This can take several minutes.

## Hardware and interpretation

All profiles use an error budget of 0.333. The two gate-based profiles use
surface-code error correction, 50 ns gate operations and 100 ns measurements;
their gate and measurement error rates are respectively 0.001 and 0.0001. The
two hypothetical Majorana profiles use Floquet-code error correction, 100 ns
gate and measurement times, measurement error rates of 0.0001 and 0.000001,
and gate error rates of 0.05 and 0.01. These are the QDK built-in models used
in the linked Microsoft example, not claims about today's machines. The full
expanded qubit, error-correction and error-budget parameters are saved in
`profile-details.json`; the estimator also makes assumptions about noise,
classical control and magic-state preparation. See the QDK estimator's output
and [model documentation](https://learn.microsoft.com/azure/quantum/overview-resource-estimator-output-data).

The saved `physical_qubits` and `runtime_ns` describe one modeled quantum run.
The algorithmic logical qubit count includes the PSSPC layout's overhead;
logical input counts are saved separately for the RSA circuit and appear in
`ecc.qs` for elliptic curves. Results omit the time or additional attempts for
classical post-processing and should not be interpreted as predictions or
precise costs for particular real keys. The dashboard's independent minimum
and maximum for each metric can come from different profiles.
