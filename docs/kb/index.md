# kb index

1 page(s). Search: `bashy kb search <query>` — check before starting a task; `bashy kb retro` after. Pages live under pages/.

- #1 [classgo-e2e-admin-specs-use-a-sandbox-admin-not-real-credentials](pages/classgo-e2e-admin-specs-use-a-sandbox-admin-not-real-credentials.md) `validated/gotcha` ClassGo e2e admin specs use a sandbox admin, not real credentials — When running ClassGo Playwright admin specs: with no CLASSGO_TEST_ADMIN_* set, e2e/global-setup builds bin/classgo-e2e with -tags e2efake and logs in as the process owner with a random per-run password (internal/auth/fake_e2e.go). Do not ask the owner for real credentials. An e2efake binary refuses to start without CLASSGO_E2E_FAKE_ADMIN_PASS. CLASSGO_E2E_FAKE_ADMIN=0 restores the old skip. Baseline on main d627ece: 634 pass / 24 fail; mobile-checkout 'checkout after check-in succeeds' is flaky.
