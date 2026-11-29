# People & Profiles evidence

Measured on macOS arm64 against the e2efake sandbox build, synthetic state, loopback only.

| Check | Measured result |
|---|---|
| bashy conform spec check | exit 0, no output |
| dag source, build, test | 127 PASS, 0 FAIL, 2 TBD |
| cert (cert.json) | verdict PASS, 3/3 baseline runs (127 PASS/run), 0 noisy assertions, contract sha256 127a2838fd937d973554a8c4294ff8e1df427af068d468b49421a3240f170e3a |
| mutate, four shards | 1198/1198 killed (0 survived) |

| Shard log | Killed |
|---|---|
| mutate.0-of-4.log | 300/300 |
| mutate.1-of-4.log | 300/300 |
| mutate.2-of-4.log | 299/299 |
| mutate.3-of-4.log | 299/299 |
