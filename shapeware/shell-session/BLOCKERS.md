# Blockers (sprint 743, story 339691f8, shell-session)

## Gate step 4 (`mutate`) is not measured

1. `SHARDS=4 SHARD=0..3 bashy dag -f dag.md mutate` failed at once in all
   four shards: `conform mutate: unknown flag "--shards"`. The host bashy's
   built-in judge (conform 0.1.1) has no shard support. The two standalone
   conform builds this host carries report the same version, and neither
   lists `--shards` in `mutate --help`. The model folders' evidence used a
   standalone conform build of a newer `main` (`CONFORM=...`) that has
   `--shards`.
2. The unsharded `bashy dag -f dag.md mutate` was started at 10:55 and
   terminated with exit 143 (SIGTERM) about 45 minutes later. It wrote no
   partial result, because the judge prints its KILLED lines only when it
   finishes. One contract run takes about 16 s (cert: 3 runs in 50 s), and
   at roughly two mutants per assertion (141 assertions) a single-process
   run needs well over an hour.

What unblocks it: run `CONFORM=<conform build with --shards> SHARDS=4
SHARD=K bashy dag -f dag.md mutate` for K = 0..3 side by side (estimated
at about 20 minutes), or run the unsharded target where it can run for
about 90 minutes. If a mutant survives, it points to a missing assertion.

Everything else in the gate was measured and is committed: spec check
clean, test 151 PASS / 4 TBD / 0 FAIL, and cert 3/3 runs with 141/141 and
no noisy assertion (`evidence/`). `go test -count=1 ./internal/... .`
passes.
