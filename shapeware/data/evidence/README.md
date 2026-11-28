# Data management evidence

Measured on macOS arm64 with Go 1.26.1 and Python 3.15.2. The app ran with
e2efake authentication, fixture spreadsheets and disposable state. The
judge used a fresh HOME and TMPDIR per run.

| Check | Measured result |
|---|---|
| bashy conform spec check | Exit 0, no output |
| DAG source, build and test | 106 PASS, 0 FAIL, 0 TBD |
| Certification, cert.json | 3/3 reference runs with 106 PASS per run, candidate verdict PASS, 0 noisy assertions |
| Mutation, four parallel shards | 739/739 killed |
| go test -count=1 ./internal/... . | Exit 0, 10 packages passed, 2 had no test files |
| Route golden | LAN status and headers matched all 10 Data routes |

| Shard log | Killed |
|---|---|
| mutate.0-of-4.log | 185/185 |
| mutate.1-of-4.log | 185/185 |
| mutate.2-of-4.log | 185/185 |
| mutate.3-of-4.log | 184/184 |

Spec check and certification used the bundled judge. The four mutation
shards used standalone conform at e85d16b, built offline from the cached
module because the bundled judge lacks shard flags. Run the DAG mutate
target with CONFORM set to that binary and SHARDS=4, SHARD=0 through 3.

The Go regression and route golden measurements are from the original lift.
The Go regression ran from a scratch checkout with a short TMPDIR. A first
run using a deeper scratch path reproduced the baseline Reports test failure.
The parent XLSX filename exceeded the library's 207-character path limit.
The full suite passed with the shorter scratch path.
