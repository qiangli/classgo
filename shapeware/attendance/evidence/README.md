# Attendance records evidence

Measured on macOS arm64 against the e2efake sandbox build, synthetic state, loopback only.

| Check | Measured result |
|---|---|
| bashy conform spec check | exit 0, no output |
| dag source, build, test | 49 PASS, 0 FAIL, 0 TBD |
| cert (cert.json) | verdict PASS, 3/3 baseline runs (49 PASS/run), 0 noisy assertions, contract sha256 a7dbb67ad4191fc76163a292d2710e038c67e1f66af88c813fc14f8c8d81af13 |
| mutate, four shards | 461/461 killed (0 survived) |

| Shard log | Killed |
|---|---|
| mutate.0-of-4.log | 116/116 |
| mutate.1-of-4.log | 115/115 |
| mutate.2-of-4.log | 115/115 |
| mutate.3-of-4.log | 115/115 |

Spec check, build, and test run with the bundled judge. Certification (`cert.json`)
and the four mutation shards used the standalone conform runner with `--shards` support.
Mutations were executed across four parallel shards against `CONTRACT.md` and killed
all generated mutants with 100% mutation strength.
