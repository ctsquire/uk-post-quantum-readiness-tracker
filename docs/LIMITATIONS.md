# What this can't tell you

Please read this before quoting a result.

**The index covers a defined register and a separate website sample.** The national overview counts the assessed register, including entries without enough evidence for a level. The separate sample covers English metropolitan district councils and two examples in each of eleven other sectors. These are selected for verifiable identities and public evidence. They cannot estimate sector-wide or national adoption. A visit to a group, help or recruitment page describes that connection alone. See the [index guide](INDEX.md) for the denominators and time series.

**It only sees the outside.** We see what any visitor on the internet sees. Internal systems, links between organisations, staff VPNs, and data stored on disk are all invisible to us. An organisation can be well advanced internally and still score low here, or the reverse.

**It only sees what is on our list.** Level 4 means "everything we check", not "everything the organisation runs". If our list misses an organisation's main login site, so does the result. The list is curated and sourced so that gaps can be found and fixed. Please [tell us](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues/new?template=correction.yml).

**"Via a CDN" doesn't tell us about the next connection.** When a CDN handles the visitor's connection, it then makes a second connection onwards to the organisation's servers. We can't see that second connection. It might be post-quantum, classic, or (rarely) unencrypted.

**Provider identification is inferred from DNS aliases, response headers and network ownership.** A CDN that adds no recognised headers and uses its customers' addresses could be missed. The endpoint detail shows the observations used. See [METHOD.md](METHOD.md#4-who-handles-the-connection).

**Public evidence of organisational control can be hard to find.** A supplier-run sign-in or online banking service can look identical to an organisation-run endpoint from outside. Level 3 requires a public source documenting control of the endpoint's encryption settings. The dashboard can show a post-quantum result with an unverified operator even when the organisation does control the endpoint. Curated sources can go out of date, and the current list is used to assess older scans. See [METHOD.md](METHOD.md#shared-and-hosted-platforms).

**A host run by an organisation's own group counts as its own.** Some banks use online banking that their parent group runs, which group companies outside the UK may use too (Bank of Ireland UK's login is also used by Bank of Ireland in the Republic of Ireland). We count such a host as the organisation's own, so its result reflects a decision the group made, not necessarily one the UK company made alone. Nothing checks the group link automatically: it rests on a note in the list, with a public page showing the group connection. See [METHOD.md](METHOD.md#1-what-we-connect-to).

**One address, one place, one moment.** We test one address per host, from one location, once a day. Large services run many servers behind one name. A gradual roll-out can mean some of them support post-quantum and others don't on the day.

**"Supports" isn't always "uses".** The baseline records which group our ordinary Go client negotiated when it is available. Other clients can offer or prefer different groups, so this is not proof of what every visitor uses. Separate probes check what the server will accept.

**We test three post-quantum methods.** We test X25519MLKEM768, SecP256r1MLKEM768 and SecP384r1MLKEM1024; other methods are not tested. A server supporting only an untested method can still appear as "no". Older scans tested only the first method; if it was refused, their overall result is Unknown because the other methods were not measured.

**"Doesn't accept TLS 1.0 or 1.1" can only be confirmed when the server says so plainly.** Our scanner can't offer every old cipher suite (the encryption "recipe" both sides must agree on). A server that still accepts TLS 1.0, but only with a recipe we can't offer, turns us down, and that refusal looks much like a server that has switched TLS 1.0 off. We count it as "no" only when the server's refusal identifies the version as the problem. Other refusals and hang-ups without an explanation are Unknown, even if a normal modern connection worked, which withholds level 1 rather than awarding it. Some servers that really have switched old versions off will therefore show as Unknown. Scans made before we recorded alert names show Unknown for refusals for the same reason ([details](METHOD.md#3-how-each-handshake-ends)). The separate "accepts connections without forward secrecy" check, which doesn't affect the level, has a milder version of the same limit: a server that allows such connections only with a recipe we can't offer shows as "no".

**Post-quantum certificates are effectively invisible to a normal client.** A server that has both a classic and a post-quantum certificate will show the classic one to a client that doesn't ask for the other, as browsers don't yet. So "no post-quantum certificate seen" means "none shown to an ordinary visitor", not "none exists".

**Mail checks depend on where the scan runs.** Mail servers are reached on port 25, which many cloud platforms block for outgoing connections. A [separate workflow](../.github/workflows/port25-check.yml) reached Google and Microsoft mail servers from GitHub-hosted runners on 3, 4 and 5 December 2026. This is a small sample, not a guarantee that future runners or other mail servers will be reachable. Each run tests this first. If it's blocked, every mail result for that run is Unknown, not "not ready".

**Unknown means unknown.** Timeouts, blocks and errors are never counted as "not ready". Repeated unknowns for one organisation usually mean our scanner is being blocked. That's worth a correction request, not a conclusion.
