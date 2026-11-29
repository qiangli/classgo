# Reports evidence

Measured on macOS arm64 against the e2efake sandbox build, synthetic state, loopback only.

| Check | Measured result |
|---|---|
| bashy conform spec check | exit 0, no output |
| dag source, build, test | 78 PASS, 0 FAIL, 5 TBD |
| cert (cert.json) | verdict PASS, 3/3 baseline runs (78 PASS/run), 0 noisy assertions, contract sha256 93a82692b59ab072c2f6bdb2ad97203e296f9ae74dfea5d29fcf5e1a651cbc40 |
| mutate, four shards | 909/909 killed (0 survived) |

| Shard log | Killed |
|---|---|
| mutate.0-of-4.log | 228/228 |
| mutate.1-of-4.log | 227/227 |
| mutate.2-of-4.log | 227/227 |
| mutate.3-of-4.log | 227/227 |
