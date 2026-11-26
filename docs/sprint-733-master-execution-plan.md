# Sprint 733 — ClassGo sub-apps and Bashy shaping pilot: review, triage, master execution plan

Planning only (2026-11-26). No engineering has started.

## Context

Sprint 733 (7 stories, `docs/todo/*-s0..s6-*.md`) splits ClassGo's routes into four sub-apps (Local Check-in, Learning, Operations, Reports) inside the same binary, then pilots Bashy shaping on one report view. S0 is a review gate: nothing in S1–S4 may start without the owner's explicit approval, and S5 (AWS) and S6 (private rehearsal) each need separate approval or a recorded deferral.

This document is the S0 review plus the execution plan. It authorizes no engineering. S1–S4 start only when the start gate below is met. S5 and S6 are recorded as deferred. Nothing here authorizes AWS provisioning, opening a private deployment, or pushing.

## Start gate: sprint 732 must be completed first (owner, 2026-11-26)

Sprint 733 does not start until sprint 732 ("Shared shaping ledger", same `software-shaping` epic) is completed. On 2026-11-26, 732 was in backlog with 0/7 stories closed, and was itself held behind sprints 726 and 730. So 733 sits behind 726 → 730 → 732.

The gate applies to the whole sprint, including S1 and S2, which have no technical dependency on 732.

Consequences:

- **S3 and S4 target the post-732 shaping path.** 732 changes what group shaping records (rationale, prediction, actor, standing per attempt across undo/restore, the contractor pull/push hop). The S4 proof should exercise that ledger, and the S4 steps below must be re-read against 732's delivered behavior.
- **Tooling must be re-pinned.** The conform judge version is read from the Bashy source at that time, not from this document.
- **Re-validate before starting.** The code facts below were inspected at ClassGo `4449383`. When 732 closes, re-check `main.go` for route drift (101 registrations at inspection) and refresh the tooling facts.

## S0 review verdict: approve with conditions

The partition is sound and low-risk as a registration-only refactor. Three findings change how the sprint has to run:

1. **No test exercises the real route wiring.** All 101 routes (96 in `main.go`, 5 from `scheduler.RegisterRoutes`) are registered inline in `main()`. Go tests call handler methods directly; `lan_only_test.go` and `logout_cloud_test.go` hand-copy route tables. A middleware wrapper dropped during S2 would pass `make test`.
2. **The browser baseline is mostly skipped by default.** 53 of 57 Playwright specs skip unless `CLASSGO_TEST_ADMIN_USER`/`PASS` are set. Without them only mobile check-in/out and cloud-SSO run.
3. **S3 and S4 need a current Bashy toolchain.** They require the conform judge (lint, reference runs, mutation), `bashy shape scope`, and the mounted-site contractor path, plus a Linux container lane for the group-shaping harness.

Pre-existing issues found during the review are tracked separately and stay out of the partition diff, per S2. One documentation issue is public-safe to note: `CLAUDE.md` describes `internal/scheduler/` as the cron runner (it is the job monitor UI; gocron is started in `main.go`) and lists the kiosk and check-in routes as public although they are LAN-gated.

## Triage

| Story | Prio | Verdict | Size | Blocked by |
|---|---|---|---|---|
| S0 review | p0 | Review done by this document; implementation approval waits on the gate | — | Sprint 732, owner approval |
| S1 baseline | p0 | Ready once gated; needs new test-only work, not just a test run | M | Sprint 732; admin test credentials for the full browser run (else recorded as skips) |
| S2 partition | p1 | Ready after S1; registration move + ownership map | M | S1 |
| S3 weekly report view | p1 | Feasible; `student-weekly-summary` already exists | L | S2, post-732 Bashy, pinned conform build |
| S4 local AOC proof | p1 | At risk: needs post-732 Bashy + Linux container lane; steps to be re-read against 732 | L | S3 |
| S5 AWS demo | p3 | Record deferral | — | Separate approval |
| S6 private rehearsal | p3 | Record deferral | — | Separate approval |

## Execution plan

Starts only after the start gate is met. One branch, one commit per story.

### S1 — Baseline (test-only changes; no production code touched)

1. Record the baseline revision and environment (Go version, Playwright version, config keys in effect) in `docs/baseline/sprint-733.md`.
2. **Route wiring golden** — new `e2e/tests/route-matrix.spec.ts`, no admin credentials needed. For each registered path, probe as (a) anonymous LAN and (b) anonymous with `X-Forwarded-Prefix`; record status, `Location`, `Cache-Control`, and content type into a committed golden file. This distinguishes the middleware tiers black-box against the real binary. Limitation to record: anonymous probes cannot tell `RequireAdminAPI` from `RequireSuperAdminAPI`; an admin-session pass covers that when credentials are present.
3. **Fill the Go gaps** with characterization tests that pin current behavior:
   - `internal/reports`: every builder against a synthetic attendance/tracker fixture; JSON shape golden; role scoping.
   - `internal/backup`: backup → wipe → restore → compare.
   - `/api/tracker/respond`: atomic commit and its error branches.
   - Profile save: the user path auto-assigns tasks, the admin path does not.
   - Enroll/unenroll, teacher schedule save, rooms, time-off handlers.
   - Synthetic legacy-install fixture: an old-schema database plus a minimal legacy credential store generated in code, exercising `MigrateDB` and `MigrateUsersFromMemos`.
