// Per-spec database reset.
//
// The whole suite shares one server + SQLite DB, and specs mutate shared
// roster entities (soft-delete, rename, re-enroll). The old entity-ID login
// tolerated that; the email-keyed login does not (it filters deleted rows and
// matches on the roster email), so cross-spec pollution now breaks later specs.
// We restart the server with a fresh DB (re-seeded from data/csv.example)
// before each spec FILE and re-mint the admin session so the stored
// admin-state stays valid. File granularity keeps within-file setup intact.
import { writeFileSync } from 'fs';
import path from 'path';
import { restartServer } from './server.js';
import { adminLogin } from './api.js';

const ADMIN_STATE = path.join(__dirname, '..', '.auth', 'admin-state.json');

export async function resetServerAndAdmin(): Promise<void> {
  await restartServer();
  // Re-mint the admin session — the restart dropped the in-memory session the
  // stored cookie pointed at.
  const user = process.env.CLASSGO_TEST_ADMIN_USER;
  const pass = process.env.CLASSGO_TEST_ADMIN_PASS;
  if (!user || !pass) return;
  const cookie = await adminLogin(user, pass);
  if (!cookie) return;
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
  writeFileSync(ADMIN_STATE, JSON.stringify(storageState, null, 2));
}
