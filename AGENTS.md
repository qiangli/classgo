# AGENTS.md

This file provides guidance to AI coding assistants working in this repository.

## Build & Dev

```bash
make build        # Full build: Tailwind CSS + Go binary
make build-all    # Cross-compile classgo for 5 platforms
make package      # build-all + create release archives in dist/
make test         # Run all tests: go test -v -count=1 ./internal/... .
make tidy         # Format, vet, tidy modules
make start        # Build and start server in background (PID tracked at bin/.pid)
make start-test   # Build and start, seeded with data/csv.example into ~/.classgo
make stop         # Stop running server
make test-e2e     # Run Playwright E2E tests (headless)
make test-e2e-headed  # Run E2E tests in headed browser
make test-e2e-setup   # Install Playwright deps + Chromium
make clean        # Remove bin/ and dist/
```

**Quick Go-only build** (skip frontend): `go build -o bin/classgo .`

**Before committing Go changes**, always run `make tidy` (or manually: `go fmt ./...`, `go vet ./...`, `go mod tidy`). Go fmt enforces canonical formatting — committing unformatted code will cause the next build to produce a dirty diff.

**Run single test**: `go test -v -run TestCheckInMobile ./...`

Server listens on `:8080`. Config priority: CLI flag (`-name`) > env var (`APP_NAME`) > `config.json` > default ("LERN").

**Default home directory**: `~/.classgo/` — created on first run with sensible defaults (current user as superadmin). Contains `data/`, `classgo.db`, and `config.json`. Override with `--data-dir` or `config.json`.

**CLI flags** (all override `config.json`): `-name`, `--data-dir`, `--db`, `--port`, `--backup-dir`, `--export-dir`, `--report-dir`, and `--rebuild-db` (drop and rebuild SQLite index tables from the spreadsheet source, then continue serving). The Go module is named `classgo`, so internal imports are `classgo/internal/...`.

### Frontend Build Requirements

- **Tailwind CSS**: Requires `tailwindcss` CLI binary in repo root. Builds from `static/css/input.css` -> `static/css/tailwind.css` using templates in `templates/*.html`

## Architecture

### Package Structure

```
main.go                      # Entry point: config, DB init, routes
internal/
  models/models.go           # Data structs (Student, Attendance, TrackerItem, etc.)
  auth/                      # Session store for login/signup
  backup/                    # CSV-in-ZIP backup of classgo.db
  database/
    migrate.go               # SQLite schema + migrations (incl. one-shot Memos→users import)
    tracker.go               # Tracker items CRUD, signoff, bulk assign, auto-assign
  datastore/                 # XLSX/CSV import/export, fsnotify file watcher
  handlers/                  # HTTP handlers: check-in/out, admin, tracker, schedule, reports
  reports/                   # Report catalog + role-scoped report builders (admin/teacher/student/parent/timesheet)
  scheduler/                 # gocron jobs: scheduled report generation + email subscriptions
  scheduling/                # Recurring schedule materialization, conflict detection
  users/                     # Local credential store (username + bcrypt hash). Replaces Memos.
```

Note the two similarly-named packages: `scheduling/` is the class-schedule
engine (materializing recurring sessions, detecting conflicts), while
`scheduler/` is the background gocron runner that emits reports on a cron.

### Routing & Middleware

Uses stdlib `net/http` mux directly (no third-party router). Three middleware tiers:
- **Public** (no auth): `/`, `/kiosk`, `/api/checkin`, `/api/checkout`, `/api/tracker/*`
- **Authenticated**: `RequireAuth(...)` — `/dashboard`, `/profile`
- **Admin only**: `RequireAdmin(...)` / `RequireAdminAPI(...)` — `/admin/*`, `/api/v1/*`

All routes wrapped in `handlers.NoCache(...)`.

### Authentication (local users table)

ClassGo previously embedded the Memos server and used its `user` table as the
credential store. Memos has been removed; credentials now live in the
`users` table inside `classgo.db` (see `internal/users/`). Username convention
is unchanged: lowercased entity_id (e.g. `s001`, `t042`). bcrypt hashes are
stored in `password_hash`. SSO callers (identity in the Outpost-signed
`X-Periscope-User`) bypass this table entirely.

