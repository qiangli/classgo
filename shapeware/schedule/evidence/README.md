# Classes & Schedule evidence

Measured on macOS arm64 against the e2efake sandbox build, synthetic state, loopback only.

| Check | Measured result |
|---|---|
| bashy conform spec check | exit 0, no output |
| dag source, build, test | 102 PASS, 0 FAIL, 0 TBD (1 tbd feature in features.yaml) |
| cert (cert.json) | verdict PASS, 3/3 baseline runs (102 PASS/run), 0 noisy assertions, contract sha256 50984f8f2fc85dedbefca9ec8590cae98e41a82cc06a1988e9a75c2c9f50f451 |
| mutate, four shards | 798/798 killed (0 survived) |

| Shard log | Killed |
|---|---|
| mutate.0-of-4.log | 200/200 |
| mutate.1-of-4.log | 200/200 |
| mutate.2-of-4.log | 199/199 |
| mutate.3-of-4.log | 199/199 |
