// Outpost cloud-tunnel simulator for E2E.
//
// Real deployments put classgo behind outpost + cloudbox. That chain:
//   1. mounts the app under a path prefix (e.g. /h/<host>/app/<name>/),
//   2. strips the prefix before forwarding to classgo and stamps
//      X-Forwarded-Prefix + HMAC-signed Remote-User identity headers,
//   3. rewrites redirect Location headers to re-add the prefix, and
//   4. serves a DIFFERENT origin at the cloudbox root — anything outside the
//      app mount is NOT classgo.
//
// This helper reproduces all four so browser tests exercise the exact
// environment where the cloud-only bugs live: absolute (leading-slash) fetch
// URLs escape the mount and hit the cloudbox origin (point 4 → HTML, not JSON),
// and trusted-header SSO re-mints a session on every request (so logout needs
// the suppression marker to stick).
import http from 'http';
import crypto from 'crypto';
import { spawn, ChildProcess, execSync } from 'child_process';
import { writeFileSync, readFileSync, existsSync, rmSync } from 'fs';
import path from 'path';
import { SERVER_BIN } from './server.js';

const PROJECT_ROOT = path.resolve(__dirname, '..', '..');

export const CLOUD_PREFIX = '/h/e2e/app/lern';
const SSO_SECRET = crypto.randomBytes(32).toString('hex');
export const ADMIN_EMAIL = 'e2e-admin@example.com';
// A parent that exists in data/csv.example (P001 Wei Wang) — used for the
// non-admin SSO path so the user dashboard's data fetches are exercised too.
export const PARENT_EMAIL = 'wei@example.com';

// Mutable identity the proxy stamps. Tests set `.email` before navigating;
// "" means an anonymous cloud caller (no Remote-User), which classgo treats
// as unauthenticated and shows the login form.
export interface Identity { email: string }

export function signIdentity(secret: string, email: string, role: string, prefix: string, ts: string): string {
  const payload = `${email}\n${role}\n${prefix}\n${ts}`;
  return crypto.createHmac('sha256', secret).update(payload).digest('hex');
}

export interface CloudStack {
  classgoPort: number;
  proxyURL: string;   // origin of the simulated cloudbox, e.g. http://localhost:9096
  mountURL: string;   // proxyURL + CLOUD_PREFIX — the app's public base
  identity: Identity; // mutate .email between navigations to switch user
  stop: () => void;
}

async function waitForReady(url: string, timeoutMs = 15_000): Promise<void> {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    try {
      const res = await fetch(url);
      if (res.ok) return;
    } catch { /* not up yet */ }
    await new Promise(r => setTimeout(r, 300));
  }
  throw new Error(`cloud classgo not ready after ${timeoutMs}ms`);
}

// startCloudStack spawns a dedicated classgo with SSO configured (the shared
// e2e server has no secret) plus the outpost-simulating proxy in front.
export async function startCloudStack(classgoPort: number, proxyPort: number): Promise<CloudStack> {
  // classgo must run from PROJECT_ROOT so template.ParseGlob("templates/*.html")
  // and the static file server resolve. loadConfig reads ./config.json (cwd)
  // first, so we temporarily write our SSO config there and restore it once the
  // server has booted (read its config). The shared :9090 server already read
  // its config at startup, so this window doesn't affect it.
  const configPath = path.join(PROJECT_ROOT, 'config.json');
  const origConfig = existsSync(configPath) ? readFileSync(configPath, 'utf-8') : null;
  const restoreConfig = () => {
    try {
      if (origConfig === null) rmSync(configPath, { force: true });
      else writeFileSync(configPath, origConfig);
    } catch { /* best effort */ }
  };

  writeFileSync(configPath, JSON.stringify({
    app_name: 'CloudE2E',
    outpost: { sso: true, sso_secret: SSO_SECRET },
    administrators: [
      { username: 'e2e-admin', email: ADMIN_EMAIL, role: 'admin' },
    ],
  }, null, 2));

  const tmpDir = execSync('mktemp -d /tmp/classgo-cloud-e2e-XXXXXX').toString().trim();
  const proc: ChildProcess = spawn(
    SERVER_BIN,
    [
      '-port', String(classgoPort),
      '-data-dir', path.join(PROJECT_ROOT, 'data', 'csv.example'),
      '-db', path.join(tmpDir, 'classgo.db'),
      '-backup-dir', path.join(tmpDir, 'backups'),
      '-export-dir', path.join(tmpDir, 'exports'),
      '-report-dir', path.join(tmpDir, 'reports'),
    ],
    { cwd: PROJECT_ROOT, detached: true, stdio: 'ignore', env: { ...process.env, HOME: tmpDir } },
  );
  proc.unref();

  try {
    await waitForReady(`http://localhost:${classgoPort}/api/settings`);
  } finally {
    restoreConfig();
  }

  const identity: Identity = { email: '' };
  const proxy = startProxy(proxyPort, classgoPort, identity);

  return {
    classgoPort,
    proxyURL: `http://localhost:${proxyPort}`,
    mountURL: `http://localhost:${proxyPort}${CLOUD_PREFIX}`,
    identity,
    stop: () => {
      try { proxy.close(); } catch { /* ignore */ }
      try { process.kill(proc.pid!, 'SIGTERM'); } catch { /* ignore */ }
      try { rmSync(tmpDir, { recursive: true, force: true }); } catch { /* ignore */ }
      restoreConfig();
    },
  };
}

