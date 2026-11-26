import { readFileSync, existsSync } from 'fs';
import path from 'path';

const BASE_URL = 'http://localhost:9090';

let apiCallCounter = 0;

export async function checkinViaAPI(studentName: string, deviceType = 'mobile', pin?: string) {
  // Use unique device_id per call to avoid rate limiter conflicts across tests
  const body: Record<string, string> = {
    student_name: studentName,
    device_type: deviceType,
    device_id: `e2e-${process.pid}-${++apiCallCounter}`,
  };
  if (pin) body.pin = pin;
  const res = await fetch(`${BASE_URL}/api/checkin`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  return res.json();
}

export async function checkoutViaAPI(studentName: string, pin?: string) {
  const body: Record<string, string> = { student_name: studentName };
  if (pin) body.pin = pin;
  const res = await fetch(`${BASE_URL}/api/checkout`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  return res.json();
}

export async function getStatusViaAPI(studentName: string) {
  const res = await fetch(`${BASE_URL}/api/status?student_name=${encodeURIComponent(studentName)}`);
  return res.json();
}

export async function setPinModeViaAPI(cookie: string, mode: 'off' | 'center') {
  const res = await fetch(`${BASE_URL}/api/admin/pin/mode`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Cookie: cookie },
    body: JSON.stringify({ pin_mode: mode }),
  });
  return res.json();
}

export async function setPinViaAPI(cookie: string, pin: string) {
  const res = await fetch(`${BASE_URL}/api/admin/pin`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Cookie: cookie },
    body: JSON.stringify({ pin }),
  });
  return res.json();
}

export async function setStudentPinRequireViaAPI(cookie: string, studentId: string, requirePin: boolean) {
  const res = await fetch(`${BASE_URL}/api/v1/student/pin/require`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Cookie: cookie },
    body: JSON.stringify({ student_id: studentId, require_pin: requirePin }),
  });
  return res.json();
}

export async function resetStudentPinViaAPI(cookie: string, studentId: string) {
  const res = await fetch(`${BASE_URL}/api/v1/student/pin/reset`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Cookie: cookie },
    body: JSON.stringify({ student_id: studentId }),
  });
  return res.json();
}

export async function getSettingsViaAPI() {
  const res = await fetch(`${BASE_URL}/api/settings`);
  return res.json();
}

export async function pinCheckViaAPI(studentId: string) {
  const res = await fetch(`${BASE_URL}/api/pin/check?student_id=${encodeURIComponent(studentId)}`);
  return res.json();
}

export async function clearStudentTrackerItemsViaAPI(cookie: string, studentId: string) {
  const res = await fetch(`${BASE_URL}/api/tracker/student-items?student_id=${encodeURIComponent(studentId)}`, {
    headers: { Cookie: cookie },
  });
  const items = await res.json();
  if (!Array.isArray(items)) return;
  for (const item of items) {
    await fetch(`${BASE_URL}/api/tracker/student-items/delete`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Cookie: cookie },
      body: JSON.stringify({ id: item.id }),
    });
  }
}

/**
 * Force checkout a student by responding to any pending signoff items first.
 * This handles the case where global tracker items block regular checkout,
 * and retries with a dummy PIN if PIN is required.
 */
export async function forceCheckoutViaAPI(studentName: string, pin?: string) {
  // First try regular checkout
  let result = await checkoutViaAPI(studentName, pin);
  if (result.ok) return result;

  // If PIN is required and none provided, retry with common test PINs
  if (result.needs_pin && !pin) {
    for (const tryPin of ['1234', '4444', '7777', '3333']) {
      result = await checkoutViaAPI(studentName, tryPin);
      if (result.ok) return result;
      if (!result.needs_pin) break; // Wrong PIN gives different error
    }
  }

  // If blocked by pending tasks, respond to them and checkout atomically
  if (result.pending_tasks && result.items) {
    const responses = result.items.map((item: any) => ({
      item_type: item.source === 'personal' ? 'personal' : 'global',
      item_id: item.id,
      item_name: item.name || '',
      status: 'done',
      notes: '',
    }));
    const body: Record<string, any> = {
      student_name: studentName,
      responses,
    };
    if (pin) body.pin = pin;
    const res = await fetch(`${BASE_URL}/api/tracker/respond`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });
    return res.json();
  }

  // If not checked in, get due items and try respond endpoint
  const studentId = await findStudentId(studentName);
  if (studentId) {
    const dueRes = await fetch(
      `${BASE_URL}/api/tracker/due?student_id=${encodeURIComponent(studentId)}&signoff_only=true`
    );
    const dueItems = await dueRes.json();
    if (Array.isArray(dueItems) && dueItems.length > 0) {
      const responses = dueItems.map((item: any) => ({
        item_type: item.source === 'personal' ? 'personal' : 'global',
        item_id: item.id,
        item_name: item.name || '',
        status: 'done',
        notes: '',
      }));
      const body: Record<string, any> = {
        student_name: studentName,
        responses,
      };
      if (pin) body.pin = pin;
      const res = await fetch(`${BASE_URL}/api/tracker/respond`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
      return res.json();
    }
  }

  return result;
}

async function findStudentId(studentName: string): Promise<string> {
  const res = await fetch(`${BASE_URL}/api/students/search?q=${encodeURIComponent(studentName)}`);
  const students = await res.json();
  if (Array.isArray(students) && students.length > 0) return students[0].id;
  return '';
}

// --- Email-based login resolution -------------------------------------------
// Login is keyed on email (commit 999ea93: "switch user credential from
// EntityID to email"), but the suite addresses users by entity ID. These
// helpers resolve an entity's email from the admin directory; entities with no
// email on file get a synthetic one backfilled via the intended signup flow.
// Existing emails are never overwritten, so email-based assertions elsewhere
// (e.g. user-search) keep working.

