// weekly-summary: the standalone fixture preview of ClassGo's student weekly
// summary. It runs the one presentation module that ClassGo ships
// (static/js/reports-weekly-summary.js) against synthetic fixtures.
//
// It has no ClassGo database, session, config or credentials, serves on
// loopback only, on a port the system chooses, and answers GET and HEAD only.
//
// Node.js built-in modules only; no packages are installed.
//
// Environment:
//   WEEKLY_SUMMARY_IMPL   the ClassGo checkout whose module is shown (required)
//   WEEKLY_SUMMARY_STATE  where the server record is kept
//                         (default: $HOME/.weekly-summary-preview)

import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import vm from 'node:vm';
import { spawn } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const SCHEMA = 'classgo-weekly-summary-preview-v1';
const MODULE_REL = 'static/js/reports-weekly-summary.js';
const TEMPLATE_REL = 'templates/reports.html';
const MODULE_URL = '/reports-weekly-summary.js';
const LOOPBACK = ['127', '0', '0', '1'].join('.');
const FIXTURE_NAME = /^[a-z0-9][a-z0-9-]*$/;
const IDLE_MS = 30 * 60 * 1000;

const self = fileURLToPath(import.meta.url);
const folder = path.dirname(path.dirname(self));
const examplesDir = path.join(folder, 'examples');
const pagePath = path.join(path.dirname(self), 'index.html');

class Failure extends Error {}

function fail(message) {
    throw new Failure(message);
}

function implRoot() {
    const impl = process.env.WEEKLY_SUMMARY_IMPL;
    if (!impl) fail('WEEKLY_SUMMARY_IMPL is not set (run the lifecycle build step first)');
    return impl;
}

function modulePath() {
    return path.join(implRoot(), MODULE_REL);
}

function stateDir() {
    return process.env.WEEKLY_SUMMARY_STATE || path.join(os.homedir(), '.weekly-summary-preview');
}

function statePath() {
    return path.join(stateDir(), 'server.json');
}

// ---- rendering -----------------------------------------------------------

// renderMarkup runs the module source the way a page does (a classic script
// that sees `window`) and returns the markup it puts into the element.
function renderMarkup(moduleSource, dataText) {
    const sandbox = {};
    sandbox.window = sandbox;
    vm.createContext(sandbox);
    vm.runInContext(moduleSource, sandbox, { filename: MODULE_REL, timeout: 5000 });
    sandbox.__json = dataText;
    const out = vm.runInContext(
        '(function () {' +
        '  if (typeof ReportsWeeklySummary !== "object" || typeof ReportsWeeklySummary.render !== "function") {' +
        '    throw new Error("the module does not define ReportsWeeklySummary.render");' +
        '  }' +
        '  var el = { innerHTML: "" };' +
        '  ReportsWeeklySummary.render(el, JSON.parse(__json));' +
        '  return String(el.innerHTML);' +
        '})()',
        sandbox, { timeout: 5000 });
    return out;
}

const ENTITIES = { amp: '&', lt: '<', gt: '>', quot: '"', apos: "'", nbsp: ' ' };

// visibleText is the text a reader sees: tags removed, each run of text
// between tags trimmed with inner whitespace collapsed, empty runs dropped,
// one run per line, in document order.
function visibleText(markup) {
    return markup
        .replace(/<[^>]*>/g, '\n')
        .replace(/&(#?[a-zA-Z0-9]+);/g, (whole, name) => {
            if (name[0] === '#') {
                const code = name[1] === 'x' || name[1] === 'X' ? parseInt(name.slice(2), 16) : parseInt(name.slice(1), 10);
                return Number.isFinite(code) ? String.fromCodePoint(code) : whole;
            }
            return Object.prototype.hasOwnProperty.call(ENTITIES, name) ? ENTITIES[name] : whole;
        })
        .split('\n')
        .map((line) => line.replace(/\s+/g, ' ').trim())
        .filter((line) => line !== '')
        .join('\n');
}

function checkReportText(text, label) {
    let value;
    try {
        value = JSON.parse(text);
    } catch {
        fail(`${label} is not valid JSON`);
    }
    if (value === null || typeof value !== 'object' || Array.isArray(value)) {
        fail(`${label} is not a JSON object`);
    }
}

function readText(file) {
    try {
        return fs.readFileSync(file, 'utf8');
    } catch {
        fail(`cannot read ${file}`);
    }
}

function cmdRender(args) {
    let file = null;
    let expect = null;
    for (let i = 0; i < args.length; i++) {
        if (args[i] === '--expect') {
            expect = args[++i];
            if (expect === undefined) usage();
        } else if (args[i].startsWith('--')) {
            usage();
        } else if (file === null) {
            file = args[i];
        } else {
            usage();
        }
    }
    if (file === null) usage();
    const dataText = readText(file);
    checkReportText(dataText, file);
    const text = visibleText(renderMarkup(readText(modulePath()), dataText));
    if (expect === null) {
        process.stdout.write(text + '\n');
        return 0;
    }
    const want = readText(expect).replace(/\r\n/g, '\n').trim();
    if (text === want) {
        process.stdout.write('match\n');
        return 0;
    }
    process.stdout.write('mismatch\n');
    process.stderr.write(`expected (${expect}):\n${want}\ngot:\n${text}\n`);
    return 1;
}