### Admin accounts (two tiers: superadmin + admin)

Admins are **not** in the `users` table — they map an OS account to a role via
`getAdminRole`/`resolveAdmin` (`internal/handlers/app.go`). The process owner is
always `superadmin`; everyone else comes from the `administrators` list in
`config.json`. Each entry is `{username, email?, role}` where `role` is `admin`
or `superadmin`.

- **`email` is an optional alias.** When set, the admin can log in by email as
  well as by OS username. On the LAN login form, *either* the username *or* the
  email is accepted — the email is just a key to find the entry; classgo then
  runs the unchanged OS-password login against that entry's `username`
  (`LogonUserW`/`dscl`/PAM). Matching is case-insensitive.
- **Windows: one canonical principal.** On Windows an admin name is a
  principal, `DOMAIN\user` (`findAdminRecord`/`matchAdminName`): a qualified
  typed name matches only the same configured principal (any case), the bare
  shorthand `user` resolves to the configured principal whose account part
  it is, and `LogonUserW` checks that configured principal, never a typed
  domain. `OTHER\user` is not `OFFICE\user` (403 before any password check).
  macOS and Linux keep the case-insensitive name match. `App.principalOS`
  overrides `runtime.GOOS` in tests (`TestAdminWindowsPrincipal`).
- **Web/cloud (outpost SSO):** a cloud-tunnel request whose signed email
  equals the configured `email` of an `admin` entry (case-insensitive) mints an
  admin session — even if that email isn't in the student/parent/teacher
  roster. The SSO path matches configured emails only
  (`resolveAdminByEmail`), never usernames: an email whose local part equals
  an admin's username is not that admin. A stamped `Remote-Groups=admin`
  grants nothing. A signed request keeps the caller's session as it is only
  when the active identity was minted by the SSO path for the same verified
  email (`auth.Identity.SSOPrincipal`); an identity from a LAN login or the
  switcher is never reused by a signed request, whatever its username, so
  admin authority over the tunnel always comes from a configured email
  (`TestOutpostSSO_ReuseBoundToSSOPrincipal`). A signed request that
  continues as anonymous (the logout marker is present, or the signed
  principal is empty) has every `classgo_session` cookie removed before the
  routes see it (`stripSessionCookie`), so no other session, such as a LAN
  admin's, gives it authority; logout and the login form keep working
  (`TestSignedAnonymousRequestCarriesNoSession`).
- **Superadmin is LAN-only on every path.** An SSO request is never elevated
  to superadmin: a `superadmin` email with no roster entity is rejected (403);
  one that *is* a roster entity logs in as a plain user. `IsSuperAdmin` is set
  only by the LAN OS-password login: `/admin/login` and `/admin/api/login` are
  wrapped in `RequireLAN`, and `/api/account/add` refuses `type: admin` over
  the tunnel (403). `RequireSuperAdminAPI` itself answers 404 to every
  cloud-tunnel request, whatever the session, so restore, purge, global
  tracker item deletion (`/api/v1/tracker/items/delete`), executing an
  import (`/api/v1/import/execute`; upload and preview at
  `/api/v1/import/upload` stay open to every admin, cloud included) and the
  scheduler monitor answer the LAN only. Every superadmin check goes through
  `App.SuperAdminSession` (`internal/handlers/app.go`), the check behind
  `RequireSuperAdminAPI`; a handler that allows one superadmin-only action
  on a route open to other admins calls it for that action — the `delete`
  action of `/api/v1/data` is LAN-only and superadmin-only while `save`
  stays open to every admin, cloud included. A `save` never writes a
  record's deletion state: it is an upsert that leaves `deleted`,
  `deleted_at` and `deleted_by` as they are (`saveEntity`), so saving a
  deleted record does not restore it; only the superadmin `delete` and
  `/api/v1/restore` change deletion state. Never test `IsSuperAdmin`
  directly in a handler; the admin page also offers its superadmin
  controls on the LAN only (its import preview shows Execute only to a LAN
  superadmin and a note to every other admin,
  `TestImportPreviewExecuteControl`). Plain admins keep working over the
  cloud via SSO. Adding an admin: edit `administrators` in `config.json` and
  restart (no hot-reload). Tests: `internal/handlers/admin_role_test.go`
  (resolvers), `outpost_test.go` (SSO email-admin + superadmin-cloud bar) and
  `lan_only_test.go` (`TestSuperadminIsLANOnly`, `TestDataDeleteIsLANOnly`,
  `TestDataSaveKeepsDeletionState`, `TestTrackerItemDeleteIsLANOnly`,
  `TestImportExecuteIsSuperAdminOnly`, `TestTrackerDeleteScope`).
