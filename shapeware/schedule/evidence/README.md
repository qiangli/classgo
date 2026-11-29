# Classes & Schedule evidence

Measured on macOS arm64 against the e2efake sandbox build, synthetic state, loopback only.

| Check | Measured result |
|---|---|
| bashy conform spec check | exit 0, no output |
| dag source, build, test | 102 PASS, 0 FAIL, 1 TBD |
| cert (cert.json) | verdict PASS, 3/3 baseline runs (102 PASS/run), 0 noisy assertions, contract sha256 cbb3fc2bc6d2fe7bfd416a9a6565920233925b71242218983b0e5b972d604398 |
| mutate, four shards | 796/796 killed (0 survived) |

| Shard log | Killed |
|---|---|
| mutate.0-of-4.log | 199/199 |
| mutate.1-of-4.log | 199/199 |
| mutate.2-of-4.log | 199/199 |
| mutate.3-of-4.log | 199/199 |
