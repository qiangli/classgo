# Shell session contract (`CONTRACT.md`)

Behaviour of the session and access-control half of ClassGo's Shell (app A of `docs/sub-apps.md`): the user and admin logins, the session cookie, logout, the multi-account switcher, the login lockout, admin role resolution, Outpost trusted-header SSO with the cloud superadmin bar, and the middleware every other app relies on (`RequireAuth`, `RequireAdmin`, `RequireAdminAPI`, `RequireSuperAdminAPI`, `RequireLAN`, `NoCache`). Spec v0.1 (2026-11-28), lifted from the running app on a synthetic state folder. Nothing here reads a real ClassGo database, configuration or credential, and no operating-system password is ever used.

## How assertions are judged

- Commands run from this folder. `session` is the launcher the lifecycle's `build` step writes; it runs the app through the verbs under "Commands".
- **State model: ordered assertions against one app and one state folder.** A run starts with a fresh HOME and TMPDIR and no app. C-002 starts the app, C-132 stops it, C-133 starts it again on the same state folder, and C-136 stops it. Every assertion depends on the ones before it; C-137 to C-141 need no app.
- `{PORT}` binds on first match and applies in later steps; after the restart the port is new and is matched with `...`. The judge rewrites loopback addresses to `localhost` before comparing. In plain text, `...` matches any text.
- `{OWNER}` is the account name of the user who runs the launcher (the process owner) and `{OWNER_UC}` its upper-case spelling; `{PASS}` is the sandbox admin password the launcher makes for its state folder; `{TOKEN}` is a session token. The launcher puts the real values into request bodies and takes them out of what it prints, so no output names an account or a secret.
- `--json` outputs are compared structurally. An object without `"...": "..."` is **closed**: exactly the keys shown.
- Every other output, including the JSON bodies `request` prints, is compared as text, exactly as a console block gives it. Standard output and standard error are judged together.
- The login lockouts last 15 minutes and the SSO signature is good for 60 seconds, so a run must take less than 15 minutes; the reply of C-027, C-028 and C-061 is read within a minute of the lock.
- An assertion that pins a known bug says so and names the issue (KI-1, KI-2). Its correct behaviour is a `tbd` feature in `features.yaml`; the fix changes the assertion and closes the issue in the same change.

## The data and the configuration

The state folder is seeded with a copy of the implementation's committed, synthetic sample `data/csv.example`, plus this folder's synthetic additions in `scripts/seed/students.csv`. The launcher writes the only `config.json` the app reads, with synthetic values:

