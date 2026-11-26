// Cloud-tunnel (outpost + cloudbox) E2E coverage.
//
// These tests run against a dedicated classgo instance fronted by an
// outpost-simulating reverse proxy (see helpers/outpost.ts) so they exercise
// the exact prefix + trusted-header-SSO environment that LAN-direct tests
// can't. They lock in two cloud-only fixes:
//
//   1. Pages must use prefix-relative fetch URLs. An absolute "/api/..." URL
//      escapes the <base href> mount and hits the cloudbox origin (HTML, not
//      JSON), breaking data loads. The proxy returns cloudbox-style HTML for
//      off-mount paths, so a regression here fails loudly.
//   2. Logout must survive trusted-header SSO. The middleware re-mints a
//      session from the signed headers on every request; without the logout
//      suppression marker the post-logout redirect bounces straight back in.
import { test, expect } from '@playwright/test';
import {
  startCloudStack, CloudStack, CLOUD_PREFIX, ADMIN_EMAIL, PARENT_EMAIL,
} from '../helpers/outpost.js';

let stack: CloudStack;

test.describe('cloud tunnel (outpost SSO)', () => {
  test.describe.configure({ mode: 'serial' });

  test.beforeAll(async () => {
    stack = await startCloudStack(9095, 9096);
  });

  test.afterAll(() => {
    stack?.stop();
  });

  test('proxy serves cloudbox HTML off-mount (fidelity check)', async ({ request }) => {
    // An absolute "/api/v1/directory" from a page would land here. Confirm the
    // simulator answers as the cloudbox origin (HTML) — this is what makes the
    // absolute-vs-relative distinction observable in the browser tests below.
    const res = await request.get(`${stack.proxyURL}/api/v1/directory`, { failOnStatusCode: false });
    expect(res.status()).toBe(404);
    expect((res.headers()['content-type'] || '')).toContain('text/html');
    expect(await res.text()).toContain('cloudbox');
  });

  test('admin data page loads directory data over the tunnel', async ({ page }) => {
    stack.identity.email = ADMIN_EMAIL;

    // SSO mints an admin session; land directly on the Data section.
    await page.goto(`${stack.mountURL}/admin#data`);

    // The account switcher confirms we're authenticated (not bounced to login).
    await expect(page.locator('#account-switcher')).toBeVisible();

    // loadDataSection() fetches the prefix-relative 'api/v1/directory'. If it
    // regressed to an absolute path the fetch would get cloudbox HTML and
    // JSON.parse would throw, leaving the table empty.
    await expect(page.locator('#data-tbody tr')).not.toHaveCount(0);
    // P001 Wei Wang is in data/csv.example; the students tab is the default.
    await expect(page.locator('#data-tbody')).toContainText('Wang');
  });

  test('parent dashboard loads progress data over the tunnel', async ({ page }) => {
    stack.identity.email = PARENT_EMAIL;

    await page.goto(`${stack.mountURL}/dashboard`);
    await expect(page.locator('#account-switcher')).toBeVisible();

    // Progress fetches the prefix-relative 'api/dashboard/progress' and renders
    // into #progress-container (initial state "Loading..."). On success the
    // container leaves that state (real data or a "no data" message). If the
    // fetch regressed to an absolute path it would receive cloudbox HTML,
    // JSON.parse would throw (swallowed by loadProgress's catch), and the
    // container would stay stuck on "Loading..." forever.
    await page.locator('#nav-progress').click();
    await expect(page.locator('#progress-container')).not.toContainText('Loading', { timeout: 7000 });
  });

  test('home app tiles navigate within the tunnel, not to the cloudbox root', async ({ page }) => {
    stack.identity.email = ADMIN_EMAIL;
    await page.goto(`${stack.mountURL}/home`);
    await expect(page.locator('#account-switcher')).toBeVisible();

    // Clicking the Admin tile must resolve under the mount prefix. An absolute
    // "/admin" would hit the cloudbox origin root (404 / periscope) instead.
    await page.locator('#all-grid .app-tile-wrap', { hasText: 'Admin' }).locator('.app-tile').click();
    await page.waitForURL(new RegExp(`${CLOUD_PREFIX}/admin`));
    await page.waitForLoadState('domcontentloaded');
    expect(new URL(page.url()).pathname.startsWith(`${CLOUD_PREFIX}/admin`)).toBeTruthy();
    await expect(page.locator('body')).not.toContainText('cloudbox'); // not the off-mount page
  });

  test('cloud session: Mobile/Kiosk tiles shown but disabled, /kiosk blocked (LAN-only)', async ({ page, request }) => {
    stack.identity.email = ADMIN_EMAIL;
    await page.goto(`${stack.mountURL}/home`);
    await expect(page.locator('#all-grid')).toContainText('Admin');

    // LAN-only tiles are still shown over the web, but greyed-out / non-clickable.
    await expect(page.locator('#all-grid')).toContainText('Mobile');
    await expect(page.locator('#all-grid')).toContainText('Kiosk');
    const kioskTile = page.locator('#all-grid .app-tile-wrap', { hasText: 'Kiosk' }).locator('.app-tile');
    await expect(kioskTile).toHaveClass(/cursor-not-allowed/);

    // The kiosk route itself is rejected over the tunnel.
    const r = await request.get(`${stack.mountURL}/kiosk`, { failOnStatusCode: false });
    expect(r.status()).toBe(404);
  });

  test('cloud session: logout points at the cloudbox periscope, not local /logout', async ({ page }) => {
    stack.identity.email = ADMIN_EMAIL;
    await page.goto(`${stack.mountURL}/home`);
    await expect(page.locator('#account-switcher')).toBeVisible();

    // classgo can't end the cloudbox session, so over the tunnel the "Sign out"
    // link is repointed at the cloudbox origin root (where the user truly logs
    // out) — the local /logout link is gone.
    await page.locator('#account-switcher > button').click();
    await expect(page.locator('#account-dropdown a[href="logout"]')).toHaveCount(0);
    const cloudLogout = page.locator('#account-dropdown a', { hasText: 'Sign out (Cloud)' });
    await expect(cloudLogout).toHaveCount(1);
    expect(await cloudLogout.getAttribute('href')).toBe(new URL('/', stack.proxyURL).toString());
  });
});
