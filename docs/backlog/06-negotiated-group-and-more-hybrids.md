# Record the key exchange actually agreed, and test other hybrid post-quantum methods
labels: task, scanner

## Goal
Besides "will the server accept X25519MLKEM768 if that's all we offer?", record which key exchange the server actually picks when offered the browser mix. Also test other standardised hybrid methods.

## Context
- The repository targets Go 1.24, whose `tls.ConnectionState` doesn't expose the agreed key exchange. Check whether a later Go release adds it (for example a `CurveID` field) and whether it supports more hybrid groups (such as SecP256r1MLKEM768 and SecP384r1MLKEM1024). Upgrade `go.mod` only if CI passes.
- A server that supports post-quantum but prefers a classic method is worth showing separately. See "Supports isn't always uses" in `docs/LIMITATIONS.md`.
- Raw records have a `schema` version (`internal/result`). Adding optional fields doesn't require a bump. Changing the meaning of a field does.

## Done when
- [ ] The baseline probe records the agreed key exchange (new optional field).
- [ ] Extra probes for other hybrid groups are added if supported, with tests against local servers like those in `internal/probe/probe_test.go`.
- [ ] METHOD and LIMITATIONS are updated.
