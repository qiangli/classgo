# shell-frame evidence

Measured on macOS arm64 against the e2efake sandbox build, synthetic state, loopback only.

| Check | Measured result |
|---|---|
| bashy conform spec check | exit 0, no output |
| dag source, build, test | 142 PASS, 0 FAIL, 1 TBD |
| cert (cert.json) | verdict PASS, contract sha256 31df29c71dda... matches CONTRACT.md |
| mutate, four shards | 288/288 killed (mutate.K-of-4.log) |

The four mutate shards ran with a standalone conform that supports `--shards`
(the judge inside bashy 0.1.1 does not), as `CONFORM=<that build> SHARDS=4 SHARD=0..3`.
Mutate was run by the sprint manager after the worker's run hit its time limit.
