import { test as base, Page } from '@playwright/test';
import path from 'path';
import { existsSync } from 'fs';
import { resetServerAndAdmin } from '../helpers/reset.js';

const ADMIN_STATE = path.join(__dirname, '..', '.auth', 'admin-state.json');

// Tracks the spec file we last reset for. Workers run serially (workers: 1),
// so this module-level value persists across files in the worker process and
// lets us reset the DB once per spec FILE rather than per test.
let lastResetFile = '';

export const test = base.extend<{ _dbReset: void; adminPage: Page }>({
  // Auto fixture: before the first test of each spec file, restart the server
  // with a fresh DB so cross-spec mutations (soft-deletes, renames, re-enrolls)
  // don't leak into later specs. Only runs when admin auth is available (the
  // specs that pollute and that are polluted are all admin-gated).
  _dbReset: [async ({}, use, testInfo) => {
    if (existsSync(ADMIN_STATE) && testInfo.file !== lastResetFile) {
      lastResetFile = testInfo.file;
      await resetServerAndAdmin();
    }
    await use();
  }, { auto: true }],

  // Depends on _dbReset so the reset (and admin re-login) completes before the
  // admin storage state is read for this context.
  adminPage: async ({ browser, _dbReset }, use) => {
    if (!existsSync(ADMIN_STATE)) {
      test.skip(true, 'Admin credentials not provided');
      return;
    }
    const ctx = await browser.newContext({ storageState: ADMIN_STATE });
    const page = await ctx.newPage();
    await use(page);
    await ctx.close();
  },
});

export { expect } from '@playwright/test';

export function hasAdminAuth(): boolean {
  return existsSync(ADMIN_STATE);
}
