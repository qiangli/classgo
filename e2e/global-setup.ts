import path from 'path';
import { existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'fs';
import { randomBytes } from 'crypto';
import { userInfo } from 'os';
import { buildServer, startServer, waitForReady } from './helpers/server.js';
import { adminLogin } from './helpers/api.js';

function loadEnvFile(filePath: string) {
  if (!existsSync(filePath)) return;
  const lines = readFileSync(filePath, 'utf-8').split('\n');
  for (const line of lines) {
    const trimmed = line.trim();
    if (!trimmed || trimmed.startsWith('#')) continue;
    const eqIdx = trimmed.indexOf('=');
    if (eqIdx === -1) continue;
    const key = trimmed.slice(0, eqIdx).trim();
    const value = trimmed.slice(eqIdx + 1).trim();
    if (!process.env[key]) {
      process.env[key] = value;
    }
  }
}

async function globalSetup() {
  // Load .env from project root, then ~/.env as fallback
  loadEnvFile(path.resolve(__dirname, '..', '.env'));
  loadEnvFile(path.join(process.env.HOME || '', '.env'));
  // Admin tests run against a sandbox admin unless real credentials are given.
  // The suite builds its server with -tags e2efake and logs in as the user
  // running it with a fresh random password that exists only for this run
  // (internal/auth/fake_e2e.go). No real account or password is used.
  // CLASSGO_E2E_FAKE_ADMIN=0 turns this off (admin tests then skip).
  // A session file left by an earlier run must never stand in for this run's
  // login: the admin fixture treats the file's existence as admin access.
  rmSync(path.join(__dirname, '.auth', 'admin-state.json'), { force: true });

  let fakeAdmin = false;
  if (!process.env.CLASSGO_TEST_ADMIN_USER && !process.env.CLASSGO_TEST_ADMIN_PASS &&
      process.env.CLASSGO_E2E_FAKE_ADMIN !== '0') {
    const pass = randomBytes(24).toString('hex');
    process.env.CLASSGO_E2E_FAKE_ADMIN_PASS = pass;
    process.env.CLASSGO_TEST_ADMIN_USER = userInfo().username;
    process.env.CLASSGO_TEST_ADMIN_PASS = pass;
    fakeAdmin = true;
  }

  console.log(fakeAdmin ? 'Building server (sandbox admin, -tags e2efake)...' : 'Building server...');
  buildServer(fakeAdmin);

  console.log('Starting test server on port 9090...');
  const state = startServer(9090, 'data/csv.example');

  console.log('Waiting for server to be ready...');
  await waitForReady(state.baseURL);
  console.log('Server ready.');

  // Attempt admin auth if credentials provided
  const user = process.env.CLASSGO_TEST_ADMIN_USER;
  const pass = process.env.CLASSGO_TEST_ADMIN_PASS;
  if (user && pass) {
    console.log(fakeAdmin ? 'Authenticating as the sandbox admin...' : 'Authenticating as admin...');
    mkdirSync(path.join(__dirname, '.auth'), { recursive: true, mode: 0o700 });
    const cookie = await adminLogin(user, pass);
    if (cookie) {
      const storageState = {
        cookies: [{
          name: 'classgo_session',
          value: cookie.split('=')[1],
          domain: 'localhost',
          path: '/',
          httpOnly: true,
          secure: false,
          sameSite: 'Lax' as const,
          expires: -1,
        }],
        origins: [],
      };
      writeFileSync(
        path.join(__dirname, '.auth', 'admin-state.json'),
        JSON.stringify(storageState, null, 2),
        { mode: 0o600 }
      );
      console.log('Admin auth saved.');
    } else {
      console.warn('Admin login failed — admin tests will be skipped.');
    }
  } else {
    console.log('No CLASSGO_TEST_ADMIN_USER/PASS set — admin tests will be skipped.');
  }
}

export default globalSetup;
