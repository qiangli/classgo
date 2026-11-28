# Sprint 733 — ClassGo feature apps and Bashy shaping pilot: review, triage, master execution plan

Planning only. Re-analysed 2026-11-27 (first written 2026-11-26). No engineering has started.

## Context

Sprint 733 (7 stories, `docs/todo/*-s0..s6-*.md`) splits ClassGo's routes into feature apps inside the same binary, then pilots Bashy shaping on one report view. ClassGo is in production, so every step is a **lift with minimal change**: route registration moves verbatim, and each app gets a shapeware contract describing what it does today. URLs, responses, middleware, templates, config and schema do not change.

S0 is a review gate: nothing in S1–S4 may start without the owner's explicit approval, and S5 (AWS) and S6 (private rehearsal) each need separate approval or a recorded deferral. This document is the S0 review plus the execution plan. It authorizes no engineering, AWS provisioning, private deployment work, or pushing.

## Start gate: sprint 732 — met

The owner required sprint 732 ("Shared shaping ledger", same `software-shaping` epic) to be completed before 733 starts. **As of 2026-11-27, 732 is done (8/8 stories).** The remaining precondition is the owner's S0 approval.

Re-validated at ClassGo `56b8cd0`: still 101 route registrations (96 in `main.go`, 5 from `scheduler.RegisterRoutes`), so there is no drift since the first inspection. Before S3/S4, re-pin the conform judge version from the Bashy source and re-read S4 against 732's delivered ledger behavior.

## Change from the first plan: 8 feature apps instead of 4 sub-apps

The original S2 wording had four sub-apps (Local Check-in, Learning, Operations, Reports). Learning (20 routes) and Operations (39 routes) each mixed several features with different data, users, and reach. A bucket that size can't get one clean shapeware contract or one clear effect cap.

The owner asked for a partition **by feature/service**, starting from student/staff check-in. Each app below owns one feature's data and routes. Its boundaries match the sections that already exist in `admin.html` and `dashboard.html`, so no template is split.

Owner decisions (2026-11-27):

1. **Check-in stays one app** for students and staff. They share `entry.html` and `kiosk.html`, and the features differ by user, as listed in its role table.
2. **Attendance records stays its own single app** and is not folded into Check-in. Its features also differ by user.
3. **The scheduler monitor lives in the Shell.** This was left to the planner. The one gocron runs jobs for Data management (backup, export) and Reports, so the monitor belongs to neither and stays with the platform.

## The partition (101 routes)