4. Run `make test` and `make test-e2e`; store results with every failure, skip, and venue limitation listed (the e2e server reads the repo-root `config.json`; the cloud-SSO stack rewrites it temporarily; no teacher-attendance browser spec exists).

### S2 — Partition (behavior-preserving)

1. Move registration out of `main()` into `internal/handlers/routes.go` (`(a *App) RegisterRoutes(mux, staticFS)`) plus `routes_shared.go`, `routes_checkin.go`, `routes_learning.go`, `routes_operations.go`, `routes_reports.go`. Each line moves verbatim with its wrappers. Scheduler monitor routes stay conditional on gocron start in `main.go` (Operations-owned), as does the outer `AllowPrivateNetwork(OutpostSSO(mux))`.
2. Bucket assignment (Shared 15, Check-in 23, Learning 20, Operations 39, Reports 4). Ambiguous routes resolved by story wording:
   - PIN admin + audit routes → Check-in. `/api/tracker/due|respond|late-signoff` → Check-in.
   - `/api/tracker/student-items*`, `/complete`, all `/api/dashboard/*` (incl. teacher schedule, rooms, my-timeoff) → Learning.
   - `/admin/profile`, `/api/v1/student/profile`, progress-summary, attendees/metrics, password-reset, scheduler UI → Operations.
   - Searches, preferences, login, account switching → Shared. `/` → Check-in.
3. Replace the hand-copied route tables in `lan_only_test.go` and `logout_cloud_test.go` with the real `RegisterRoutes`, and add an in-process Go test reading the S1 golden.
4. UI ownership: a table in `docs/sub-apps.md` mapping templates and `admin.html` sections to sub-apps. No template splitting (`admin.html` is ~3,600 mixed lines; splitting is a behavior risk with no acceptance value).
5. Optional second commit, pure file moves: split `app.go` / `api.go` / `tracker.go` handlers into per-sub-app files in the same package.
6. Re-run S1; golden and test results must be identical. `make tidy` before commit.

### S3 — Weekly report view as shapeware

1. Read the Umbrella shapeware workflow standard, the spec format, and the reverse-spec runbook; mirror the forms example. The folder design below is provisional until then.
2. Build conform at the pinned commit into a tools directory outside the repo; record its version and digest.
3. Single presentation source: extract the student weekly summary rendering from the generic renderer in `templates/reports.html` into one embedded static module (data → DOM), used by `reports.html` and by the standalone preview. `MyWeeklySummary` (`internal/reports/student.go`), role checks, and subscriptions stay in Go, untouched.
4. `shapeware/weekly-summary/`: `SKILL.md`, `CONTRACT.md`, `features.yaml`, `dag.md`, `contract.bsh` (effect cap: read + loopback serve; no write endpoints), `shaped.json`, `README.md` (quickstart + generic starter wish), `examples/` (synthetic fixtures + worked example), `checks/acceptance.bsh`, `checks/candidate.bsh`.
5. Certify: spec lint, three clean reference runs, mutation checks. Evidence synthetic only.

### S4 — Local AOC proof

1. Use a post-732 Bashy build in an isolated home.
2. Register the weekly-summary as a shaped app with three test identities (Account member, Owner, Contractor), reusing the group-shaping sandbox pattern in a Linux container.
3. Run the scenario: the account member's wish ("show the date range above the totals") queues without a build; the owner reviews the spec change and consents to the venue; the contractor builds in a work copy, verifies, and opens the mounted preview; the contractor's approve is refused; a stale candidate is refused naming both revisions; the owner approves the exact revision; the owner undoes it. Browser evidence of the served revision before and after, scrubbed.

### S5, S6

Record deferral on both cards. No action.

## Decisions needed from the owner (at the gate)

1. **Admin test credentials for the e2e baseline** — supply them, or accept a baseline with 53 specs recorded as skipped.
2. **S4 venue** — side-built Bashy plus container, or defer S4 until the installed Bashy is current.
3. **Pre-existing issues** — schedule the separately tracked stories after the partition lands.

## Verification

- S1/S2: `make test`, `make test-e2e`; route golden identical before and after S2; the S2 diff shows no path, wrapper, config, or schema change.
- S3: from a clean checkout, the README quickstart serves the fixture view and passes spec lint, three clean reference runs, and mutation checks with no AWS or private access.
- S4: the scripted AOC run passes all refusals plus undo, with browser captures.
