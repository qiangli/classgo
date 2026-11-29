# Classes & Schedule evidence

Measured on macOS arm64 with Go 1.26.1 and Python 3.15.2. The app ran with
`e2efake` authentication, fixture spreadsheets, synthetic SQL state, and
Outpost SSO headers in disposable per-run state directories. The judge used a
fresh `HOME` and `TMPDIR` per run.

| Check | Measured result |
|---|---|
| `bashy conform spec check shapeware/schedule` | Exit 0, no output |
| DAG `source`, `build` and `test` | 102 PASS, 0 FAIL, 0 TBD |
| Certification (`evidence/cert.json`) | 3/3 reference runs with 102 PASS per run, verdict `PASS`, 0 noisy assertions |
| `CONTRACT.md` SHA-256 | `cbb3fc2bc6d2fe7bfd416a9a6565920233925b71242218983b0e5b972d604398` |
| Mutation (4 parallel shards) | Incomplete: 4 shards ran for ~25m and were cancelled before session timeout due to the large mutant count on nested JSON arrays; `mutate.*.log` remains to be completed |
| `go test -count=1 ./internal/... .` | Exit 0, 11 packages passed, 1 had no test files (`internal/models`) |
