# Run the first live scan and check the results by hand
labels: task, quality

## Goal
Before publishing, confirm the scanner's answers are right on real servers. Cross-check a sample against independent tools.

## Context
- Run the "Daily scan" workflow by hand (Actions, then Run workflow), or locally: `go run ./cmd/pqtracker scan`.
- Independent checks for a sample of about 20 hosts: Cloudflare Radar's post-quantum check (https://radar.cloudflare.com/post-quantum, also available via the Radar API `post_quantum/tls/support`), `openssl s_client -groups X25519MLKEM768` with OpenSSL 3.5 or later, and a browser's security panel.
- Check the CDN/own classification on the same sample against DNS (`dig`) and response headers (`curl -sI`).
- The assessment is in `internal/assess`. Any disagreement becomes a test case there before the code is changed.

## Done when
- [ ] The sample table (host, our answer, independent answer) is attached to this issue.
- [ ] Every disagreement is explained or fixed, with a regression test.
- [ ] Every host that is repeatedly Unknown is investigated (blocked? wrong host?).
