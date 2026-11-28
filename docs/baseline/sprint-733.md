# Sprint 733 pre-partition baseline

The public baseline is `37e7264b2692b8dc2e76812b47f12ed7044bf656`, the S0-approved revision. The test checkout started at `d9b73f559a58bfac93ed5c7dc7cf25424e894bcb`, which has the same Git tree as the approved revision. The browser route matrix was the only test added for this run.

| Component | Version / venue |
| --- | --- |
| Go | `go1.26.1 darwin/arm64` |
| Node.js | `26.5.0` |
| Playwright | `1.59.1` from `e2e/package-lock.json` |
| Browser | Chromium headless shell `147.0.7727.15`, desktop and Pixel 5 profiles |

## Browser configuration and fixtures

ClassGo looks for the checkout-root `config.json` first and falls back to `~/.classgo/config.json`. The shared server starts with a fresh home and reads its generated home config on subsequent restarts. The cloud SSO harness temporarily writes and restores checkout-root `config.json` and starts its ClassGo process with a separate temporary home.

| Source | Key names |
| --- | --- |
| Generated shared-server config | `app_name`, `data_dir`, `db_path`, `port`, `pin_mode`, `administrators`, `administrators[].username`, `administrators[].role`, `outpost` |
| Shared and cloud server CLI overrides | `port`, `data_dir`, `db_path`, `backup_dir`, `export_dir`, `report_dir` |
| Temporary cloud config | `app_name`, `administrators`, `administrators[].username`, `administrators[].email`, `administrators[].role`, `outpost`, `outpost.sso`, `outpost.sso_secret` |
| Browser setup and server environment | `HOME`, `APP_NAME`, `CLASSGO_TEST_ADMIN_USER`, `CLASSGO_TEST_ADMIN_PASS`, `CLASSGO_DISABLE_LOGIN_LIMITER`, `PLAYWRIGHT_BROWSERS_PATH` |

Both servers use the public synthetic CSV fixture in `data/csv.example` and temporary SQLite, backup, export and report locations. The temporary backup location prevents the server from auto-restoring historical state into an empty DB. The cloud harness uses a freshly generated signing secret and synthetic identities. The browser helper disables the general login limiter on the shared server. The mobile project restarts the shared server against a fresh DB.

Use an isolated checkout without a repo-root `.env`, `config.json`, `raw/` data, or `e2e/.auth/admin-state.json`. Global setup prefers inherited credentials, then checks the checkout and home `.env` files for fallbacks. The admin fixture also checks for cached storage state. Use a fresh home and unset both admin variables. The Playwright run needs the port 9090 claim and free ports 9095 and 9096 for the cloud harness. Never run this harness against an operator checkout because it temporarily rewrites the root config. `make test` can also leave a synthetic root `config.json` from the PIN tests. Run the browser gate first in a clean checkout, or remove only that generated config before starting the browser gate.

## Repeat the comparison

With an isolated checkout and the port claim held, run the following from the repo root. Set `PLAYWRIGHT_BROWSERS_PATH` before changing `HOME` so both commands use the same browser installation.

```sh
export PLAYWRIGHT_BROWSERS_PATH="$(mktemp -d)"
(cd e2e && npm ci && npx playwright install chromium --only-shell)

(
  export HOME="$(mktemp -d)"
  unset APP_NAME CLASSGO_TEST_ADMIN_USER CLASSGO_TEST_ADMIN_PASS CLASSGO_UPDATE_ROUTE_MATRIX
  make test-e2e
)

(
  export HOME="$(mktemp -d)"
  unset APP_NAME
  make test
)
```