| # | App | Routes | UI owned (files/sections unchanged) | Reach |
|---|---|---|---|---|
| A | **Shell** (shared platform) | `/home`, `/login`, `/logout`, `/api/login`, `/api/account/{list,switch,remove,add}`, `/api/users/search`, `/api/students/search`, `/api/teachers/search`, `/api/settings`, `/api/v1/preferences`, `/api/version`, `/admin`, `/admin/login`, `/admin/api/login`, `/dashboard` (frame), `/static/`, scheduler monitor `/api/v1/scheduler/{jobs,jobs/,status,ws}` + `/static/scheduler/` — **24** | `home.html`, `account_switcher.html`, `admin_login.html`, the `admin.html` and `dashboard.html` frames, admin "scheduler" section; Outpost SSO, sessions, NoCache/RequireLAN middleware, the single gocron | LAN + cloud |
| B | **Check-in** (students + staff) | `/`, `/kiosk`, `/api/checkin`, `/api/checkout`, `/api/status`, `/api/teacher/{checkin,checkout,status}`, `/api/pin/check`, `/api/student/pin/setup`, `/api/tracker/{due,respond,late-signoff}`, `/api/admin/pin`, `/api/admin/pin/{toggle,mode}`, `/api/v1/student/pin/{reset,require}`, `/api/v1/audit/{flags,devices,dismiss}` — **21** | `entry.html`, `kiosk.html`, admin "checkin" and "audit" sections | Physical surfaces LAN-only |
| C | **Attendance records** | `/api/attendees`, `/api/attendees/metrics`, `/api/v1/attendance/edit` — **3** | admin "attendance" section | Admin, LAN + cloud |
| D | **Tasks** (tracker) | `/api/tracker/student-items`, `/api/tracker/student-items/delete`, `/api/tracker/complete`, `/api/dashboard/{all-tasks,teacher-items,progress,bulk-assign,assign-library-item}`, `/api/v1/tracker/{items,items/delete,field-values,responses,override}`, `/api/v1/admin/{user-tasks,progress-summary}` — **15** | dashboard "tasks", "my-items" and "progress"; admin "progress" | LAN + cloud |
| E | **Classes & Schedule** (incl. staff time off) | `/admin/schedule`, `/api/v1/schedule/{today,week,conflicts}`, `/api/dashboard/{my-classes,classes,enroll,unenroll,schedule,schedule/delete,rooms,my-timeoff}`, `/api/v1/timeoff`, `/api/v1/timeoff/{save,delete}` — **15** | dashboard "classes"; admin "schedule" and "staff" | LAN + cloud |
| F | **People & Profiles** (roster) | `/profile`, `/api/v1/user/profile`, `/admin/directory`, `/admin/profile`, `/api/v1/directory`, `/api/v1/student/profile`, `/api/v1/data`, `/api/v1/password-reset`, `/api/dashboard/my-students` — **9** | `profile.html`, `profile_standalone.html`; dashboard "students"; admin "data" | LAN + cloud |
| G | **Data management** | `/admin/export`, `/admin/export/{xlsx,csv,csv/zip}`, `/api/v1/import/{upload,execute}`, `/api/v1/restore`, `/api/v1/purge`, `/api/v1/purge/{bulk,preview}`; also the daily backup and export jobs, the file watcher, `--rebuild-db` — **10** | admin "import" section | Restore/purge superadmin-only; barred over the cloud by the SSO superadmin rule |
| H | **Reports** | `/reports`, `/api/v1/reports/{catalog,data,subscriptions}`; also the report cron jobs — **4** | `reports.html` | LAN + cloud |

Total: 24 + 21 + 3 + 15 + 15 + 9 + 10 + 4 = 101.

### Features by user, as they work today

Check-in and Attendance records each stay one app, but each user type gets a different set of features. The contracts record this as it works today. Any new per-role feature comes later as a shaping wish, not as part of the partition.

**B — Check-in**

| User | Features |
|---|---|
| Student | Self check-in/out on the mobile page or the kiosk; status lookup; PIN entry under the center or personal PIN mode, including first-time personal PIN setup. At checkout, sign-off tasks that are due must be answered; responses and checkout commit together in one step. |
| Staff (teacher) | Check-in/out and status on the same pages, through the teacher endpoints. No PIN, and no task sign-off gate at checkout. Can record a late sign-off for a student. |
| Admin | Runs the front-desk kiosk; sets the center PIN, the PIN requirement and the PIN mode; resets or requires a student's personal PIN; reviews and dismisses device and audit flags. Can also record late sign-offs. |
| Parent | None. |

**C — Attendance records**

| User | Features |
|---|---|
| Admin | Lists attendees and attendance metrics; corrects student and staff attendance records, with the editor recorded. |
| Student, staff, parent | None in this app. Their own attendance appears through Reports (H). |

### Links between apps (kept in-process, unchanged)

1. **Checkout sign-off, B → D.** Task responses and checkout commit in one atomic step. The route stays in B and calls the tracker store directly.
2. **Profile save auto-assigns tasks, F → D.** Saving a user's profile auto-assigns tasks; the admin profile path does not. Both stay direct calls.
3. **One scheduler, owned by A.** It runs G's backup and export jobs and H's report jobs. The monitor routes are registered only when gocron starts, as today.
4. **Shared frames.** `admin.html` and `dashboard.html` host sections from several apps. Ownership is recorded per section; the files are not split.
5. **One SQLite database, one session store, one binary.**

## S0 review verdict: approve with conditions

The partition is sound and low-risk as a registration-only refactor. Three findings change how the sprint has to run:

