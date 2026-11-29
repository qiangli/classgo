# Tasks evidence

Measured on macOS arm64 against the e2efake sandbox build, synthetic state, loopback only.

| Check | Measured result |
|---|---|
| bashy conform spec check | exit 0, no output |
| dag source, build, test | 162 PASS, 0 FAIL, 0 TBD (3 tbd features in features.yaml) |
| cert (cert.json) | verdict PASS, 3/3 baseline runs (162 PASS/run), 0 noisy assertions, contract sha256 504102e2d9405d4f998db071c8f822f08e3d30750ef7a827ea6c48c16e0437f7 |
| mutate, four shards | 1661/1661 killed (0 survived) |

| Shard log | Killed |
|---|---|
| mutate.0-of-4.log | 416/416 |
| mutate.1-of-4.log | 415/415 |
| mutate.2-of-4.log | 415/415 |
| mutate.3-of-4.log | 415/415 |