- **Tracker item scope.** `/api/tracker/student-items/delete` needs a login
  (401 otherwise) and deletes only personal-scoped items: an admin any
  personal item, anyone else only items they created; the scope is in the
  UPDATE's WHERE (`DeleteStudentTrackerItem`). `/api/dashboard/assign-library-item`
  reads its source among personal items only and retires only an unassigned
  personal template of the same owner (`RetireLibraryItem`). Center-scoped
  items are deleted only through the superadmin
  `/api/v1/tracker/items/delete` (`DeleteTrackerItem`).
  `/api/tracker/student-items` (read and save) needs a login (401
  otherwise): an admin acts for any student; anyone else reads and creates
  only for a student they may act for (`canAccessStudent`; a student only
  for themselves) or creates their own unassigned template, and updates only
  a personal item they created. The update's scope, liveness and owner are
  in its WHERE (`UpdateStudentTrackerItem`), so a center item is never
  written there (`TestStudentTrackerItemsScope`). The save's id is 0 (a new
  item) or a positive id (an update); any other id is refused with 400
  before any write. A new item goes through the one insert branch, which
  checks the student and assigns the owner from the session
  (`InsertStudentTrackerItem`; `SaveTaskItem` refuses a negative id,
  `TestStudentTrackerItemsRejectsNonPositiveID`). `/api/tracker/complete`
  (complete and undo) needs a login and a live item assigned to a student
  (404 for a missing or deleted item, 400 for an item with no student): an
  admin acts for any such item, anyone else only for a student they may act
  for. The UPDATE's WHERE holds the item's id, scope, student and liveness,
  and the undo removes only that item's dashboard responses for that student
  and item type (`CompleteTarget`/`UncompleteTarget`,
  `TestTrackerCompleteScope`).
- **First-time setup is create-only.** The `setup` action of `/api/login`
  gives a first password through `users.SetInitialPassword` (creates the row
  or fills an empty hash, never changes an existing password). For an account
  that already has a password, setup is refused like a wrong password (401
  `Invalid credentials`, a counted failure, the tally not cleared); that
  account signs in with `login`. Signup uses the same write, and takes the
  same lockout reservation as setup and login before it changes the roster
  or issues a session (keyed on the entity its name or email names, else the
  email; refusals count, a success is recorded on the reservation,
  `TestSignupGoesThroughLockout`). Holding the reservation, signup reads
  the name and email binding again and takes the reservation of the
  account they now name if it changed. A roster email belongs to one
  entity: a signup under another name, or a name not on the roster, is
  refused, and creating the student or backfilling an empty email claims
  the email in one write that happens only while no live entity has it
  (`createStudent`, `setEntityEmail`; `TestSignupBindsAnEmailOnce`).