// ---- the server ----------------------------------------------------------

function readState() {
    try {
        const state = JSON.parse(fs.readFileSync(statePath(), 'utf8'));
        if (Number.isInteger(state.pid) && Number.isInteger(state.port)) return state;
    } catch {
        // no record
    }
    return null;
}

function alive(pid) {
    try {
        process.kill(pid, 0);
        return true;
    } catch (err) {
        return err.code === 'EPERM';
    }
}

function runningState() {
    const state = readState();
    return state && alive(state.pid) ? state : null;
}

function urlOf(state) {
    return `http://${LOOPBACK}:${state.port}/`;
}

function send(res, method, status, type, body, extra) {
    const buf = Buffer.isBuffer(body) ? body : Buffer.from(body, 'utf8');
    res.writeHead(status, {
        'Content-Type': type,
        'Content-Length': buf.length,
        'Cache-Control': 'no-store',
        'X-Content-Type-Options': 'nosniff',
        ...extra,
    });
    res.end(method === 'HEAD' ? undefined : buf);
}

function handle(req, res) {
    const method = req.method || 'GET';
    if (method !== 'GET' && method !== 'HEAD') {
        req.resume();
        send(res, method, 405, 'text/plain; charset=utf-8', 'method not allowed\n', { Allow: 'GET, HEAD' });
        return;
    }
    const raw = req.url || '/';
    const q = raw.indexOf('?');
    const pathname = q === -1 ? raw : raw.slice(0, q);
    try {
        if (pathname === '/') {
            send(res, method, 200, 'text/html; charset=utf-8', fs.readFileSync(pagePath));
            return;
        }
        if (pathname === MODULE_URL) {
            // Read on every request from the ClassGo checkout: never a copy.
            send(res, method, 200, 'text/javascript; charset=utf-8', fs.readFileSync(modulePath()));
            return;
        }
        const m = /^\/fixtures\/([^/]+)\.json$/.exec(pathname);
        if (m && FIXTURE_NAME.test(m[1])) {
            const file = path.join(examplesDir, m[1] + '.json');
            if (fs.existsSync(file)) {
                send(res, method, 200, 'application/json', fs.readFileSync(file));
                return;
            }
        }
    } catch {
        send(res, method, 500, 'text/plain; charset=utf-8', 'cannot read the requested file\n');
        return;
    }
    send(res, method, 404, 'text/plain; charset=utf-8', 'not found\n');
}

// cmdServeChild is the detached server process. It records itself once it is
// listening, and leaves when stopped, when its record is gone or replaced, or
// after 30 minutes without a request.
function cmdServeChild() {
    implRoot();
    let last = Date.now();
    const server = http.createServer((req, res) => {
        last = Date.now();
        handle(req, res);
    });
    const leave = () => {
        const state = readState();
        if (state && state.pid === process.pid) fs.rmSync(statePath(), { force: true });
        server.close();
        process.exit(0);
    };
    process.on('SIGTERM', leave);
    process.on('SIGINT', leave);
    server.listen(0, LOOPBACK, () => {
        const record = { pid: process.pid, port: server.address().port, address: server.address().address };
        fs.mkdirSync(stateDir(), { recursive: true });
        const tmp = statePath() + '.' + process.pid;
        fs.writeFileSync(tmp, JSON.stringify(record) + '\n');
        fs.renameSync(tmp, statePath());
        setInterval(() => {
            const state = readState();
            if (!state || state.pid !== process.pid || Date.now() - last > IDLE_MS) leave();
        }, 1000);
    });
    return null;
}

function sleep(ms) {
    return new Promise((resolve) => setTimeout(resolve, ms));
}

async function cmdServe(args) {
    if (args.length) usage();
    let state = runningState();
    if (!state) {
        implRoot();
        fs.mkdirSync(stateDir(), { recursive: true });
        fs.rmSync(statePath(), { force: true });
        const log = fs.openSync(path.join(stateDir(), 'server.log'), 'a');
        const child = spawn(process.execPath, [self, '__serve'], { detached: true, stdio: ['ignore', log, log] });
        child.unref();
        fs.closeSync(log);
        for (let i = 0; i < 100 && !state; i++) {
            await sleep(50);
            state = runningState();
        }
        if (!state) fail('the preview server did not start (see server.log in the state directory)');
    }
    process.stdout.write(urlOf(state) + '\n');
    return 0;
}

async function cmdStop(args) {
    if (args.length) usage();
    const state = runningState();
    if (!state) {
        fs.rmSync(statePath(), { force: true });
        process.stdout.write('not running\n');
        return 0;
    }
    try {
        process.kill(state.pid, 'SIGTERM');
    } catch {
        // already gone
    }
    for (let i = 0; i < 100 && alive(state.pid); i++) await sleep(50);
    if (alive(state.pid)) fail(`the preview server (pid ${state.pid}) did not stop`);
    fs.rmSync(statePath(), { force: true });
    process.stdout.write('stopped\n');
    return 0;
}