const IDENTITY_HEADERS = [
  'remote-user', 'remote-email', 'remote-name', 'remote-groups',
  'x-periscope-user', 'x-periscope-role',
  'x-outpost-identity-ts', 'x-outpost-identity-sig',
];

function startProxy(proxyPort: number, classgoPort: number, identity: Identity): http.Server {
  const server = http.createServer((req, res) => {
    const reqUrl = req.url || '/';
    const onMount = reqUrl === CLOUD_PREFIX
      || reqUrl.startsWith(CLOUD_PREFIX + '/')
      || reqUrl.startsWith(CLOUD_PREFIX + '?');

    if (!onMount) {
      // Off-mount: this is the cloudbox origin, NOT classgo. An absolute
      // (leading-slash) fetch from a page escapes the mount and lands here.
      res.statusCode = 404;
      res.setHeader('content-type', 'text/html; charset=utf-8');
      res.end('<!doctype html><html><body><h1>cloudbox</h1><p>no app mounted at this path</p></body></html>');
      return;
    }

    let fwd = reqUrl.slice(CLOUD_PREFIX.length);
    if (fwd === '') fwd = '/';
    if (fwd.startsWith('?')) fwd = '/' + fwd;

    const headers: http.OutgoingHttpHeaders = { ...req.headers };
    headers['host'] = `localhost:${classgoPort}`;
    headers['x-forwarded-prefix'] = CLOUD_PREFIX;
    // A browser can't be trusted to set identity headers — strip any, then
    // stamp our own signed set (what outpost does).
    for (const h of IDENTITY_HEADERS) delete headers[h];
    if (identity.email) {
      const ts = String(Math.floor(Date.now() / 1000));
      const role = '';
      headers['remote-user'] = identity.email;
      headers['x-periscope-user'] = identity.email;
      headers['x-periscope-role'] = role;
      headers['x-outpost-identity-ts'] = ts;
      headers['x-outpost-identity-sig'] = signIdentity(SSO_SECRET, identity.email, role, CLOUD_PREFIX, ts);
    }

    const upstream = http.request(
      { host: 'localhost', port: classgoPort, method: req.method, path: fwd, headers },
      (up) => {
        // Re-add the prefix to redirect targets, like outpost's ModifyResponse.
        const loc = up.headers['location'];
        if (typeof loc === 'string' && loc.startsWith('/') && !loc.startsWith(CLOUD_PREFIX)) {
          up.headers['location'] = CLOUD_PREFIX + loc;
        }
        res.writeHead(up.statusCode || 502, up.headers);
        up.pipe(res);
      },
    );
    upstream.on('error', () => {
      if (!res.headersSent) res.writeHead(502);
      res.end('proxy error');
    });
    req.pipe(upstream);
  });
  server.listen(proxyPort);
  return server;
}