- **Login lockout.** `/api/login` (login, setup and signup), `/admin/api/login` and the user and admin
  adds of `/api/account/add` share `LoginLimiter` (five failures per account
  and client address lock it for 15 minutes). Keys are per account, never
  per typed form: a user is `user:<entity id>` (`userLimiterKey`), whether
  named by email at `/api/login` (login and setup) or by id at the add, and
  an email or id that resolves to no single account gets its own
  `unresolved:<value>` key; an admin is `admin:<account>` of the matched
  process owner or `administrators` record (`resolveAdminAccount`), where
  the account is the bare account name on macOS and Linux and the full
  principal `domain\name` on Windows, so every form that names the account
  (any case, the email alias, and on Windows the configured `DOMAIN\name`
  and the bare `name`) shares one budget at the admin login and the admin
  add, and two Windows principals with the same account part never share
  one (`TestAdminLockoutKeyWindowsPrincipal`). The Windows key is the
  canonical principal (`windowsPrincipalKey`): a bare `user`, `.\user` and
  `COMPUTER\user` (this machine's name, `COMPUTERNAME`) are the one local
  account the OS authenticates, so records naming it in those forms share
  one budget (`TestAdminLockoutKeyWindowsLocalAliases`). The key is
  canonicalized rather than duplicate aliases refused at config load, so
  the process owner (which `os/user` gives as `COMPUTER\user`) and a
  configured bare name share one budget without refusing a config that
  starts today. Checking the lock and
  recording the outcome are one step: `LoginLimiter.Begin` (via
  `App.beginLogin`) serializes attempts per account and address at every
  entry point, so concurrent requests cannot all pass the check before a
  failure is recorded (`TestLoginLockoutHoldsUnderConcurrency`). `Begin`
  also reserves a unit of the per-address bound (50 failures): recorded
  failures plus attempts in flight on one address never exceed it, and an
  attempt beyond it waits (`TestLoginAddressBoundHoldsUnderConcurrency`).
  The client address is `ClientIP(r)`: the socket peer (`RemoteAddr`),
  except on a request whose Outpost signature `OutpostSSO` verified (marked
  on the request context), where `X-Forwarded-For`/`X-Real-IP` name the
  client (Outpost overwrites `X-Forwarded-For` on what it signs). An
  unsigned request from a loopback peer counts by the peer. The check-in
  rate limit and audit use the same address
  (`TestClientIP_TrustsForwardedOnlyOnSignedRequest`).
- **`/api/users/search`** (people search with contact fields) is behind
  `RequireAdminAPI`; the student and teacher searches stay public.

**Upgrading from a Memos-era install:** on first start, classgo looks for a
legacy `<DataDir>/memos/memos_prod.db`. If found and the local `users`
table is empty, it does a one-shot, read-only import of usernames +
password hashes + nicknames. Idempotent; the Memos DB is never modified.
A log line `Migrated N user credential(s) from legacy Memos store` confirms
success. Operators should:

1. Back up `data/memos/memos_prod.db` before deploying the post-Memos build.
2. Start classgo; verify the migration log line and `SELECT COUNT(*) FROM users`.
3. After a week of clean operation, `rm -rf data/memos/` can reclaim disk.

The `MigrateUsersFromMemos` helper in `internal/database/migrate.go` and its
call site in `main.go` are marked `REMOVE_IN_FUTURE_RELEASE` — once every
deployment has run at least once on the new binary, both can be deleted and
the legacy DB path can be forgotten.

### Key Business Logic

- **Checkout signoff enforcement**: `/api/checkout` blocks if student has pending `requires_signoff=true` tasks. Must use `/api/tracker/respond` to submit responses + checkout atomically.
- **Auto-assign**: On profile save, system auto-assigns tracker items for missing data with grade-aware filtering.
- **Spreadsheet source of truth**: `data/tutoros.xlsx` or `data/csv/*.csv`. SQLite indexes rebuildable via `--rebuild-db`. File watcher auto-reimports on changes.
- **Reports**: `internal/reports/` exposes a catalog of role-scoped report builders behind `/reports` + `/api/v1/reports/*`. All report routes use `RequireAuth` (not admin-only); each builder filters rows by the caller's role/entity. `internal/scheduler/` runs the same builders on a gocron cron to write files into `report-dir` and drive email subscriptions.

### Data Model Notes

- `TrackerItem` (library items) vs `StudentTrackerItem` (per-student assignments) are separate structs.
- `Student.RequirePIN` + `Student.PersonalPIN` support per-student PIN override.
- `Attendance` stores both raw strings and parsed `time.Time`. The `ParseTimestamp` func strips the `Z` suffix from SQLite's `datetime('now','localtime')` output because the driver wrongly appends it.

### Data Storage

- `classgo.db` — single SQLite (attendance, entities, users, tracker, etc.)
- `data/tutoros.xlsx` or `data/csv/` — Spreadsheet source of truth
- `data/csv.example/` — Sample data (committed)
- `data/memos/memos_prod.db` — **legacy only**, read by the one-shot user
  migration on first start of the post-Memos binary. Safe to delete after
  the migration log line confirms success.

## Outpost Integration (optional)

When classgo is paired with Outpost +
cloudbox, the `outpost` block in `config.json` enables two orthogonal features
(both default off / no-op unless configured):

- **Trusted-header SSO** (`sso`, `sso_secret`) — middleware in
  `internal/handlers/outpost_sso.go` HMAC-verifies the request the cloudbox
  → Outpost chain signed. The identity is the signed `X-Periscope-User`
  only; Outpost stamps `Remote-User` equal to it, so a `Remote-User` that is
  present must be exactly one value equal to it (case-insensitive): empty,
  repeated or differing is refused with 403, checked before the logout
  marker is honoured. The session's display name is the roster name, else
  the email's local part; the unsigned `Remote-Name` and `Remote-Groups`
  are never read (the log records the signed `X-Periscope-Role`).
  ClassGo authorizes the verified email using its local roster or the
  configured administrator emails. Anonymous callers (an empty signed
  identity, or the logout marker) see the login form and carry no session:
  any session cookie on such a request is dropped.
  Unknown emails receive a 403. Cloud sessions can have admin access
  through ClassGo's administrator list. Superadmin access is LAN-only.
- **Bottom-up provisioning** (`admin_url`, `provisioning_token`) — classgo
  POSTs user grants to outpost on signup/admin-create so the granted user's
  cloudbox dashboard shows the classgo tile.
- **Cloud login button** (`cloud_login_url`) — when set, entry.html renders
  a small "SSO Login →" pill chip in the top-right corner, linking to this
  URL (usually the cloudbox tile URL, e.g.
  `https://cloud.example.com/matrix/h/<host>/app/lern/`). Hidden on cloud-tunnel
  requests (the user is on cloudbox already) and when the field is empty.
  The original kiosk + email/password login form is unchanged.

See `config.json.example` for the full block shape.

### LAN-only paths — classgo is the authoritative enforcer

Physical-presence surfaces (the front-desk kiosk, check-in/checkout, PIN
endpoints) must never be reachable over the cloud tunnel — only on the local
network. classgo owns this policy itself rather than relying on a hand-kept
path list in outpost's config:

- `IsCloudRequest(r)` (`internal/handlers/outpost_sso.go`) is the single
  cloud-origin test — true when outpost stamped `X-Forwarded-Prefix` (every
  tunnel request carries it; it's stripped on LAN-direct hits).
- `RequireLAN(next)` (`internal/handlers/app.go`) wraps a route and 404s
  cloud-tunnel callers, sitting alongside `RequireAuth`/`RequireAdmin`. In
  `internal/handlers/routes_checkin.go` it wraps `/kiosk`, `/api/checkin`,
  `/api/checkout`, `/api/status`, `/api/teacher/{checkin,checkout,status}`,
  `/api/tracker/{due,respond}` (checkout sign-off is part of checkout),
  `/api/pin/check`, and `/api/student/pin/setup`; in
  `internal/handlers/routes_shell.go` it wraps `/admin/login` and
  `/admin/api/login`.
- `RequireSuperAdminAPI` (restore, purge, import execute, the scheduler monitor) does the same
  `IsCloudRequest` 404 before its session checks, so a superadmin session made
  on the LAN cannot be used through the tunnel. The scheduler monitor's
  WebSocket also accepts only a same-origin `Origin` (or none): exactly one
  valid `http(s)` origin whose scheme, host and effective port equal the
  request's (scheme from TLS, or `X-Forwarded-Proto` from a loopback peer);
  an empty, malformed, `null` or repeated `Origin` gets 403. Brackets are
  accepted only around a valid unzoned IPv6 literal (IPv4-mapped ones
  included; `netip.ParseAddr` + `Is6`), in the `Origin` and the `Host` alike
  (`hostPort`, `TestHostPortBrackets`).

The check is **fail-safe**: a LAN attacker forging `X-Forwarded-Prefix` only
makes itself look *more* like cloud, which can only restrict it further — never
grant access. HMAC verification stays load-bearing solely for the *identity*
(trust/SSO) decision, not for this block decision.

Because classgo enforces LAN-only itself, outpost's per-app `lan_only_paths`
list is **no longer required** and should be left empty — that list was also
redundant for admin/superadmin/destructive routes, which are already gated by
`RequireAdmin*`, the LAN-only admin login and the LAN-only
`RequireSuperAdminAPI`. This is the pattern future custom
apps behind outpost should follow: declare your LAN-only routes in the app and
enforce on `X-Forwarded-Prefix`, instead of maintaining a path list in the
proxy config. The home.html tile-greying (`lanOnly` + `isCloud`) is the UI
affordance; `RequireLAN` is the server-side enforcement that backs it. Tests:
`lan_only_test.go`.

### Config persistence — backward compat

The runtime's `saveConfig()` (triggered by PIN-mode toggles and similar
admin actions) does a read-modify-write on the on-disk `config.json`: it
overwrites only the fields it owns (`app_name`, `data_dir`, `pin_mode`,
`administrators`) and leaves everything else — `outpost`,
`port`, `db_path`, `backup_dir`, `export_dir`, `report_dir`
— exactly as the operator wrote it. The save target is the same path
`loadConfig()` read from (tracked in `App.ConfigPath`), so a config that
came from `~/.classgo/config.json` round-trips back to that same file
rather than spawning a stray `./config.json` in the cwd.

**Upgrade scenarios for existing installations:**

- **Operator has `~/.classgo/config.json` only** — Pull the new code,
  rebuild, restart. Their config is read and saved back in place. Adding
  an `outpost` block (e.g. when integrating with cloudbox) just means
  editing that file and restarting; no migration needed.
- **Operator has both `./config.json` and `~/.classgo/config.json`** —
  Precedence is unchanged: `./config.json` in the cwd wins. If the cwd
  file is partial (older versions of this same `saveConfig` could only
  persist 5 fields), the operator needs to ensure their `outpost` block
  lives in whichever file actually wins. Look at the startup line
  `WARN: outpost.sso is on but outpost.sso_secret is empty` to detect a
  loaded config that's missing the secret.
- **First-run on a fresh host** — Unchanged: `initHomeDir` creates
  `~/.classgo/config.json` with sensible defaults, and `saveConfig`
  writes back there. Operator pastes the `outpost` block once and it
  sticks across pulls, tests, and PIN-mode toggles.

Tests covering this live in `internal/handlers/save_config_test.go`.

## Testing

Integration tests using `httptest` with isolated temp databases. `setupTest(t)` creates a temp SQLite, runs migrations, parses real templates, and seeds two students (`S001 Alice`, `S002 Bob`) with `PinMode: "center"` and PIN `"1234"`. No mocks — tests hit a real ephemeral SQLite DB.

- `main_test.go` — Core check-in/out, PIN validation
- `checkin_test.go` — PIN modes, rate limiting, audit trail
- `signup_test.go` — Signup/login, profile workflow, auto-assign
- `tracker_test.go` — Tracker CRUD, role-based access, bulk assign
- `e2e_test.go` — Full user flows (signup -> login -> checkin -> checkout -> signoff)
- `internal/scheduling/engine_test.go` — Schedule materialization, conflicts

### E2E Tests (Playwright)

Playwright tests in `e2e/` use page objects (`e2e/pages/`). Setup: `make test-e2e-setup` (installs npm deps + Chromium). The test suite auto-starts a Go server with a temp DB via `e2e/global-setup.ts`.

Admin specs run against a **sandbox admin** by default: with no `CLASSGO_TEST_ADMIN_USER`/`PASS` set, global setup builds `bin/classgo-e2e` with `-tags e2efake` and logs in as the user running the suite with a random per-run password (`internal/auth/fake_e2e.go`). The OS is never asked and no real account is used. Normal and release builds never include that authenticator (`TestNormalBuildUsesOSAuthenticator`); the e2efake binary logs a warning at startup and must never be deployed. Set `CLASSGO_E2E_FAKE_ADMIN=0` to skip the admin specs instead. Live testing with real people goes through shaping: fix the issue as a shaped change, or file an issue that feeds back into the build.

## Release

GitHub Actions triggers on `v*` tags. Release workflow cross-compiles Go only — does NOT build frontend. Frontend must be pre-built before tagging.

## Shapeware

This repo has shapeware: run `bashy --bashsharp shapeware/index.bsh`