| Item | Value |
|---|---|
| `administrators` | `{OWNER}` with the email alias `Owner.Admin@Example.test`, role `superadmin`; `pat` with the alias `pat.admin@example.test`, role `admin`; `sasha` with the alias `smith@example.com` (a roster teacher's email), role `superadmin` |
| `outpost` | `sso: true` and an `sso_secret` of 32 random bytes, made once per state folder |
| admin password | 16 random bytes, made once per state folder, given to the app as `CLASSGO_E2E_FAKE_ADMIN_PASS` |

The app is the e2efake test build (`-tags e2efake`, `internal/auth/fake_e2e.go`): its admin password check accepts only the process owner, with exactly that password, and never asks the operating system. A normal build runs the same handlers with the operating system's check instead. The people the assertions use:

| Who | Email | Role in the assertions |
|---|---|---|
| S013 Nora Quinn (seed) | `nora.quinn@example.test` | sets her password at first login; locked out by five wrong passwords; SSO student |
| S014 Tess Twin, S015 Theo Twin (seed) | `twins@example.test` | two entities share an email, so it cannot log in |
| T01 Sarah Smith | `smith@example.com` | also the email alias of the superadmin `sasha`: SSO logs her in as a plain teacher |
| P001 Wei Wang | `wei@example.com` | SSO parent with a stamped `Remote-Groups: admin` |
| `{OWNER}` | `Owner.Admin@Example.test` | the process owner, superadmin on the LAN; refused over SSO |
| `pat` | `pat.admin@example.test` | a configured admin who is not the process owner: no LAN login on this build; admin over SSO |
| `mallory`, `ghost@example.test` | | neither an administrator nor on the roster |

## The routes

| Route | Who | Reach | Assertions |
|---|---|---|---|
| `/login` | anyone | LAN and cloud | C-005, C-007, C-032, C-051, C-093 |
| `/?mode=login` (the entry page's login form; the page itself belongs to Check-in) | anyone | LAN and cloud | C-006 |
| `/api/login` | student, parent, teacher | LAN and cloud | C-008 to C-030, C-135 |
| `/logout` | anyone | LAN and cloud | C-033 to C-037, C-126, C-127 |
| `/api/account/list`, `/api/account/switch`, `/api/account/remove`, `/api/account/add` | any session | LAN and cloud (adding an admin identity: LAN only) | C-078 to C-107, C-111, C-146, C-147 |
| `/admin/login`, `/admin/api/login` | administrators | LAN only (404 over the tunnel) | C-042 to C-062, C-142, C-143 |
| Outpost trusted headers on any route | cloud callers | cloud | C-108 to C-130 |
| `/dashboard`, `/api/v1/preferences` (RequireAuth) | observed for the middleware only | | C-031, C-035, C-038 to C-041, C-110, C-124, C-127 |
| `/admin` (RequireAdmin), `/api/attendees` (RequireAdminAPI), `/api/v1/scheduler/status` (RequireSuperAdminAPI, LAN only) | observed for the middleware only | | C-063 to C-073, C-114, C-115, C-118, C-119, C-144, C-145 |
| `/kiosk`, `/api/checkin` (RequireLAN) | observed for the middleware only | | C-074 to C-077, C-125 |

The pages behind the middleware (dashboard, admin frame, scheduler monitor) belong to the Shell's frame half and to other apps; only their gate is specified here.

## Rules

1. **Every Shell route answers with the no-cache headers** `Cache-Control: no-cache, no-store, must-revalidate`, `Pragma: no-cache` and `Expires: 0`, redirects included (C-005, C-033).
2. **`/login` is a redirect.** Anonymous, it sends the browser to `/?mode=login`, the entry page's login form: an email field `user-email` and a password field `user-password`, each with a label tied to it, and a `Sign In` button `login-btn` (C-005, C-006). With a session it sends an admin to `/admin`, a guest to `/kiosk` and anyone else to `/home` (C-032, C-051, C-093). It takes GET only (C-007).
3. **User login is by email and password** (`POST /api/login`, `action` `login` or none). The email matches a roster student, parent or teacher in any letter case (C-012). A wrong password and an unknown email get the same 401 `Invalid credentials` (C-014, C-015). An email that two roster entities share is refused with 200 `ok: false` whatever the password (C-016). Email and password are required (C-019); a body that is not JSON is refused (C-018); any other action is refused (C-020); other methods get 405 (C-017).
4. **First-time setup.** `action: check` tells whether a roster email has a password; an email that is not on the roster gets the same `has_password: false` as one without a password (C-008, C-010, C-011). `action: setup` sets the password of a roster email that has none, at least 4 characters (C-021), logs the user in and sends them to `/profile` (C-009); for an email that is not on the roster it answers a generic refusal (C-022). Setup only ever gives a first password, through a create-only write: for an account that already has a password it is refused like a wrong password, 401 `Invalid credentials` with no session, whatever password is sent, and it counts as a failed login without clearing the account's earlier failures (C-170); that account signs in with `action: login`.
5. **The session cookie** is `classgo_session`, a random token, `Path=/`, `Max-Age=28800` (8 hours), `HttpOnly`, `SameSite=Lax` (C-009, C-012, C-048). A login in a browser that has no valid session starts a new one; a login in a browser with a valid session adds the identity to it (rule 9). Sessions live in the app's memory and end with it (C-134).
6. **The login lockout.** The client address is the direct peer's (socket) address; `X-Forwarded-For` (its first entry) and `X-Real-IP` name the client only on a request whose Outpost signature (rule 13) has been verified, as Outpost overwrites `X-Forwarded-For` on what it signs. Every other request, from a loopback peer or not, unsigned or badly signed, counts by its peer, and the check-in audit records the same address (C-165). Five failed user logins for one account from one client address within 10 minutes lock that account for that address for 15 minutes: the fifth failure still answers 401 (C-026), and from then on even the right password, and a setup for that email, answer 429 `Too many failed attempts. Please try again later.` with `Retry-After` of 15 minutes (C-027, C-028). Another email from the same address is not locked (C-029). The count is kept per account, by the account's entity id, whatever letter case or form names it, so the user login, first-time setup and the switcher's user add (rule 9) spend one budget (C-166, C-167); an email or id that resolves to no single account has a separate count of its own. Signup (`action: signup`) gives a first password too, so it takes the same reservation before it changes the roster or issues a session: keyed on the entity its name names, else the one its email names, else its email; a locked account or email answers 429 and nothing is created, a refused signup counts as a failure and a good one records its success (C-175). Once it holds the reservation, signup reads the name and email binding again and, if they now name another account, takes that account's reservation instead. An email already on the roster belongs to that entity only: a signup under another name, or under a name not on the roster, is refused (`This email is already associated with a different account.`, a failure), and creating the student or backfilling an empty email claims the email in one write that happens only while no live roster entity has it, so concurrent signups bind one email to one entity at most (C-179). Unknown emails and refused setups count as failures. A success clears the account's count. Checking the lock and recording the outcome are one step per account and address: concurrent attempts on one account from one address run one at a time, each seeing the outcome of the one before, so a burst of wrong passwords through the user login, setup and the switcher's adds together gets exactly five credential checks and 429 for the rest (C-172); the admin login and admin add do the same. A separate bound of 50 failures from one address across all emails locks the address for 15 minutes (not driven here; `internal/handlers/login_limiter.go`). Each attempt reserves capacity on that bound together with its account reservation: the address's recorded failures plus its attempts in flight never exceed the bound, and an attempt beyond it waits for one to end, so concurrent attempts on different accounts from one address cannot pass the bound before their failures are recorded (C-176, with the bound lowered to 10). The counts live in memory and a restart clears them (C-135). The admin login has the same lockout keyed on the matched account (the process owner or the `administrators` entry the identifier resolves to), never on the typed form, so every letter case of its username, its other forms that name the same account (on Windows the configured `DOMAIN\name` and the bare `name`, rule 8) and its email alias share one budget (C-058 to C-061, C-168), and another admin is not locked by it (C-062). On Windows the key is the canonical full principal, `DOMAIN\user`, so two principals with the same account part in different domains never share one (C-177, a Go test). A local account has one canonical form whichever way a record names it: a bare `user`, `.\user` and `COMPUTER\user` (this machine's name) are the account the OS authenticates as `.\user`, so records that name it in those forms share one budget (C-180, a Go test). The password is still checked for the account as resolved in rule 8.
7. **Logout** (`/logout`, any method) deletes the whole session (every identity), clears the cookie (`classgo_session=` with `Max-Age=0`) and redirects to `/login` (C-033 to C-037). Over the cloud tunnel it also sets `classgo_logout=1` with `Max-Age=10`, and while that marker lasts the trusted headers mint no new session, so the redirect lands on the login (C-126, C-127). The marker is honoured only after the signed request passes the Remote-User check of rule 13: with the marker, a differing, empty or repeated Remote-User is still refused with 403 (C-173). While the marker lasts the signed request continues as anonymous: any session cookie it carries is dropped before the routes see it, so no other session (a LAN admin's, say) gives it authority (C-178).
8. **Admin login** (`POST /admin/api/login`) takes a username or an administrator's email alias and a password. The identifier resolves to an account name and a role: the process owner is always `superadmin`, in any letter case of the name (C-048, C-052); an `administrators` email alias, in any letter case, resolves to that entry's account name and role (C-054, C-055); anyone else is refused with 403 before any password check (C-046). Then the password is checked for the resolved account (C-047, C-056, C-057). On Windows an account name is a principal, `DOMAIN\user`: the account authorized is the account authenticated. A qualified name matches only the same configured principal (any letter case), the bare shorthand `user` resolves to the configured principal whose account part it is, and the OS checks the password of that configured principal; the same name in another domain, or a UPN that is not configured, is not an administrator and is refused with 403 before any password check (C-171, a Go test; no Windows host runs here). On macOS and Linux the names carry no domain and the rule is the case-insensitive match above, unchanged. Success sets the session cookie and answers `redirect: /admin`; the identity is `role: admin`, its username the account name as resolved (the owner's name as typed, C-053), with `is_super_admin` for a superadmin (C-049). Both fields are required (C-044); a body that is not JSON is refused (C-045); other methods get 405 (C-043). `/admin/login` serves the page, and sends an admin session to `/admin` (C-042, C-050). Both are LAN-only: over the cloud tunnel they answer 404, whatever the request (C-142, C-143).
9. **The account switcher.** A session holds a list of identities and one active index. `/api/account/list` shows them (C-013, C-088). `/api/account/add` authenticates and appends an identity, then makes it active: `type: user` with `entity_id` and the user's password, `type: admin` with an administrator's username and password (the same resolution and check as rule 8; LAN only: over the cloud tunnel it is refused with 403 `Admin sign-in is available on the local network only` before any check, and the session is unchanged, C-146, C-147), `type: guest` with nothing (the kiosk identity) (C-087, C-092). The JSON reply's `redirect` is `/home`, `/admin` or `/kiosk`. An identity with the same username and role replaces the old one in place (C-094). `/api/account/switch` makes another index active (C-089); `/api/account/remove` drops one, keeping the active identity active where it can (C-104, C-105), and removing the last ends the session and clears the cookie (C-106, C-107). Refusals: no session cookie 401 `Not authenticated` (C-078, C-080); an unknown session 401 `Session expired` for list and add (C-079, C-082), but 400 `session not found` for switch and remove (known issue KI-2, C-081, C-083); an index out of range 400 (C-090, C-102); a body that is not JSON 400 (C-091, C-103); missing fields 400 (C-096, C-097); a non-administrator 403 (C-098); a wrong password 401 (C-095, C-099); another type 400 (C-100); switch, add and remove take POST only (C-084 to C-086). A credential add has the login lockout of rule 6: a user add is keyed on the account (its entity id), sharing the user login's budget for that account (C-166), and an admin add on the matched admin account (rule 6), sharing the admin login's budget; after five failures from one address the add answers 429 with `Retry-After` of 15 minutes, even with the right credential (C-156 to C-164).
10. **RequireAuth** lets any valid session through (C-031, C-041). Without one it redirects to `/login`, for pages and APIs alike, and clears an unknown session cookie (C-038 to C-040).
11. **RequireAdmin** (pages) redirects to `/admin/login` unless the active identity is an admin (C-063 to C-065). **RequireAdminAPI** answers 401 `Authentication required` without a cookie, 401 `Session expired` for an unknown session, 403 `Admin access required` for a non-admin identity (C-066 to C-069). **RequireSuperAdminAPI** is LAN-only: a cloud-tunnel request gets 404, as from RequireLAN, whatever its session, even a superadmin session made on the LAN (C-115, C-118, C-144). On the LAN it answers the same 401s and 403 `Superadmin access required` unless the active identity is an admin with `is_super_admin` (C-070 to C-073, C-145).
12. **RequireLAN.** A request that carries `X-Forwarded-Prefix` (every request through the cloud tunnel does) gets 404 on a LAN-only path, whatever its session, and changes nothing (C-074 to C-076, C-125); the same path answers on the LAN (C-077).
13. **Outpost trusted-header SSO.** On a request with `X-Forwarded-Prefix`, the identity headers are trusted only when `X-Outpost-Identity-Sig` is the HMAC-SHA256, with the configured `sso_secret` (a comma-separated list accepts any of them, C-130), of `X-Periscope-User`, `X-Periscope-Role`, `X-Forwarded-Prefix` and `X-Outpost-Identity-Ts` joined by newlines, and the timestamp is within 60 seconds of the app's clock. The identity is the signed `X-Periscope-User`; Outpost stamps `Remote-User` equal to it, so a `Remote-User` that is present must be exactly one value equal to it in any letter case: an empty, repeated or differing `Remote-User` is refused with 403 and no session (C-154, C-155). Otherwise the headers are ignored and the caller is anonymous: a wrong secret, no signature and a stale timestamp all give no session (C-121 to C-124); an empty secret disables SSO (C-129). A trusted email:
    - that is a roster student, parent or teacher, in any letter case, gets a user session for that entity, set as a cookie and seen by the same request's gate (C-108 to C-110); a stamped `Remote-Groups: admin` grants nothing (C-112);
    - that is an `administrators` email alias (compared in any letter case, and never against the entries' account names, C-149 to C-153) with role `admin` gets an admin session under that entry's account name (C-113, C-114), never superadmin: the superadmin routes answer it 404 over the tunnel (C-115);
    - that is a `superadmin` alias is never elevated over the cloud: with no roster entity it is refused with 403 (C-116), and when it is also a roster email it gets that plain user session (C-117 to C-119);
    - that is neither is refused with a 403 page naming the email (C-120).
    The session's display name is what classgo knows, never the unsigned `Remote-Name`: the roster name, else the verified email's local part (C-169).
    A signed request keeps the caller's session as it is only when the active identity was made by this SSO path for the same verified email (the identity's SSO principal). An identity made by a LAN login or the switcher is never reused by a signed request, whatever its username: the request is authorized as above, so admin authority over the tunnel comes only from a configured administrator email, and a superadmin identity made on the LAN is never carried over (C-174).
    A signed request with an empty `X-Periscope-User` is anonymous and is shown the login form; like a request under the logout marker (rule 7), any session cookie it carries is dropped before the routes see it, so no other session gives it authority (C-178).
    Over the tunnel the JSON `redirect` fields carry the tunnel prefix (C-111).
14. **Superadmin is LAN-only.** It is set only by the admin password login (rule 8) and the admin add of rule 9, both LAN-only, never by SSO (C-115 to C-119), and the superadmin routes answer only LAN requests (rule 11; C-142 to C-148). Security findings are recorded only as known issues in `SKILL.md`.

## Commands

- **`session serve`** starts this user's app when none runs, and prints its address, `http://127.0.0.1:PORT/`. The port is chosen at random among free ports. Run again while it runs, it prints the same address (C-002, C-003). After a stop it starts on the same state folder (C-133).
- **`session status --json`** reports whether the app runs (C-001, C-004, C-138).
- **`session request METHOD PATH [JSON-BODY] [options]`** sends one request to the running app on `127.0.0.1` and prints:
  - line 1: the status code, one space, and the media type of the reply in lowercase without parameters (`application/json`, `text/html`, `text/plain`), or `-` when the reply has none;
  - for a redirect (3xx): `-> ` and the `Location` header as sent;
  - for each `Set-Cookie` header, in order: `set-cookie ` and the header, with a session token written `{TOKEN}`;
  - when the reply has `Retry-After`: `retry-after ` and its value in minutes, rounded up, then `m`;
  - with `--headers`: `cache-control `, `pragma ` and `expires ` with each header's value, or `-`;
  - for an `application/json` reply to any method but HEAD: the body as `jq -cS .` prints it, compact with object keys sorted;
  - for each `--has TEXT`: `has TEXT` when the reply body contains TEXT, else `lacks TEXT`;
  - nothing else.

  `JSON-BODY`, when given, is sent with `Content-Type: application/json`, after `{PASS}`, `{OWNER}` and `{OWNER_UC}` in it are replaced; in what it prints, the owner's name and its upper case are written back as `{OWNER}` and `{OWNER_UC}`. Options: `--jar NAME` keeps cookies in the named jar of the state folder (a browser); `--cookie TEXT` sends the `Cookie` header TEXT; `--cloud` adds `X-Forwarded-Prefix: /cloud`; `--sso EMAIL` adds that header, `Remote-User`, `Remote-Email` and `X-Periscope-User` set to EMAIL, `X-Periscope-Role: user`, the current timestamp and the signature of rule 13 made with the state folder's secret; `--sso-bad EMAIL` signs with another, random secret, `--sso-stale EMAIL` signs a timestamp 300 seconds old, `--sso-unsigned EMAIL` sends no signature; `--groups G` adds `Remote-Groups: G`. It exits 0 whatever the status code. Without a running app it prints `error: the app is not running (start it with: session serve)` with exit 1 (C-139).
- **`session stop`** stops this user's app and prints `stopped`, or `not running` when there was none, and exits 0 either way; the state folder is kept (C-132, C-136, C-137).
- **`session gotest PKG NAME`** runs ClassGo's own go test `NAME` in package `PKG` of the implementation (`go test -count=1 -v -run '^NAME$' PKG`) and prints exactly `PASS NAME` with exit 0 when the run passes and reports exactly one `--- PASS: NAME` line and no other test result, or `FAIL NAME` with exit 1. `PKG` is `.` or a clean `./path`; `NAME` matches `^Test[A-Za-z0-9_]+$`. Anything else prints `error: gotest takes one package, . or ./path (got: PKG)` or `error: gotest takes one top-level test name, Test[A-Za-z0-9_]+ (got: NAME)` with exit 2 and runs nothing; `checks/gotest-refusals.bsh` checks these refusals.
- A command line that names no known form, or an unknown option, prints the usage text, starting `usage: session`, with exit 2 (C-140, C-141).

## Output rules

- **`status --json`** is one JSON object on one line with `"schema_version": "classgo-session-launcher-v1"` and `running`; when the app runs it also has `url` (the address `serve` printed). It is **closed**.
- **Reply bodies** are ClassGo's own. They are compared as the text `request` prints; their key sets are as the assertions show.
- **Errors** of the launcher go to standard error as `error: <message>`, exit 1.

## Not covered

- Signup (`action: signup`) beyond its lockout (rule 6) and what other apps' specs say; its refusals are pinned by ClassGo's own tests (`signup_test.go`).
- The 50-failure per-address lockout and the 8-hour session expiry: neither can be reached inside one run (the per-address bound under concurrency is pinned by C-176, a Go test).
- A normal (non-e2efake) build's operating-system password check, Windows `DOMAIN\user` names (pinned by `TestResolveAdmin`, C-131), and Outpost bottom-up provisioning.
- The pages' content beyond the form fields named in C-006 and C-042, and the pages behind the gates.
- The findings recorded as open security known issues in `SKILL.md`.

## Assertions from real runs

Captured on 2026-11-28 from the reference: the launcher and app built by this folder's lifecycle from the certified commit, on the venue recorded in `SKILL.md`.

### C-001
Before anything is started, no app runs.
```console
$ session status --json
{"running":false,"schema_version":"classgo-session-launcher-v1"}
```
exit: 0

### C-002
Start the app on a fresh synthetic state folder, on a port the system chooses.
```console
$ session serve
http://localhost:{PORT}/
```
exit: 0

### C-003
Starting again keeps the running app and prints the same address.
```console
$ session serve
http://localhost:{PORT}/
```
exit: 0

### C-004
The app runs, at that address.
```console
$ session status --json
{"running":true,"schema_version":"classgo-session-launcher-v1","url":"http://localhost:{PORT}/"}
```
exit: 0

### C-005
`/login` sends an anonymous browser to the entry page in login mode, with the no-cache headers every Shell route carries.
```console
$ session request GET /login --headers
302 text/html
-> /?mode=login
cache-control no-cache, no-store, must-revalidate
pragma no-cache
expires 0
```
exit: 0

### C-006
The login form of the entry page: an email field and a password field, each with its label, and the Sign In button.
```console
$ session request GET '/?mode=login' --has 'id="user-email"' --has 'for="user-email"' --has 'id="user-password"' --has 'for="user-password"' --has 'id="login-btn"' --has 'Sign In'
200 text/html
has id="user-email"
has for="user-email"
has id="user-password"
has for="user-password"
has id="login-btn"
has Sign In
```
exit: 0

### C-007
`/login` takes GET only.
```console
$ session request POST /login
405 text/plain
```
exit: 0

### C-008
First-time check: Nora Quinn's email is on the roster and has no password yet.
```console
$ session request POST /api/login '{"email":"nora.quinn@example.test","action":"check"}'
200 application/json
{"has_password":false,"ok":true}
```
exit: 0

### C-009
First-time setup sets her password and logs her in: a session cookie, and the profile page next.
```console
$ session request POST /api/login '{"email":"nora.quinn@example.test","password":"pw-nora-1","action":"setup"}' --jar n1
200 application/json
set-cookie classgo_session={TOKEN}; Path=/; Max-Age=28800; HttpOnly; SameSite=Lax
{"ok":true,"redirect":"/profile","role":"user"}
```
exit: 0

### C-010
Now the check says she has a password.
```console
$ session request POST /api/login '{"email":"nora.quinn@example.test","action":"check"}'
200 application/json
{"has_password":true,"ok":true}
```
exit: 0

### C-170
Setup for an account that already has a password is refused like a wrong password, even with her own password: no session, and it counts as a failure.
```console
$ session request POST /api/login '{"email":"nora.quinn@example.test","password":"pw-nora-1","action":"setup"}'
401 application/json
{"error":"Invalid credentials","ok":false}
```
exit: 0

### C-011
An email that is not on the roster gets the same answer as a roster email without a password.
```console
$ session request POST /api/login '{"email":"ghost@example.test","action":"check"}'
200 application/json
{"has_password":false,"ok":true}
```
exit: 0

### C-012
Login by email, in any letter case, from a second browser: a new session cookie, and the home page next.
```console
$ session request POST /api/login '{"email":"NORA.Quinn@example.test","password":"pw-nora-1"}' --jar n2
200 application/json
set-cookie classgo_session={TOKEN}; Path=/; Max-Age=28800; HttpOnly; SameSite=Lax
{"ok":true,"redirect":"/home","role":"user"}
```
exit: 0

### C-013
The session holds one identity: the student, by her lower-cased id.
```console
$ session request GET /api/account/list --jar n2
200 application/json
{"active_index":0,"identities":[{"display_name":"Nora Quinn","entity_id":"S013","role":"user","user_type":"student","username":"s013"}],"ok":true}
```
exit: 0

### C-014
A wrong password is refused.
```console
$ session request POST /api/login '{"email":"nora.quinn@example.test","password":"wrong-1"}'
401 application/json
{"error":"Invalid credentials","ok":false}
```
exit: 0

### C-015
An unknown email is refused with the same reply.
```console
$ session request POST /api/login '{"email":"ghost@example.test","password":"wrong-1"}'
401 application/json
{"error":"Invalid credentials","ok":false}
```
exit: 0

### C-016
An email that two roster entities share is refused, whatever the password.
```console
$ session request POST /api/login '{"email":"twins@example.test","password":"anything"}'
200 application/json
{"error":"This email is associated with more than one account. Please contact your administrator.","ok":false}
```
exit: 0

### C-017
`/api/login` takes POST only.
```console
$ session request GET /api/login
405 text/plain
```
exit: 0

### C-018
A body that is not JSON is refused.
```console
$ session request POST /api/login 'not json'
400 application/json
{"error":"Invalid request","ok":false}
```
exit: 0

### C-019
Email and password are both required.
```console
$ session request POST /api/login '{}'
400 application/json
{"error":"Email and password required","ok":false}
```
exit: 0

### C-020
An unknown action is refused.
```console
$ session request POST /api/login '{"email":"nora.quinn@example.test","password":"pw-nora-1","action":"zap"}'
400 application/json
{"error":"Unknown action","ok":false}
```
exit: 0

### C-021
Setup refuses a password shorter than 4 characters.
```console
$ session request POST /api/login '{"email":"smith@example.com","password":"abc","action":"setup"}'
400 application/json
{"error":"Password must be at least 4 characters","ok":false}
```
exit: 0

### C-022
Setup for an email that is not on the roster is refused with a generic message.
```console
$ session request POST /api/login '{"email":"ghost@example.test","password":"pw-ghost-1","action":"setup"}'
200 application/json
{"error":"Account setup is not available for this email. Please contact your administrator.","ok":false}
```
exit: 0

### C-023
Second wrong password for Nora from this address.
```console
$ session request POST /api/login '{"email":"nora.quinn@example.test","password":"wrong-2"}'
401 application/json
{"error":"Invalid credentials","ok":false}
```
exit: 0

### C-024
Third.
```console
$ session request POST /api/login '{"email":"nora.quinn@example.test","password":"wrong-3"}'
401 application/json
{"error":"Invalid credentials","ok":false}
```
exit: 0

### C-025
Fourth.
```console
$ session request POST /api/login '{"email":"nora.quinn@example.test","password":"wrong-4"}'
401 application/json
{"error":"Invalid credentials","ok":false}
```
exit: 0

### C-026
The fifth failure is still answered 401, and locks the email for this address.
```console
$ session request POST /api/login '{"email":"nora.quinn@example.test","password":"wrong-5"}'
401 application/json
{"error":"Invalid credentials","ok":false}
```
exit: 0

### C-027
Locked: even the right password is refused with 429 and a Retry-After of 15 minutes.
```console
$ session request POST /api/login '{"email":"nora.quinn@example.test","password":"pw-nora-1"}'
429 application/json
retry-after 15m
{"error":"Too many failed attempts. Please try again later.","ok":false}
```
exit: 0

### C-028
The lock also covers first-time setup for that email.
```console
$ session request POST /api/login '{"email":"nora.quinn@example.test","password":"pw-nora-2","action":"setup"}'
429 application/json
retry-after 15m
{"error":"Too many failed attempts. Please try again later.","ok":false}
```
exit: 0

### C-029
Another email from the same address is not locked.
```console
$ session request POST /api/login '{"email":"smith@example.com","password":"wrong-1"}'
401 application/json
{"error":"Invalid credentials","ok":false}
```
exit: 0

### C-030
ClassGo's own test: five failures lock the email out.
```console
$ session gotest . TestLogin_RateLimitLocksOutAfterFailures
PASS TestLogin_RateLimitLocksOutAfterFailures
```
exit: 0

### C-165
ClassGo's own test: the client address is the direct peer's, and the forwarding headers count only on a request whose Outpost signature was verified; the login lockout and the check-in audit of a LAN-direct request from a loopback peer use the peer.
```console
$ session gotest . TestClientIP_TrustsForwardedOnlyOnSignedRequest
PASS TestClientIP_TrustsForwardedOnlyOnSignedRequest
```
exit: 0

### C-031
A session reaches a page behind RequireAuth.
```console
$ session request GET /dashboard --jar n2
200 text/html
```
exit: 0

### C-032
`/login` with a user session goes to the home page.
```console
$ session request GET /login --jar n2
302 text/html
-> /home
```
exit: 0

### C-033
Logout ends the session: the cookie is cleared and the browser goes to `/login`; on the LAN no logout marker is set.
```console
$ session request GET /logout --jar n2 --headers
302 text/html
-> /login
set-cookie classgo_session=; Path=/; Max-Age=0; HttpOnly
cache-control no-cache, no-store, must-revalidate
pragma no-cache
expires 0
```
exit: 0

### C-034
The ended session is gone: the switcher sees no session.
```console
$ session request GET /api/account/list --jar n2
401 application/json
{"error":"Not authenticated","ok":false}
```
exit: 0

### C-035
And RequireAuth sends the browser to the login.
```console
$ session request GET /dashboard --jar n2
302 text/html
-> /login
```
exit: 0

### C-036
Logout without a session answers the same.
```console
$ session request GET /logout
302 text/html
-> /login
set-cookie classgo_session=; Path=/; Max-Age=0; HttpOnly
```
exit: 0

### C-037
Logout takes any method.
```console
$ session request POST /logout
302 -
-> /login
set-cookie classgo_session=; Path=/; Max-Age=0; HttpOnly
```
exit: 0

### C-038
Anonymous, a RequireAuth page redirects to `/login`.
```console
$ session request GET /dashboard
302 text/html
-> /login
```
exit: 0

### C-039
An unknown or expired session cookie redirects to `/login` and is cleared.
```console
$ session request GET /dashboard --cookie classgo_session=0123abcd
302 text/html
-> /login
set-cookie classgo_session=; Path=/; Max-Age=0; HttpOnly
```
exit: 0

### C-040
A RequireAuth API answers an anonymous caller with the same redirect, not with JSON.
```console
$ session request GET /api/v1/preferences
302 text/html
-> /login
```
exit: 0

### C-041
The first browser's session, from the setup, is still valid.
```console
$ session request GET /dashboard --jar n1
200 text/html
```
exit: 0

### C-042
The admin login page: username and password fields and the Sign In button; the labels are not tied to their fields (known issue KI-1).
```console
$ session request GET /admin/login --has 'id="admin-username"' --has 'id="admin-password"' --has 'id="admin-btn"' --has 'System Username' --has 'System Password' --has 'for="admin-username"' --has 'for="admin-password"'
200 text/html
has id="admin-username"
has id="admin-password"
has id="admin-btn"
has System Username
has System Password
lacks for="admin-username"
lacks for="admin-password"
```
exit: 0

### C-043
`/admin/api/login` takes POST only.
```console
$ session request GET /admin/api/login
405 text/plain
```
exit: 0

### C-044
Username and password are both required.
```console
$ session request POST /admin/api/login '{"username":"","password":""}'
400 application/json
{"error":"Username and password required","ok":false}
```
exit: 0

### C-045
A body that is not JSON is refused.
```console
$ session request POST /admin/api/login 'not json'
400 application/json
{"error":"Invalid request","ok":false}
```
exit: 0

### C-046
An account that is neither the process owner nor in the administrators list is refused before any password check.
```console
$ session request POST /admin/api/login '{"username":"mallory","password":"{PASS}"}'
403 application/json
{"error":"Access denied. User not authorized as administrator.","ok":false}
```
exit: 0

### C-047
The process owner with a wrong password is refused.
```console
$ session request POST /admin/api/login '{"username":"{OWNER}","password":"wrong-password-1"}'
401 application/json
{"error":"Invalid credentials","ok":false}
```
exit: 0

### C-048
The process owner with the sandbox password logs in: a session cookie, and the admin page next.
```console
$ session request POST /admin/api/login '{"username":"{OWNER}","password":"{PASS}"}' --jar a
200 application/json
set-cookie classgo_session={TOKEN}; Path=/; Max-Age=28800; HttpOnly; SameSite=Lax
{"ok":true,"redirect":"/admin","role":"admin"}
```
exit: 0

### C-049
The process owner is superadmin.
```console
$ session request GET /api/account/list --jar a
200 application/json
{"active_index":0,"identities":[{"display_name":"{OWNER}","entity_id":"","is_super_admin":true,"role":"admin","user_type":"","username":"{OWNER}"}],"ok":true}
```
exit: 0

### C-050
`/admin/login` with an admin session goes to the admin page.
```console
$ session request GET /admin/login --jar a
302 text/html
-> /admin
```
exit: 0

### C-051
So does `/login`.
```console
$ session request GET /login --jar a
302 text/html
-> /admin
```
exit: 0

### C-052
The username matches in any letter case; the identity keeps the spelling typed.
```console
$ session request POST /admin/api/login '{"username":"{OWNER_UC}","password":"{PASS}"}' --jar b
200 application/json
set-cookie classgo_session={TOKEN}; Path=/; Max-Age=28800; HttpOnly; SameSite=Lax
{"ok":true,"redirect":"/admin","role":"admin"}
```
exit: 0

### C-053
That identity.
```console
$ session request GET /api/account/list --jar b
200 application/json
{"active_index":0,"identities":[{"display_name":"{OWNER_UC}","entity_id":"","is_super_admin":true,"role":"admin","user_type":"","username":"{OWNER_UC}"}],"ok":true}
```
exit: 0

### C-054
The owner's email alias from the administrators list, in any letter case, logs in as the owner.
```console
$ session request POST /admin/api/login '{"username":"owner.admin@EXAMPLE.test","password":"{PASS}"}' --jar c
200 application/json
set-cookie classgo_session={TOKEN}; Path=/; Max-Age=28800; HttpOnly; SameSite=Lax
{"ok":true,"redirect":"/admin","role":"admin"}
```
exit: 0

### C-055
The identity is the owner's account name, superadmin.
```console
$ session request GET /api/account/list --jar c
200 application/json
{"active_index":0,"identities":[{"display_name":"{OWNER}","entity_id":"","is_super_admin":true,"role":"admin","user_type":"","username":"{OWNER}"}],"ok":true}
```
exit: 0

### C-056
A configured admin who is not the process owner cannot log in on this build: the sandbox password is the owner's only.
```console
$ session request POST /admin/api/login '{"username":"pat","password":"{PASS}"}'
401 application/json
{"error":"Invalid credentials","ok":false}
```
exit: 0

### C-057
Nor by that admin's email alias.
```console
$ session request POST /admin/api/login '{"username":"pat.admin@example.test","password":"{PASS}"}'
401 application/json
{"error":"Invalid credentials","ok":false}
```
exit: 0

### C-058
Third failure for that admin (username and alias share one budget).
```console
$ session request POST /admin/api/login '{"username":"PAT","password":"wrong-3"}'
401 application/json
{"error":"Invalid credentials","ok":false}
```
exit: 0

### C-059
Fourth.
```console
$ session request POST /admin/api/login '{"username":"pat","password":"wrong-4"}'
401 application/json
{"error":"Invalid credentials","ok":false}
```
exit: 0

### C-060
Fifth: still 401, and the admin account is locked for this address.
```console
$ session request POST /admin/api/login '{"username":"pat","password":"wrong-5"}'
401 application/json
{"error":"Invalid credentials","ok":false}
```
exit: 0

### C-061
Locked, by the alias too: 429 before any password check.
```console
$ session request POST /admin/api/login '{"username":"pat.admin@example.test","password":"{PASS}"}'
429 application/json
retry-after 15m
{"error":"Too many failed attempts. Please try again later.","ok":false}
```
exit: 0

### C-062
The owner is not locked by another admin's failures.
```console
$ session request POST /admin/api/login '{"username":"{OWNER}","password":"{PASS}"}' --jar d
200 application/json
set-cookie classgo_session={TOKEN}; Path=/; Max-Age=28800; HttpOnly; SameSite=Lax
{"ok":true,"redirect":"/admin","role":"admin"}
```
exit: 0

### C-168
ClassGo's own test: the admin lockout key comes from the matched owner or administrators record, so the forms of a username and its email alias share one budget at the admin login and the switcher's admin add, while the OS still checks the name as resolved.
```console
$ session gotest ./internal/handlers TestAdminLockoutKeySharedAcrossForms
PASS TestAdminLockoutKeySharedAcrossForms
```
exit: 0

### C-172
ClassGo's own test: 24 concurrent wrong-password attempts on one account from one address, through the user login and the switcher's user add together, get exactly five 401 answers and 429 for the rest; the right password is then locked out too.
```console
$ session gotest . TestLoginLockoutHoldsUnderConcurrency
PASS TestLoginLockoutHoldsUnderConcurrency
```
exit: 0

### C-173
ClassGo's own test: the SSO middleware checks Remote-User before it honours the logout marker; with the marker a consistent signed request falls through with no session, and a differing, empty or repeated Remote-User gets 403.
```console
$ session gotest . TestLogoutMarkerChecksRemoteUser
PASS TestLogoutMarkerChecksRemoteUser
```
exit: 0

### C-171
ClassGo's own test: on Windows the admin login authorizes and authenticates one canonical principal; a qualified name matches only the configured `DOMAIN\user`, the bare shorthand resolves to it and the OS checks that principal, another domain's same-named account is refused with 403 before any password check, and macOS and Linux are unchanged.
```console
$ session gotest ./internal/handlers TestAdminWindowsPrincipal
PASS TestAdminWindowsPrincipal
```
exit: 0

### C-063
Anonymous, an admin page redirects to the admin login.
```console
$ session request GET /admin
302 text/html
-> /admin/login
```
exit: 0

### C-064
A user session is sent to the admin login too.
```console
$ session request GET /admin --jar n1
302 text/html
-> /admin/login
```
exit: 0

### C-065
An admin session reaches the admin page.
```console
$ session request GET /admin --jar a
200 text/html
```
exit: 0

### C-066
Anonymous, an admin API answers 401.
```console
$ session request GET /api/attendees
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-067
An unknown session cookie: 401, session expired.
```console
$ session request GET /api/attendees --cookie classgo_session=0123abcd
401 application/json
{"error":"Session expired"}
```
exit: 0

### C-068
A user session: 403.
```console
$ session request GET /api/attendees --jar n1
403 application/json
{"error":"Admin access required"}
```
exit: 0

### C-069
An admin session is let through.
```console
$ session request GET /api/attendees --jar a
200 application/json
[]
```
exit: 0

### C-070
Anonymous, a superadmin API answers 401.
```console
$ session request GET /api/v1/scheduler/status
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-071
An unknown session cookie: 401, session expired.
```console
$ session request GET /api/v1/scheduler/status --cookie classgo_session=0123abcd
401 application/json
{"error":"Session expired"}
```
exit: 0

### C-072
A user session: 403.
```console
$ session request GET /api/v1/scheduler/status --jar n1
403 application/json
{"error":"Superadmin access required"}
```
exit: 0

### C-073
The LAN superadmin session is let through.
```console
$ session request GET /api/v1/scheduler/status --jar a
200 application/json
{"schedulers":1,"totalJobs":6}
```
exit: 0

### C-074
A cloud-tunnel request for the kiosk page gets 404.
```console
$ session request GET /kiosk --cloud
404 text/plain
```
exit: 0

### C-075
So does a cloud-tunnel check-in, which changes nothing.
```console
$ session request POST /api/checkin '{"student_name":"Alice Wang"}' --cloud
404 text/plain
```
exit: 0

### C-076
Even with an admin session.
```console
$ session request GET /kiosk --jar a --cloud
404 text/plain
```
exit: 0

### C-077
The same page answers on the LAN.
```console
$ session request GET /kiosk
200 text/html
```
exit: 0

### C-078
Anonymous, the account list is refused.
```console
$ session request GET /api/account/list
401 application/json
{"error":"Not authenticated","ok":false}
```
exit: 0

### C-079
An unknown session cookie: session expired.
```console
$ session request GET /api/account/list --cookie classgo_session=0123abcd
401 application/json
{"error":"Session expired","ok":false}
```
exit: 0

### C-080
Anonymous, a switch is refused.
```console
$ session request POST /api/account/switch '{"index":0}'
401 application/json
{"error":"Not authenticated","ok":false}
```
exit: 0

### C-081
A switch with an unknown session cookie is refused with 400 (known issue KI-2).
```console
$ session request POST /api/account/switch '{"index":0}' --cookie classgo_session=0123abcd
400 application/json
{"error":"session not found","ok":false}
```
exit: 0

### C-082
An add with an unknown session cookie: session expired.
```console
$ session request POST /api/account/add '{"type":"guest"}' --cookie classgo_session=0123abcd
401 application/json
{"error":"Session expired","ok":false}
```
exit: 0

### C-083
A remove with an unknown session cookie is refused with 400 (known issue KI-2).
```console
$ session request POST /api/account/remove '{"index":0}' --cookie classgo_session=0123abcd
400 application/json
{"error":"session not found","ok":false}
```
exit: 0

### C-084
Switch takes POST only.
```console
$ session request GET /api/account/switch --jar n1
405 text/plain
```
exit: 0

### C-085
Add takes POST only.
```console
$ session request GET /api/account/add --jar n1
405 text/plain
```
exit: 0

### C-086
Remove takes POST only.
```console
$ session request GET /api/account/remove --jar n1
405 text/plain
```
exit: 0

### C-087
Nora's session adds the owner's admin identity and switches to it.
```console
$ session request POST /api/account/add '{"type":"admin","username":"{OWNER}","password":"{PASS}"}' --jar n1
200 application/json
{"index":1,"ok":true,"redirect":"/admin"}
```
exit: 0

### C-088
Two identities; the admin is active.
```console
$ session request GET /api/account/list --jar n1
200 application/json
{"active_index":1,"identities":[{"display_name":"Nora Quinn","entity_id":"S013","role":"user","user_type":"student","username":"s013"},{"display_name":"{OWNER}","entity_id":"","is_super_admin":true,"role":"admin","user_type":"","username":"{OWNER}"}],"ok":true}
```
exit: 0

### C-089
Switch back to the student: the home page next.
```console
$ session request POST /api/account/switch '{"index":0}' --jar n1
200 application/json
{"active":{"display_name":"Nora Quinn","entity_id":"S013","role":"user","user_type":"student","username":"s013"},"ok":true,"redirect":"/home"}
```
exit: 0

### C-090
An index out of range is refused.
```console
$ session request POST /api/account/switch '{"index":5}' --jar n1
400 application/json
{"error":"identity index 5 out of range (have 2)","ok":false}
```
exit: 0

### C-091
A body that is not JSON is refused.
```console
$ session request POST /api/account/switch 'not json' --jar n1
400 application/json
{"error":"Invalid request","ok":false}
```
exit: 0

### C-092
Add the kiosk guest: it becomes active, the kiosk next.
```console
$ session request POST /api/account/add '{"type":"guest"}' --jar n1
200 application/json
{"index":2,"ok":true,"redirect":"/kiosk"}
```
exit: 0

### C-093
`/login` with the guest active goes to the kiosk.
```console
$ session request GET /login --jar n1
302 text/html
-> /kiosk
```
exit: 0

### C-094
Adding an identity that is already in the session replaces it in place and switches to it: the owner's admin identity again.
```console
$ session request POST /api/account/add '{"type":"admin","username":"{OWNER}","password":"{PASS}"}' --jar n1
200 application/json
{"index":1,"ok":true,"redirect":"/admin"}
```
exit: 0

### C-095
A wrong user password is refused (Sarah Smith's account, T01, which no lockout holds).
```console
$ session request POST /api/account/add '{"type":"user","entity_id":"T01","password":"wrong-1"}' --jar n1
401 application/json
{"error":"Invalid credentials","ok":false}
```
exit: 0

### C-096
A user add needs an id and a password.
```console
$ session request POST /api/account/add '{"type":"user"}' --jar n1
400 application/json
{"error":"ID and password required","ok":false}
```
exit: 0

### C-097
An admin add needs a username and a password.
```console
$ session request POST /api/account/add '{"type":"admin"}' --jar n1
400 application/json
{"error":"Username and password required","ok":false}
```
exit: 0

### C-098
An admin add for an account that is not an administrator is refused.
```console
$ session request POST /api/account/add '{"type":"admin","username":"mallory","password":"{PASS}"}' --jar n1
403 application/json
{"error":"Not authorized as administrator","ok":false}
```
exit: 0

### C-099
An admin add with a wrong password is refused.
```console
$ session request POST /api/account/add '{"type":"admin","username":"{OWNER}","password":"wrong-password-2"}' --jar n1
401 application/json
{"error":"Invalid credentials","ok":false}
```
exit: 0

### C-100
An unknown type is refused.
```console
$ session request POST /api/account/add '{"type":"root"}' --jar n1
400 application/json
{"error":"Invalid type, must be 'admin', 'user', or 'guest'","ok":false}
```
exit: 0

### C-101
Three identities; the admin is active.
```console
$ session request GET /api/account/list --jar n1
200 application/json
{"active_index":1,"identities":[{"display_name":"Nora Quinn","entity_id":"S013","role":"user","user_type":"student","username":"s013"},{"display_name":"{OWNER}","entity_id":"","is_super_admin":true,"role":"admin","user_type":"","username":"{OWNER}"},{"display_name":"Guest (Kiosk)","entity_id":"","role":"guest","user_type":"","username":"guest"}],"ok":true}
```
exit: 0

### C-102
A remove out of range is refused.
```console
$ session request POST /api/account/remove '{"index":9}' --jar n1
400 application/json
{"error":"identity index 9 out of range (have 3)","ok":false}
```
exit: 0

### C-103
A remove body that is not JSON is refused.
```console
$ session request POST /api/account/remove 'not json' --jar n1
400 application/json
{"error":"Invalid request","ok":false}
```
exit: 0

### C-104
Remove the active admin identity: the rest stay, the identity that takes its place (the guest) is active.
```console
$ session request POST /api/account/remove '{"index":1}' --jar n1
200 application/json
{"active_index":1,"identities":[{"display_name":"Nora Quinn","entity_id":"S013","role":"user","user_type":"student","username":"s013"},{"display_name":"Guest (Kiosk)","entity_id":"","role":"guest","user_type":"","username":"guest"}],"ok":true}
```
exit: 0

### C-105
Remove the student: the guest, the one left, is active.
```console
$ session request POST /api/account/remove '{"index":0}' --jar n1
200 application/json
{"active_index":0,"identities":[{"display_name":"Guest (Kiosk)","entity_id":"","role":"guest","user_type":"","username":"guest"}],"ok":true}
```
exit: 0

### C-106
Removing the last identity ends the session and clears the cookie.
```console
$ session request POST /api/account/remove '{"index":0}' --jar n1
200 application/json
set-cookie classgo_session=; Path=/; Max-Age=0; HttpOnly
{"ok":true,"redirect":"/login"}
```
exit: 0

### C-107
The session is gone.
```console
$ session request GET /api/account/list --jar n1
401 application/json
{"error":"Not authenticated","ok":false}
```
exit: 0

### C-156
A fresh session for the lockout checks: Sarah Smith sets her first password.
```console
$ session request POST /api/login '{"email":"smith@example.com","password":"pw-smith-1","action":"setup"}' --jar m1
200 application/json
set-cookie classgo_session={TOKEN}; Path=/; Max-Age=28800; HttpOnly; SameSite=Lax
{"ok":true,"redirect":"/profile","role":"user"}
```
exit: 0

### C-157
Adding a user identity with a wrong credential fails (1 of 5).
```console
$ session request POST /api/account/add '{"type":"user","entity_id":"S014","password":"wrong-1"}' --jar m1
401 application/json
{"error":"Invalid credentials","ok":false}
```
exit: 0

### C-158
Adding a user identity with a wrong credential fails (2 of 5).
```console
$ session request POST /api/account/add '{"type":"user","entity_id":"S014","password":"wrong-2"}' --jar m1
401 application/json
{"error":"Invalid credentials","ok":false}
```
exit: 0

### C-159
Adding a user identity with a wrong credential fails (3 of 5).
```console
$ session request POST /api/account/add '{"type":"user","entity_id":"S014","password":"wrong-3"}' --jar m1
401 application/json
{"error":"Invalid credentials","ok":false}
```
exit: 0

### C-160
Adding a user identity with a wrong credential fails (4 of 5).
```console
$ session request POST /api/account/add '{"type":"user","entity_id":"S014","password":"wrong-4"}' --jar m1
401 application/json
{"error":"Invalid credentials","ok":false}
```
exit: 0

### C-161
Adding a user identity with a wrong credential fails (5 of 5).
```console
$ session request POST /api/account/add '{"type":"user","entity_id":"S014","password":"wrong-5"}' --jar m1
401 application/json
{"error":"Invalid credentials","ok":false}
```
exit: 0

### C-162
After five failures that account is locked for this address: 429 with Retry-After of 15 minutes.
```console
$ session request POST /api/account/add '{"type":"user","entity_id":"S014","password":"wrong-6"}' --jar m1
429 application/json
retry-after 15m
{"error":"Too many failed attempts. Please try again later.","ok":false}
```
exit: 0

### C-163
An admin add shares the admin login's lockout: `pat`, locked by C-058 to C-061, is refused with 429 before any password check.
```console
$ session request POST /api/account/add '{"type":"admin","username":"pat","password":"{PASS}"}' --jar m1
429 application/json
retry-after 15m
{"error":"Too many failed attempts. Please try again later.","ok":false}
```
exit: 0

### C-164
ClassGo's own test: the switcher's user and admin adds apply the login lockout.
```console
$ session gotest . TestAccountAdd_RateLimitLocksOutAfterFailures
PASS TestAccountAdd_RateLimitLocksOutAfterFailures
```
exit: 0

### C-166
A user add shares the user login's budget for the account: Nora (S013), locked by her failed logins by email (C-023 to C-026), is refused with 429 when added by id, even with her right password.
```console
$ session request POST /api/account/add '{"type":"user","entity_id":"S013","password":"pw-nora-1"}' --jar m1
429 application/json
retry-after 15m
{"error":"Too many failed attempts. Please try again later.","ok":false}
```
exit: 0

### C-167
ClassGo's own test: the user login and the user add spend one budget per account, whichever form names it, and an email or id that resolves to no account has its own.
```console
$ session gotest . TestUserLockoutSharedAcrossLoginAndAccountAdd
PASS TestUserLockoutSharedAcrossLoginAndAccountAdd
```
exit: 0

### C-108
A correctly signed cloud request for a roster email mints a user session for that entity.
```console
$ session request GET /api/account/list --sso nora.quinn@example.test --jar s1
200 application/json
set-cookie classgo_session={TOKEN}; Path=/; Max-Age=28800; HttpOnly; SameSite=Lax
{"active_index":0,"identities":[{"display_name":"Nora Quinn","entity_id":"S013","role":"user","user_type":"student","username":"s013"}],"ok":true}
```
exit: 0

### C-109
The cookie alone carries the session on the next cloud request.
```console
$ session request GET /api/account/list --jar s1 --cloud
200 application/json
{"active_index":0,"identities":[{"display_name":"Nora Quinn","entity_id":"S013","role":"user","user_type":"student","username":"s013"}],"ok":true}
```
exit: 0

### C-110
The email matches in any letter case, and the minted session passes RequireAuth on the same request.
```console
$ session request GET /dashboard --sso NORA.Quinn@Example.test --jar s1b
200 text/html
set-cookie classgo_session={TOKEN}; Path=/; Max-Age=28800; HttpOnly; SameSite=Lax
```
exit: 0

### C-111
Over the tunnel, JSON redirect targets carry the tunnel prefix.
```console
$ session request POST /api/account/switch '{"index":0}' --jar s1 --cloud
200 application/json
{"active":{"display_name":"Nora Quinn","entity_id":"S013","role":"user","user_type":"student","username":"s013"},"ok":true,"redirect":"/cloud/home"}
```
exit: 0

### C-112
A Remote-Groups of admin is not trusted: a roster parent stays a plain user.
```console
$ session request GET /api/account/list --sso wei@example.com --groups admin --jar s5
200 application/json
set-cookie classgo_session={TOKEN}; Path=/; Max-Age=28800; HttpOnly; SameSite=Lax
{"active_index":0,"identities":[{"display_name":"Wei Wang","entity_id":"P001","role":"user","user_type":"parent","username":"p001"}],"ok":true}
```
exit: 0

### C-113
An email from the administrators list (role admin) mints an admin session under that admin's account name.
```console
$ session request GET /api/account/list --sso pat.admin@example.test --jar s2
200 application/json
set-cookie classgo_session={TOKEN}; Path=/; Max-Age=28800; HttpOnly; SameSite=Lax
{"active_index":0,"identities":[{"display_name":"pat.admin","entity_id":"","role":"admin","user_type":"","username":"pat"}],"ok":true}
```
exit: 0

### C-114
That session passes the admin API gate over the tunnel.
```console
$ session request GET /api/attendees --jar s2 --cloud
200 application/json
[]
```
exit: 0

### C-115
But not the superadmin gate: over the tunnel a superadmin route answers 404.
```console
$ session request GET /api/v1/scheduler/status --jar s2 --cloud
404 text/plain
```
exit: 0

### C-149
An administrator's configured email matches in any letter case over the tunnel.
```console
$ session request GET /api/account/list --sso PAT.Admin@Example.test --jar s10
200 application/json
set-cookie classgo_session={TOKEN}; Path=/; Max-Age=28800; HttpOnly; SameSite=Lax
{"active_index":0,"identities":[{"display_name":"pat.admin","entity_id":"","role":"admin","user_type":"","username":"pat"}],"ok":true}
```
exit: 0

### C-150
A signed email whose local part is an administrator's username, but which is no configured administrator email and no roster email, is refused with 403.
```console
$ session request GET /api/account/list --sso pat@example.test --jar s11 --has 'pat@example.test' --has 'not on the roster'
403 text/html
has pat@example.test
has not on the roster
```
exit: 0

### C-151
The refusal sets no session.
```console
$ session request GET /api/attendees --jar s11 --cloud
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-152
ClassGo's own test: SSO admin resolution matches configured administrator emails only.
```console
$ session gotest ./internal/handlers TestResolveAdminByEmail
PASS TestResolveAdminByEmail
```
exit: 0

### C-153
ClassGo's own test: an SSO email whose local part is an administrator's username is refused.
```console
$ session gotest . TestOutpostSSO_AdminMatchesConfiguredEmailOnly
PASS TestOutpostSSO_AdminMatchesConfiguredEmailOnly
```
exit: 0

### C-116
A superadmin email that is no roster entity is refused with 403 over the tunnel.
```console
$ session request GET /api/account/list --sso owner.admin@example.test --jar s3 --has 'Access denied'
403 text/html
has Access denied
```
exit: 0

### C-117
A superadmin email that is a roster entity logs in as that plain user.
```console
$ session request GET /api/account/list --sso smith@example.com --jar s4
200 application/json
set-cookie classgo_session={TOKEN}; Path=/; Max-Age=28800; HttpOnly; SameSite=Lax
{"active_index":0,"identities":[{"display_name":"Sarah Smith","entity_id":"T01","role":"user","user_type":"teacher","username":"t01"}],"ok":true}
```
exit: 0

### C-118
That session is no superadmin: over the tunnel a superadmin route answers 404.
```console
$ session request GET /api/v1/scheduler/status --jar s4 --cloud
404 text/plain
```
exit: 0

### C-119
And no admin.
```console
$ session request GET /api/attendees --jar s4 --cloud
403 application/json
{"error":"Admin access required"}
```
exit: 0

### C-142
The admin login page is LAN-only: over the tunnel it answers 404.
```console
$ session request GET /admin/login --cloud
404 text/plain
```
exit: 0

### C-143
So is the admin login API, even with the right password.
```console
$ session request POST /admin/api/login '{"username":"{OWNER}","password":"{PASS}"}' --cloud
404 text/plain
```
exit: 0

### C-144
A superadmin session made on the LAN gets 404 from a superadmin route through the tunnel.
```console
$ session request GET /api/v1/scheduler/status --jar a --cloud
404 text/plain
```
exit: 0

### C-145
The same session still passes the superadmin gate on the LAN.
```console
$ session request GET /api/v1/scheduler/status --jar a
200 application/json
{"schedulers":1,"totalJobs":6}
```
exit: 0

### C-146
Over the tunnel the switcher refuses to add an admin identity, before any password check.
```console
$ session request POST /api/account/add '{"type":"admin","username":"{OWNER}","password":"{PASS}"}' --jar s1 --cloud
403 application/json
{"error":"Admin sign-in is available on the local network only","ok":false}
```
exit: 0

### C-147
The refused add leaves the session as it was.
```console
$ session request GET /api/account/list --jar s1 --cloud
200 application/json
{"active_index":0,"identities":[{"display_name":"Nora Quinn","entity_id":"S013","role":"user","user_type":"student","username":"s013"}],"ok":true}
```
exit: 0

### C-148
ClassGo's own test: superadmin access is LAN-only on every path.
```console
$ session gotest . TestSuperadminIsLANOnly
PASS TestSuperadminIsLANOnly
```
exit: 0

### C-120
An email that is neither on the roster nor an administrator is refused with 403, naming the email.
```console
$ session request GET /dashboard --sso ghost@example.test --jar s6 --has 'ghost@example.test' --has 'not on the roster'
403 text/html
has ghost@example.test
has not on the roster
```
exit: 0

### C-121
A signature made with another secret is not trusted: no session.
```console
$ session request GET /api/account/list --sso-bad nora.quinn@example.test --jar s7
401 application/json
{"error":"Not authenticated","ok":false}
```
exit: 0

### C-122
Unsigned identity headers are not trusted.
```console
$ session request GET /api/account/list --sso-unsigned nora.quinn@example.test --jar s8
401 application/json
{"error":"Not authenticated","ok":false}
```
exit: 0

### C-123
A signature five minutes old is not trusted.
```console
$ session request GET /api/account/list --sso-stale nora.quinn@example.test --jar s9
401 application/json
{"error":"Not authenticated","ok":false}
```
exit: 0

### C-124
An untrusted unknown email is not refused with 403 either: the caller is just anonymous.
```console
$ session request GET /dashboard --sso-bad ghost@example.test
302 text/html
-> /login
```
exit: 0

### C-125
A signed SSO caller still gets 404 on a LAN-only path.
```console
$ session request GET /kiosk --sso nora.quinn@example.test --jar s1
404 text/plain
```
exit: 0

### C-154
A signed identity whose Remote-User equals X-Periscope-User, as Outpost stamps them, logs in.
```console
$ session request GET /api/account/list --sso wei@example.com --jar s12
200 application/json
set-cookie classgo_session={TOKEN}; Path=/; Max-Age=28800; HttpOnly; SameSite=Lax
{"active_index":0,"identities":[{"display_name":"Wei Wang","entity_id":"P001","role":"user","user_type":"parent","username":"p001"}],"ok":true}
```
exit: 0

### C-155
ClassGo's own test: the SSO identity comes only from the signed header; an empty, repeated or differing Remote-User is refused with 403.
```console
$ session gotest . TestOutpostSSO_IdentityFromSignedHeaderOnly
PASS TestOutpostSSO_IdentityFromSignedHeaderOnly
```
exit: 0

### C-169
ClassGo's own test: the unsigned Remote-Name never sets the SSO session's display name; a roster email gets the roster name and an administrator known only by email the email's local part.
```console
$ session gotest . TestOutpostSSO_DisplayNameIgnoresRemoteName
PASS TestOutpostSSO_DisplayNameIgnoresRemoteName
```
exit: 0

### C-180
ClassGo's own test: on Windows the admin lockout key of a local account is one canonical principal; records naming it bare, as `.\user` or as `COMPUTER\user` share one key and lock together, while another domain's same-named principal and a UPN keep keys of their own.
```console
$ session gotest ./internal/handlers TestAdminLockoutKeyWindowsLocalAliases
PASS TestAdminLockoutKeyWindowsLocalAliases
```
exit: 0

### C-179
ClassGo's own test: concurrent signups that name one email, under new names and under roster entities that have no email, bind it once; exactly one succeeds, one live entity and one account carry the email.
```console
$ session gotest . TestSignupBindsAnEmailOnce
PASS TestSignupBindsAnEmailOnce
```
exit: 0

### C-178
ClassGo's own test: a signed cloud request that continues as anonymous, under the logout marker or with an empty signed identity, reaches the routes with no session even when it carries a LAN admin's session cookie; the admin API answers 401, the entry page and logout still work.
```console
$ session gotest . TestSignedAnonymousRequestCarriesNoSession
PASS TestSignedAnonymousRequestCarriesNoSession
```
exit: 0

### C-177
ClassGo's own test: on Windows the admin lockout key is the full principal; its bare, qualified and email forms share one budget, and two principals with the same account part in different domains (two `Pat`s, the owner `John` and another domain's `John`) have separate ones.
```console
$ session gotest ./internal/handlers TestAdminLockoutKeyWindowsPrincipal
PASS TestAdminLockoutKeyWindowsPrincipal
```
exit: 0

### C-176
ClassGo's own test: 60 concurrent attempts on 60 different accounts from one address, all in flight at once, are admitted at most to the per-address bound (10 in the test); when those fail the rest get a lockout, and the login then answers 429 for another account from that address but not from another address.
```console
$ session gotest . TestLoginAddressBoundHoldsUnderConcurrency
PASS TestLoginAddressBoundHoldsUnderConcurrency
```
exit: 0

### C-175
ClassGo's own test: signup takes the account/address lockout reservation before it changes anything; a locked account or unknown email gets 429 with no account, no student and no cookie, refused signups count as failures, and a good signup clears its account's count.
```console
$ session gotest . TestSignupGoesThroughLockout
PASS TestSignupGoesThroughLockout
```
exit: 0

### C-174
ClassGo's own test: a signed request reuses only the identity the SSO path made for that verified email; a LAN-made admin or superadmin identity whose username equals the signed email is not reused, so with no configured administrator email the request is refused with 403, and with one it gets a plain SSO admin identity.
```console
$ session gotest . TestOutpostSSO_ReuseBoundToSSOPrincipal
PASS TestOutpostSSO_ReuseBoundToSSOPrincipal
```
exit: 0

### C-126
Logout over the tunnel ends the session and sets a short-lived logout marker.
```console
$ session request GET /logout --sso nora.quinn@example.test --jar s1
302 text/html
-> /login
set-cookie classgo_session=; Path=/; Max-Age=0; HttpOnly
set-cookie classgo_logout=1; Path=/; Max-Age=10; HttpOnly; SameSite=Lax
```
exit: 0

### C-127
While the marker lasts, the signed headers do not mint a new session.
```console
$ session request GET /dashboard --sso nora.quinn@example.test --jar s1
302 text/html
-> /login
```
exit: 0

### C-128
ClassGo's own test: logout over the cloud is not undone by the trusted headers.
```console
$ session gotest . TestLogoutOverCloud
PASS TestLogoutOverCloud
```
exit: 0

### C-129
ClassGo's own test: SSO with an empty secret ignores the headers.
```console
$ session gotest . TestOutpostSSO_SecretEmptyNoOps
PASS TestOutpostSSO_SecretEmptyNoOps
```
exit: 0

### C-130
ClassGo's own test: a comma-separated list of secrets accepts each tile's signature.
```console
$ session gotest . TestOutpostSSO_MultipleSecrets
PASS TestOutpostSSO_MultipleSecrets
```
exit: 0

### C-131
ClassGo's own test: admin identifiers resolve by username or email alias.
```console
$ session gotest ./internal/handlers TestResolveAdmin
PASS TestResolveAdmin
```
exit: 0

### C-132
Stop the app.
```console
$ session stop
stopped
```
exit: 0

### C-133
Start it again on the same state folder; the port is new.
```console
$ session serve
http://localhost:.../
```
exit: 0

### C-134
Sessions live in memory: an old cookie no longer works.
```console
$ session request GET /api/account/list --jar a
401 application/json
{"error":"Session expired","ok":false}
```
exit: 0

### C-135
The lockout lives in memory too: Nora logs in again.
```console
$ session request POST /api/login '{"email":"nora.quinn@example.test","password":"pw-nora-1"}' --jar n3
200 application/json
set-cookie classgo_session={TOKEN}; Path=/; Max-Age=28800; HttpOnly; SameSite=Lax
{"ok":true,"redirect":"/home","role":"user"}
```
exit: 0

### C-136
Stop it.
```console
$ session stop
stopped
```
exit: 0

### C-137
Stopping again: none runs.
```console
$ session stop
not running
```
exit: 0

### C-138
No app runs.
```console
$ session status --json
{"running":false,"schema_version":"classgo-session-launcher-v1"}
```
exit: 0

### C-139
A request needs a running app.
```console
$ session request GET /login
error: the app is not running (start it with: session serve)
```
exit: 1

### C-140
A request without a path prints the usage text.
```console
$ session request GET
usage: session serve | status --json | request METHOD PATH [JSON-BODY] [--jar NAME] [--cookie TEXT] [--cloud] [--sso EMAIL | --sso-bad EMAIL | --sso-stale EMAIL | --sso-unsigned EMAIL] [--groups G] [--headers] [--has TEXT]... | stop | gotest PKG NAME
```
exit: 2

### C-141
An unknown option prints the usage text.
```console
$ session request GET /login --bogus
usage: session serve | status --json | request METHOD PATH [JSON-BODY] [--jar NAME] [--cookie TEXT] [--cloud] [--sso EMAIL | --sso-bad EMAIL | --sso-stale EMAIL | --sso-unsigned EMAIL] [--groups G] [--headers] [--has TEXT]... | stop | gotest PKG NAME
```
exit: 2