const ADMIN_STATE = path.join(__dirname, '..', '.auth', 'admin-state.json');

function adminCookie(): string | null {
  if (!existsSync(ADMIN_STATE)) return null;
  try {
    const st = JSON.parse(readFileSync(ADMIN_STATE, 'utf-8'));
    const c = (st.cookies || []).find((x: any) => x.name === 'classgo_session');
    return c ? `classgo_session=${c.value}` : null;
  } catch {
    return null;
  }
}

interface DirEntity { id: string; first_name?: string; last_name?: string; email?: string; deleted?: boolean; _type?: string }

// lookupEntity reads the entity fresh from the admin directory every time —
// no caching. Tests mutate entity emails (e.g. saving parent info), so a cached
// email would go stale and no longer resolve at login. include_deleted=1 so we
// can also see (and restore) entities an earlier spec soft-deleted.
async function lookupEntity(entityId: string): Promise<DirEntity | undefined> {
  const cookie = adminCookie();
  if (!cookie) return undefined;
  const res = await fetch(`${BASE_URL}/api/v1/directory?include_deleted=1`, { headers: { Cookie: cookie } });
  if (!res.ok) return undefined;
  const data = await res.json();
  for (const k of ['students', 'parents', 'teachers']) {
    for (const e of (data[k] || [])) {
      if (e.id === entityId) return { ...e, _type: k };
    }
  }
  return undefined;
}

async function restoreEntity(type: string, id: string): Promise<void> {
  const cookie = adminCookie();
  if (!cookie) return;
  await fetch(`${BASE_URL}/api/v1/restore`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Cookie: cookie },
    body: JSON.stringify({ type, id }),
  });
}

// resolveEntity looks the entity up and, if an earlier spec soft-deleted it,
// restores it first — email login filters deleted rows, and the suite shares
// one DB across specs, so a shared entity (e.g. S001) deleted by a soft-delete
// test must be revived before later specs can log in as it. (The old entity-ID
// login read the users table directly and was immune to roster deletes.)
async function resolveEntity(entityId: string): Promise<DirEntity | undefined> {
  let entity = await lookupEntity(entityId);
  if (entity?.deleted && entity._type) {
    await restoreEntity(entity._type, entityId);
    entity = await lookupEntity(entityId);
  }
  return entity;
}

// Each helper login presents a distinct source IP so the suite's hundreds of
// logins don't pile into one per-IP brute-force bucket and trip the limiter
// (server honors X-Forwarded-For). No test asserts login rate-limiting; the
// rate-limit spec exercises check-in, not login.
// Counter lives on globalThis so it stays monotonic even though Playwright
// re-instantiates this module per spec file — otherwise the IPs would repeat
// across specs and a per-(email,IP) bucket could still accumulate to a lockout.
function uniqueLoginIP(): string {
  const g = globalThis as any;
  g.__classgoLoginIp = (g.__classgoLoginIp || 0) + 1;
  const c = g.__classgoLoginIp;
  return `10.${(c >> 16) & 0xff}.${(c >> 8) & 0xff}.${(c & 0xff) || 1}`;
}

async function postLogin(body: Record<string, any>): Promise<string | null> {
  const res = await fetch(`${BASE_URL}/api/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Forwarded-For': uniqueLoginIP() },
    body: JSON.stringify(body),
    redirect: 'manual',
  });
  const sc = res.headers.get('set-cookie');
  if (!sc) return null;
  const m = sc.match(/classgo_session=([^;]+)/);
  return m ? `classgo_session=${m[1]}` : null;
}

// emailForEntity returns the email the suite logs in with for an entity:
// its real email when present, otherwise a deterministic synthetic one.
export function emailForEntity(entity: DirEntity | undefined, entityId: string): string {
  const real = (entity?.email || '').trim();
  return real || `${entityId.toLowerCase()}@e2e.test`;
}

// loginEmailFor resolves the email the suite would log in with for an entity.
// Use it in specs that hit /api/login directly so they match the email-keyed
// credential shape.
export async function loginEmailFor(entityId: string): Promise<string> {
  const entity = await resolveEntity(entityId);
  return emailForEntity(entity, entityId);
}

export async function userLogin(entityId: string, password: string): Promise<string | null> {
  const entity = await resolveEntity(entityId);
  const email = emailForEntity(entity, entityId);
  // No email on file → backfill via signup (sets the empty email row and
  // creates the account+session in one shot).
  if (!(entity?.email || '').trim() && entity?.first_name && entity?.last_name) {
    const c = await postLogin({
      action: 'signup', first_name: entity.first_name, last_name: entity.last_name, email, password,
    });
    if (c) return c;
  }
  // setup mints a session for any email that resolves to an entity (idempotent);
  // login is the fallback once the account already exists.
  return (await postLogin({ action: 'setup', email, password }))
      ?? (await postLogin({ action: 'login', email, password }));
}

export async function reimportDataViaAPI(cookie: string) {
  await fetch(`${BASE_URL}/api/v1/import`, {
    method: 'POST',
    headers: { Cookie: cookie },
  });
}

export async function adminLogin(username: string, password: string): Promise<string | null> {
  const res = await fetch(`${BASE_URL}/admin/api/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ username, password }),
    redirect: 'manual',
  });
  const setCookie = res.headers.get('set-cookie');
  if (!setCookie) return null;
  const match = setCookie.match(/classgo_session=([^;]+)/);
  return match ? `classgo_session=${match[1]}` : null;
}