1. **No test exercises the real route wiring.** All 101 routes are registered inline in `main()`. Go tests call handler methods directly; `lan_only_test.go` and `logout_cloud_test.go` hand-copy route tables. A middleware wrapper dropped during S2 would pass `make test`.
2. **The browser baseline is mostly skipped by default.** 53 of 57 Playwright specs skip unless `CLASSGO_TEST_ADMIN_USER`/`PASS` are set. Without them only mobile check-in/out and cloud-SSO run.
3. **S3 and S4 need a current Bashy toolchain.** They require the conform judge (lint, reference runs, mutation), `bashy shape scope`, and the mounted-site contractor path, plus a Linux container lane for the group-shaping harness.

Pre-existing issues found during the review are tracked separately and stay out of the partition diff, per S2. One documentation issue is public-safe to note: `CLAUDE.md` describes `internal/scheduler/` as the cron runner (it is the job monitor UI; gocron is started in `main.go`) and lists the kiosk and check-in routes as public although they are LAN-gated.

## Triage

| Story | Prio | Verdict | Size | Blocked by |
|---|---|---|---|---|
| S0 review | p0 | Review done (this document); implementation waits on owner approval of the 8-app partition | — | Owner approval |
| S1 baseline | p0 | Ready; test-only work. Golden is tagged per app | M | S0; admin test credentials for the full browser run (else recorded as skips) |
| S2 partition | p1 | Re-scoped from four sub-apps to eight feature apps; same registration-only method | M | S1 |
| S3 weekly report view | p1 | Feasible; `student-weekly-summary` already exists. Becomes lift #1 of 8 (Reports) | L | S2, pinned conform build |
| S4 local AOC proof | p1 | At risk: needs the post-732 Bashy and a Linux container lane; steps re-read against 732 | L | S3 |
| S5 AWS demo | p3 | Record deferral | — | Separate approval |
| S6 private rehearsal | p3 | Record deferral | — | Separate approval |

### Lift order after the sprint (follow-on backlog, not yet filed)

Each app gets a `shapeware/<app>/` contract describing today's behavior, from the lowest risk up. None of these are part of sprint 733's acceptance.

1. H Reports: read-only (the S3 pilot).
2. C Attendance records: small, admin-only.
3. E Classes & Schedule.
4. F People & Profiles: carries the F → D auto-assign link.
5. D Tasks.
6. G Data management: destructive routes, superadmin-only (no cloud superadmin).
7. B Check-in: production front desk with the atomic checkout. Lifted last, with the strictest effect cap; the physical surfaces stay LAN-only.

The Shell (A) is not lifted as shapeware. It is the platform the other apps mount on.

## Execution plan

Starts after owner approval. One branch, one commit per story.

### S1 — Baseline (test-only changes; no production code touched)