function isLoopback(address) {
    return typeof address === 'string' && (address.startsWith('127.') || address === '::1');
}

function cmdStatus(args) {
    const json = args.length === 1 && args[0] === '--json';
    if (args.length && !json) usage();
    const state = runningState();
    if (json) {
        const out = state
            ? { loopback: isLoopback(state.address), running: true, schema_version: SCHEMA, url: urlOf(state) }
            : { running: false, schema_version: SCHEMA };
        process.stdout.write(JSON.stringify(out) + '\n');
    } else {
        process.stdout.write(state ? `running ${urlOf(state)}\n` : 'stopped\n');
    }
    return 0;
}

// ---- the client side: everything below reads the running preview ----------

function mustRun() {
    const state = runningState();
    if (!state) fail('the preview is not running (start it with: weekly-summary serve)');
    return state;
}

function request(state, method, pathname) {
    return new Promise((resolve, reject) => {
        const req = http.request({ host: LOOPBACK, port: state.port, method, path: pathname }, (res) => {
            const chunks = [];
            res.on('data', (c) => chunks.push(c));
            res.on('end', () => resolve({ status: res.statusCode, type: res.headers['content-type'] || '', body: Buffer.concat(chunks) }));
        });
        req.setTimeout(5000, () => req.destroy(new Error('timed out')));
        req.on('error', reject);
        req.end();
    });
}

async function fetchOK(state, pathname) {
    let res;
    try {
        res = await request(state, 'GET', pathname);
    } catch (err) {
        fail(`GET ${pathname} failed: ${err.message}`);
    }
    if (res.status !== 200) fail(`GET ${pathname} answered ${res.status}`);
    return res.body;
}

async function cmdRequest(args) {
    if (args.length !== 2 || !/^[A-Z]+$/.test(args[0]) || !args[1].startsWith('/')) usage();
    const state = mustRun();
    let res;
    try {
        res = await request(state, args[0], args[1]);
    } catch (err) {
        fail(`${args[0]} ${args[1]} failed: ${err.message}`);
    }
    process.stdout.write(`${res.status} ${res.type.split(';')[0].trim()}\n`);
    return 0;
}

async function cmdView(args) {
    let name = 'week';
    if (args.length === 2 && args[0] === '--fixture') name = args[1];
    else if (args.length) usage();
    if (!FIXTURE_NAME.test(name)) fail(`no fixture named ${name}`);
    const state = mustRun();
    const fixture = await request(state, 'GET', `/fixtures/${name}.json`).catch((err) => fail(`the preview did not answer: ${err.message}`));
    if (fixture.status !== 200) fail(`no fixture named ${name}`);
    const dataText = fixture.body.toString('utf8');
    checkReportText(dataText, `fixture ${name}`);
    const moduleSource = (await fetchOK(state, MODULE_URL)).toString('utf8');
    process.stdout.write(visibleText(renderMarkup(moduleSource, dataText)) + '\n');
    return 0;
}

async function cmdSource(args) {
    if (args.length !== 1 || args[0] !== '--json') usage();
    const state = mustRun();
    const onDisk = fs.readFileSync(modulePath());
    const served = await fetchOK(state, MODULE_URL);
    const template = readText(path.join(implRoot(), TEMPLATE_REL));
    const page = (await fetchOK(state, '/')).toString('utf8');
    const out = {
        module: MODULE_REL,
        page_loads_module: /<script\s+src="reports-weekly-summary\.js"\s*>\s*<\/script>/.test(page),
        schema_version: SCHEMA,
        served_matches_source: Buffer.compare(onDisk, served) === 0,
        template: TEMPLATE_REL,
        template_delegates: /ReportsWeeklySummary\.render\(/.test(template),
        template_loads_module: /<script\s+src="static\/js\/reports-weekly-summary\.js"\s*>\s*<\/script>/.test(template),
    };
    process.stdout.write(JSON.stringify(out) + '\n');
    return 0;
}

function usage() {
    process.stderr.write(
        'usage: weekly-summary render FILE [--expect FILE]\n' +
        '       weekly-summary serve | stop | status [--json]\n' +
        '       weekly-summary view [--fixture NAME]\n' +
        '       weekly-summary request METHOD PATH\n' +
        '       weekly-summary source --json\n');
    process.exit(2);
}

async function main() {
    const [verb, ...args] = process.argv.slice(2);
    switch (verb) {
        case 'render': return cmdRender(args);
        case 'serve': return cmdServe(args);
        case '__serve': return cmdServeChild();
        case 'stop': return cmdStop(args);
        case 'status': return cmdStatus(args);
        case 'view': return cmdView(args);
        case 'request': return cmdRequest(args);
        case 'source': return cmdSource(args);
        default: return usage();
    }
}

main().then((code) => {
    if (code !== null) process.exitCode = code;
}).catch((err) => {
    if (err instanceof Failure) {
        process.stderr.write(`error: ${err.message}\n`);
    } else {
        process.stderr.write(`error: ${err && err.message ? err.message : err}\n`);
    }
    process.exitCode = 1;
});