The [route matrix](../../e2e/golden/route-matrix.json) pins 101 registered paths, 96 from `main.go` and five from `scheduler.RegisterRoutes`. App ownership comes from the [partition table](../sprint-733-master-execution-plan.md#the-partition-101-routes). The spec sends a GET to each literal path, once as anonymous LAN and once as anonymous with `X-Forwarded-Prefix`. Each request has a fresh cookie jar and disables redirect following. The JSON records both status codes, the raw `Location` and `Cache-Control` headers, and the content type. Missing headers are `null`.

The anonymous probes cannot distinguish `RequireAdminAPI` from `RequireSuperAdminAPI`. They do not authenticate with SSO, exercise other HTTP methods, validate response bodies, upgrade WebSocket connections, or walk paths underneath static or scheduler prefixes. The matrix uses the baseline inventory, so new registered paths require an explicit inventory update.

To regenerate deliberately, keep the same isolated configuration and port claim, then run from `e2e/`. For a partition-only comparison, leave the update flag unset and compare against the committed file.

```sh
CLASSGO_UPDATE_ROUTE_MATRIX=1 npx playwright test route-matrix.spec.ts --project=chromium
```

## Gate results

| Gate | Passed | Skipped | Failed | Did not run |
| --- | ---: | ---: | ---: | ---: |
| `make test` | 263 | 1 | 0 | 0 |
| `make test-e2e` initial attempt | 3 | 638 | 13 | 4 |
| `make test-e2e` with the pinned browser executable available | 18 | 638 | 2 | 0 |

The Go count includes 236 top-level passes and 27 passing subtests across six packages. Five packages reported no test files (`auth`, `backup`, `models`, `reports`, `scheduler`). The only skip was `TestReadXLSFile_ActualFile`, which needs a raw namelist excluded from the public fixture.

The first browser attempt could not launch the pinned Chromium headless shell. The six mobile student check-in and checkout cases failed in each browser project, and the first page test in `cloud-sso.spec.ts` failed to launch. The subsequent four cloud tests did not run. The three passes were the off-mount proxy request, the route matrix, and mobile server setup. Installation stalled during extraction after downloading the archive. The second run used the same pinned Playwright browser archive, checked with `unzip -t` and extracted into a temporary `PLAYWRIGHT_BROWSERS_PATH`.

In the second run, both browser projects failed `checkout after check-in succeeds` in `mobile-checkout.spec.ts`. Check-in succeeded and the signoff dialog appeared. The test timed out after 30 seconds while clicking `#tracker-submit-btn`, which remained disabled. The other student attendance cases, all six simulated cloud checks, mobile server setup, and the route matrix passed.

A comparison with one deliberately changed golden status failed and identified the affected route. The recorded golden was restored byte for byte.

Playwright reported the same skip reason for all 638 skips, `Admin credentials not provided` (629 desktop and nine mobile). The gate also applies to tests whose later steps use ordinary roster roles or check anonymous access when they share the admin setup. The sprint manager owns the separate credentialed comparison.

## Behavior evidence and limits

| Area | Evidence from this run |
| --- | --- |
| Student and teacher attendance | Existing Go tests cover both, including unknown users and duplicate check-in. The browser student check-in cases passed, and the two browser checkout failures are described above. There is no teacher-attendance browser spec. |
| PIN and checkout signoff | Go covers PIN modes, checkout gating and task signoff. The dedicated Playwright PIN and signoff specs require the admin fixture. |
| Profile task assignment | Go covers automatic assignment after user-profile save and skips fields with existing values. Browser profile and auto-assignment specs require the admin fixture. |
| Schedule and enrollment | Go covers schedule materialization and conflicts, plus class-scoped tasks for enrolled students. Browser schedule and enrollment specs require the admin fixture. The broader handler characterization is S1c. |
| Role-scoped reports | The matrix covers anonymous report routes. The report browser spec requires the admin fixture, and `internal/reports` had no Go test files at this revision. Builder and role-scope characterization is S1b. |
| Outpost login, logout and deep links | Go covers synthetic signed SSO, prefixed path handling and local cloud logout behavior. The simulated browser tunnel covers synthetic admin and parent login, mounted navigation, LAN-only gating and the cloud logout link target. The harness has no live Outpost, Cloudbox, OAuth round trip, or deployment-specific deep links. |
| Backup, restore and legacy upgrade | The matrix covers anonymous data routes. The skipped `backup-restore.spec.ts` exercises scheduler backup and export, and the root Go restore test covers soft-deleted roster data. A full backup/restore round trip and old-schema upgrade fixture belong to S1b. Existing `MigrateUsersFromMemos` tests pass using a generated synthetic SQLite credential store. |

## Credentialed browser comparison (manager, 2026-11-27)

The sprint manager ran the full Playwright suite with admin test credentials, on the pre-sprint base (`main` at `56b8cd0`) and on the integrated sprint tip (`43205ce` code, merged S1–S4). Both runs used the same isolated venue: a fresh `HOME`, the synthetic fixture, the port 9090 claim, and the pinned Chromium headless shell. The credentials were never written to the repository.

| Revision | Tests | Passed | Failed |
|---|---:|---:|---:|
| Base `56b8cd0` | 657 | 632 | 25 |
| Tip (sprint 733) | 658 (adds the route matrix) | 632 | 26 |

**No regressions.** Every failure on the tip also fails on the base, except `mobile-checkout.spec.ts › checkout after check-in succeeds` in the desktop project. That test is flaky on both revisions: three targeted runs of `mobile-checkout.spec.ts` failed 2, 2 and 1 of its 2 cases on the tip, and 1, 2 and 2 on the base. It is the same disabled sign-off submit button recorded in the uncredentialed baseline above.

The 25 failures that already fail on base are tracked for follow-up and are not part of this sprint:

- Mobile PIN flows (`mobile-pin-flows.spec.ts`, both projects): PIN off, center PIN on, and personal PIN.
- Checkout with sign-off (`checkout-tracker.spec.ts`, `mobile-checkout.spec.ts`, both projects) and `late-signoff.spec.ts`.
- PIN changes mid-session (`pin-mid-session.spec.ts`), `admin-pin.spec.ts`, and the wrong-PIN kiosk case.
- Home-page edit mode and preferences (`home-page.spec.ts`).
- The schedule edit modal pickers (`schedule-edit-ui.spec.ts`).