1. Record the baseline revision and environment (Go version, Playwright version, config keys in effect) in `docs/baseline/sprint-733.md`.
2. **Route wiring golden:** a new `e2e/tests/route-matrix.spec.ts` that needs no admin credentials. For each registered path, probe as (a) anonymous LAN and (b) anonymous with `X-Forwarded-Prefix`. Record status, `Location`, `Cache-Control`, content type, and the **owning app (A–H)** into a committed golden file. Limitation: anonymous probes cannot tell `RequireAdminAPI` from `RequireSuperAdminAPI`; an admin-session pass covers that when credentials are present.
3. **Fill the Go gaps** with characterization tests that pin current behavior:
   - `internal/reports`: every builder against a synthetic attendance/tracker fixture, with a JSON shape golden and role scoping.
   - `internal/backup`: backup → wipe → restore → compare.
   - `/api/tracker/respond`: atomic commit and its error branches (the B → D link).
   - Profile save: the user path auto-assigns tasks; the admin path does not (the F → D link).
   - Staff check-in/out: no PIN and no sign-off gate (pins B's per-user features).
   - Attendance edit for both student and staff records (C).
   - Enroll/unenroll, teacher schedule save, rooms, and time-off handlers (E).
   - A synthetic legacy-install fixture: an old-schema database plus a minimal legacy credential store generated in code, exercising `MigrateDB` and `MigrateUsersFromMemos`.
4. Run `make test` and `make test-e2e`. Store the results with every failure, skip, and venue limitation listed: the e2e server reads the repo-root `config.json`, the cloud-SSO stack rewrites it temporarily, and no teacher-attendance browser spec exists.

### S2 — Partition into eight feature apps (behavior-preserving)

1. Move registration out of `main()` into `internal/handlers/routes.go` (`(a *App) RegisterRoutes(mux, staticFS)`). It calls one file per app: `routes_shell.go`, `routes_checkin.go`, `routes_attendance.go`, `routes_tasks.go`, `routes_schedule.go`, `routes_people.go`, `routes_data.go`, `routes_reports.go`. Each line moves verbatim with its wrappers. Registration order is kept where `ServeMux` precedence could matter. The scheduler monitor stays conditional on gocron start in `main.go`, as does the outer `AllowPrivateNetwork(OutpostSSO(mux))`.
2. Route assignment is exactly the partition table above (24 / 21 / 3 / 15 / 15 / 9 / 10 / 4).
3. Replace the hand-copied route tables in `lan_only_test.go` and `logout_cloud_test.go` with the real `RegisterRoutes`. Add an in-process Go test that reads the S1 golden and asserts every route's owning app.
4. Write `docs/sub-apps.md`: the partition table, the per-user features for B and C, the five in-process links, and the template/section ownership map. No template splitting; `admin.html` is about 3,600 mixed lines, and splitting it is a behavior risk with no acceptance value.
5. Optional second commit, pure file moves: split the `app.go`, `api.go` and `tracker.go` handlers into per-app files in the same package. Skip it if the diff is not trivially reviewable; production safety comes first.
6. Re-run S1. The golden and test results must be identical. Run `make tidy` before committing.

### S3 — Reports weekly summary as shapeware (lift #1)

1. Read the Umbrella shapeware workflow standard, the spec format, and the reverse-spec runbook; mirror the forms example. The folder design below stays provisional until then.
2. Build conform at the pinned commit into a tools directory outside the repo; record its version and digest.
3. Give the presentation a single source: extract the student weekly summary rendering from the generic renderer in `templates/reports.html` into one embedded static module (data → DOM), used by both `reports.html` and the standalone preview. `MyWeeklySummary` (`internal/reports/student.go`), role checks, and subscriptions stay in Go, untouched.
4. `shapeware/reports-weekly-summary/` contains `SKILL.md`, `CONTRACT.md`, `features.yaml`, `dag.md`, `contract.bsh` (effect cap: read plus loopback serve, no write endpoints), `shaped.json`, `README.md` (quickstart and a generic starter wish), `examples/` (synthetic fixtures and a worked example), `checks/acceptance.bsh`, and `checks/candidate.bsh`. The folder naming (`<app>-<view>`) is the template for lifts 2–7.
5. Certify with spec lint, three clean reference runs, and mutation checks. Evidence is synthetic only.

### S4 — Local AOC proof

1. Use the post-732 Bashy build in an isolated home.
2. Register the weekly summary as a shaped app with three test identities (Account member, Owner, Contractor), reusing the group-shaping sandbox pattern in a Linux container.
3. Run the scenario against 732's shaping ledger:
   - The account member's wish ("show the date range above the totals") queues without a build, with its reason and expected result recorded.
   - The owner reviews the spec change and consents to the venue.
   - The contractor builds in a work copy, verifies, and opens the mounted preview; the contractor's approve is refused.
   - A stale candidate is refused, naming both revisions.
   - The owner approves the exact revision, then undoes it; the ledger shows each attempt's standing.
   - Browser captures of the served revision before and after, scrubbed.

### S5, S6

Record deferral on both cards. No action.

## Decisions still needed from the owner

1. **S0 approval** of this 8-app partition, which starts S1.
2. **Admin test credentials for the e2e baseline:** supply them, or accept a baseline with 53 specs recorded as skipped.
3. **S4 venue:** side-built Bashy plus a container, or defer S4.
4. **Follow-on lifts 2–7:** file them now as unlinked backlog stories, or after S3 proves the template.
5. **Pre-existing issues:** schedule the separately tracked stories after the partition lands.

## Verification

- S1/S2: `make test` and `make test-e2e`. The route golden, including the owning app of every route, is identical before and after S2. The S2 diff shows no path, wrapper, config, template, or schema change.
- S3: from a clean checkout, the README quickstart serves the fixture view and passes spec lint, three clean reference runs, and mutation checks, with no AWS or private access.
- S4: the scripted AOC run passes all refusals plus undo, with browser captures.
