# Later phase: estimate the quantum computer needed to break the key types found
labels: task, research

## Goal
For each certificate key type the scanner finds (for example RSA-2048, RSA-4096, ECDSA P-256, ECDSA P-384), estimate the qubits and run time a quantum computer would need to break it, under a few clearly stated hardware assumptions. Show this next to the results.

## Context
- Tool: the Q# resource estimator in Microsoft's Quantum Development Kit (`qsharp` Python package). It takes a quantum algorithm (for example Shor's algorithm for RSA, or the elliptic-curve variant) and hardware parameters, and reports logical and physical qubits and run time.
- Key types and counts come from the `certs` field of raw records (`key_algorithm`, `key_bits`, `curve`).
- Keep this separate from the scanner (for example a `research/` folder with its own README and pinned dependencies) so the Go build stays dependency-free.
- Present estimates as ranges with assumptions spelled out, not predictions of when such a machine will exist.

## Done when
- [ ] Reproducible estimates for each key type under at least three hardware profiles, saved as data with the inputs.
- [ ] A plain-English page explaining what the numbers do and don't mean.
- [ ] The dashboard links to it from the certificate column.
