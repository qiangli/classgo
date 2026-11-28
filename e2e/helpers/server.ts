import { execSync, spawn, ChildProcess } from 'child_process';
import { writeFileSync, readFileSync, unlinkSync, rmSync, existsSync } from 'fs';
import path from 'path';

const PROJECT_ROOT = path.resolve(__dirname, '..', '..');
const STATE_FILE = path.join(__dirname, '..', '.server-state.json');

interface ServerState {
  pid: number;
  dbPath: string;
  baseURL: string;
}

// The suite runs its own binary, never bin/classgo, so a test build is not
// mistaken for a deployable one.
export const SERVER_BIN = path.join(PROJECT_ROOT, 'bin', 'classgo-e2e');

// buildServer builds the suite's server. With fakeAdmin it is built with
// -tags e2efake: admin login then accepts only the sandbox password in
// CLASSGO_E2E_FAKE_ADMIN_PASS for the user running the suite, and never asks
// the operating system (internal/auth/fake_e2e.go).
export function buildServer(fakeAdmin = false): void {
  const tags = fakeAdmin ? '-tags e2efake ' : '';
  execSync(`go build ${tags}-o bin/classgo-e2e .`, { cwd: PROJECT_ROOT, stdio: 'inherit' });
}

export function startServer(port: number, dataDir: string): ServerState {
  const tmpDir = execSync('mktemp -d /tmp/classgo-e2e-XXXXXX').toString().trim();
  const dbPath = path.join(tmpDir, 'classgo.db');

  const proc: ChildProcess = spawn(
    SERVER_BIN,
    [
      '-port', String(port), '-data-dir', dataDir, '-db', dbPath,
      // Point backup/export/report dirs at the throwaway temp dir. The default
      // (data-dir/backups) is data/csv.example/backups, which holds committed
      // sample backups — classgo auto-restores from the latest one when the DB
      // is empty, polluting the fresh DB with historical attendance/responses.
      '-backup-dir', path.join(tmpDir, 'backups'),
      '-export-dir', path.join(tmpDir, 'exports'),
      '-report-dir', path.join(tmpDir, 'reports'),
    ],
    { cwd: PROJECT_ROOT, detached: true, stdio: 'ignore', env: { ...process.env, CLASSGO_DISABLE_LOGIN_LIMITER: '1' } }
  );
  proc.unref();

  const state: ServerState = {
    pid: proc.pid!,
    dbPath,
    baseURL: `http://localhost:${port}`,
  };
  writeFileSync(STATE_FILE, JSON.stringify(state));
  return state;
}

export async function waitForReady(baseURL: string, timeoutMs = 10_000): Promise<void> {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    try {
      const res = await fetch(`${baseURL}/api/settings`);
      if (res.ok) return;
    } catch {}
    await new Promise(r => setTimeout(r, 500));
  }
  throw new Error(`Server not ready after ${timeoutMs}ms`);
}

export function stopServer(): void {
  if (!existsSync(STATE_FILE)) return;
  const state: ServerState = JSON.parse(readFileSync(STATE_FILE, 'utf-8'));
  try {
    process.kill(state.pid, 'SIGTERM');
  } catch {}
  try {
    rmSync(path.dirname(state.dbPath), { recursive: true, force: true });
  } catch {}
  try {
    unlinkSync(STATE_FILE);
  } catch {}
}

export function getState(): ServerState {
  return JSON.parse(readFileSync(STATE_FILE, 'utf-8'));
}

// restartServer stops the running server and starts a fresh one with a new temp DB.
export async function restartServer(): Promise<void> {
  const oldState = getState();
  const port = parseInt(new URL(oldState.baseURL).port, 10);

  // Stop old server
  try { process.kill(oldState.pid, 'SIGTERM'); } catch {}
  // Wait until it stops accepting connections (port freed) — polling beats a
  // fixed sleep when this runs many times (per-spec reset).
  const downBy = Date.now() + 8000;
  while (Date.now() < downBy) {
    try {
      await fetch(`${oldState.baseURL}/api/settings`);
      await new Promise(r => setTimeout(r, 100));
    } catch {
      break; // connection refused → server is down
    }
  }
  // Clean up old DB
  try { rmSync(path.dirname(oldState.dbPath), { recursive: true, force: true }); } catch {}

  // Start fresh server on same port with same data dir
  const tmpDir = execSync('mktemp -d /tmp/classgo-e2e-XXXXXX').toString().trim();
  const dbPath = path.join(tmpDir, 'classgo.db');
  const proc: ChildProcess = spawn(
    SERVER_BIN,
    [
      '-port', String(port), '-data-dir', 'data/csv.example', '-db', dbPath,
      // Throwaway backup/export/report dirs — avoid auto-restoring the committed
      // sample backups under data/csv.example/backups into the fresh DB.
      '-backup-dir', path.join(tmpDir, 'backups'),
      '-export-dir', path.join(tmpDir, 'exports'),
      '-report-dir', path.join(tmpDir, 'reports'),
    ],
    { cwd: PROJECT_ROOT, detached: true, stdio: 'ignore', env: { ...process.env, CLASSGO_DISABLE_LOGIN_LIMITER: '1' } }
  );
  proc.unref();

  const state: ServerState = { pid: proc.pid!, dbPath, baseURL: oldState.baseURL };
  writeFileSync(STATE_FILE, JSON.stringify(state));

  await waitForReady(state.baseURL, 15_000);
}
