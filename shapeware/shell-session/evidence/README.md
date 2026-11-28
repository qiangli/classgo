# Evidence (Sprint 743: first certification of shell-session)

Gate runs of 2026-11-28 on the sprint-743 tree (base `81f7d23`, the
`reference-commit`), through this folder's lifecycle targets
(`bashy dag -f dag.md <target>`). Lift only: no Go, template, route, config
or schema file changed; `go test -count=1 ./internal/... .` passes (every
package ok) after the lift.

All data is synthetic: the committed sample `data/csv.example` and this
folder's `scripts/seed/students.csv`, copied into a fresh temp state folder
per run; a synthetic `config.json` written by the launcher (administrators
with `example.test` aliases and a random `sso_secret`); the e2efake sandbox
admin with a random per-state-folder password. No real ClassGo database,
data folder, configuration, operating-system password or credential was
used, and every request went to `127.0.0.1`.

## What was judged

| Item | Identity |
|---|---|
| Reference implementation | ClassGo `81f7d23240773fc4687e0e90551b9802b574a75e`, built with `-tags e2efake` |
| Contract | `CONTRACT.md`, 141 assertions, sha256 `c2d1a1ea41c59a943a0e938853b43e648ed91fa99f1c566b7c9f607c8f93df54` (the `contract_sha256` in `cert.json`) |
| Judge | `bashy conform` 0.1.1 (the host bashy's built-in judge) |
| Go | `go1.26.1` for `build` (as `bashy dag` finds it); `cert.json` records the judge's own `go1.27.4` |

The digest `cert.json` records for the reference is that of the launcher the
`build` step writes, which names local paths; it identifies this run only.

## Results

| Target | Result | Wall |
|---|---|---|
| `check` (`conform spec check`) | no finding, exit 0 | under 1 s |
| `test` | 151 PASS and 4 TBD, 0 FAIL: 142 PASS from the acceptance lines (the 4 TBD are the lines of `admin-login-labels`, `switcher-expired-session` and `sso-switch-sticks` that state the fixed behaviour of KI-1, KI-2 and KI-3; one line of `sso-switch-sticks` already passes), then 9 PASS from `checks/gotest-refusals.bsh` | 24 s |
| `cert` | PASS: 141 of 141 assertions in each of 3 runs, fresh HOME and TMPDIR per run, none noisy (`cert.json`) | 50 s |
| `mutate` | not measured: see `BLOCKERS.md` (the built-in judge has no `--shards`; the unsharded run was terminated after about 45 min with no partial output) | |

## Read this before relying on it

- **`mutate` is owed.** The host's built-in `conform` has no `--shards`
  flag (the model folders used a standalone build that has it), so
  `SHARDS=N` fails with `unknown flag "--shards"`; see `BLOCKERS.md`.
- **The admin login is the e2efake sandbox.** It accepts only the process
  owner with the random password; a normal build's operating-system check
  is not measured here by design.
- **Security findings** (KI-5 to KI-9 in `SKILL.md`) were reported to the
  manager and are not described in this folder.
- **The venue was a shared development machine** (macOS, arm64), not a
  disposable test host; the app listened on every interface on its random
  port for the length of each run (KI-4) and served synthetic data only.
- `alone`, the stand-alone proof and a rebuild drill have not run.
- `bashy dag` prints `effect cap` warnings for `build` (`go`, `rm`, `chmod`);
  no step was refused.

## Mutate (manager run, 2026-11-28)

286/286 mutants killed in four shards (72 + 72 + 71 + 71; `evidence/mutate.K-of-4.log`),
run by the sprint manager with a standalone conform that supports `--shards`
(`CONFORM=<that build> SHARDS=4 SHARD=0..3 bashy dag -f dag.md mutate`), because the
judge inside bashy 0.1.1 cannot shard. This closes the gate step BLOCKERS.md recorded.
