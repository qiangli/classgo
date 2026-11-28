// parity: the lift check. It runs the page script of templates/reports.html
// as it was before the lift (git revision BASE) and as it is now in IMPL
// (with the shared module loaded), on the same synthetic report objects, and
// requires the markup put into #report-content to be byte-identical.
//
// The claim it backs is scoped: identical markup for every payload the Go
// builder emits. The samples are the builder's own golden payloads (when IMPL
// has them), builder-shaped objects for the other reports, and this folder's
// fixtures. An object the builder never sends for the student weekly summary
// (say, one with an extra list) is outside the claim: the page before the
// lift drew every key it knew, the module draws its seven cards.
//
// usage: node parity.mjs IMPL BASE
//
// Prints one "same|DIFF <report type> <sample>" line per sample and a total;
// exits 1 on any difference. Reads only; runs `git show` in IMPL.

import fs from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const TEMPLATE = 'templates/reports.html';
const MODULE = 'static/js/reports-weekly-summary.js';
const examples = path.join(path.dirname(path.dirname(fileURLToPath(import.meta.url))), 'examples');

const [impl, base] = process.argv.slice(2);
if (!impl || !base) {
    process.stderr.write('usage: node parity.mjs IMPL BASE\n');
    process.exit(2);
}

// pageScript returns the last inline script of the template with its Go
// template actions removed (the report list is not needed to render).
function pageScript(template) {
    const blocks = [...template.matchAll(/<script>([\s\S]*?)<\/script>/g)];
    if (!blocks.length) throw new Error('no inline script in the template');
    return blocks[blocks.length - 1][1]
        .replace(/\{\{range[\s\S]*?\{\{end\}\}/g, '')
        .replace(/\{\{[\s\S]*?\}\}/g, '');
}

// renderWith runs the page script against a stub page and returns what
// renderReport(type, data) leaves in #report-content.
function renderWith(template, moduleSource, type, dataText) {
    const elements = new Map();
    const element = () => ({
        value: '', innerHTML: '', textContent: '',
        classList: { add() {}, remove() {} },
    });
    const sandbox = {
        document: {
            getElementById(id) {
                if (!elements.has(id)) elements.set(id, element());
                return elements.get(id);
            },
            querySelector: () => element(),
            querySelectorAll: () => [],
        },
        localStorage: { getItem: () => null },
        fetch: async () => ({ ok: false, json: async () => ({}) }),
        showToast() {},
        console: { error() {}, log() {} },
    };
    sandbox.window = sandbox;
    vm.createContext(sandbox);
    if (moduleSource !== null) vm.runInContext(moduleSource, sandbox, { filename: MODULE });
    vm.runInContext(pageScript(template), sandbox, { filename: TEMPLATE });
    sandbox.__type = type;
    sandbox.__json = dataText;
    vm.runInContext('renderReport(__type, JSON.parse(__json))', sandbox);
    return String(sandbox.document.getElementById('report-content').innerHTML);
}

// The builder sends date_range with the keys From and To.
const range = { From: '2026-11-16', To: '2026-11-22' };

// Synthetic samples: the student weekly summary fixtures of this folder, and
// one object per shape the generic renderer handles for the other reports.
const samples = [];
for (const name of fs.readdirSync(examples).filter((f) => f.endsWith('.json')).sort()) {
    const text = fs.readFileSync(path.join(examples, name), 'utf8');
    const value = JSON.parse(text);
    if (value && typeof value === 'object' && !Array.isArray(value)) {
        samples.push(['student-weekly-summary', `examples/${name}`, text]);
    }
}
const others = [
    ['admin-daily-attendance', 'cards and tables', {
        date: '2026-11-18', total_checkins: 12, unique_students: 9, total_checkouts: 10, open_sessions: 2,
        avg_duration_mins: 61.25, fraud_flags: 0,
        records: [
            { student_id: 'S001', student_name: 'Alice Example', device_id: 'kiosk-1', check_in: '15:02', check_out: null, flagged: false, tags: ['math', 'reading'], hours: 1.25 },
            { student_id: 'S002', student_name: 'Bob Example', device_id: 'kiosk-1', check_in: '15:10', check_out: '16:40', flagged: true, tags: [], hours: 1.5 },
        ],
        open_session_list: [{ student_id: 'S001', student_name: 'Alice Example', check_in: '15:02' }],
    }],
    ['admin-weekly-performance', 'comparison and by-day', {
        date_range: range, total_checkins: 40, unique_students: 14, consistent_count: 5, sporadic_count: 3,
        prev_week_compare: { delta_checkins: -4, prev_checkins: 44, delta_unique: 2, prev_unique: 12 },
        by_day: [{ date: '2026-11-16', checkins: 9 }, { date: '2026-11-17', checkins: 8 }],
        no_shows: [{ student_id: 'S003', student_name: 'Cara Example' }],
        new_students: [{ student_id: 'S004', student_name: 'Dev Example', first_seen: '2026-11-17' }],
    }],
    ['admin-monthly-dashboard', 'profile gaps and weekly breakdown', {
        date_range: { From: '2026-11-01', To: '2026-11-30' }, completion_rate: 81.42, avg_score: 3.5, at_risk_count: 2,
        profile_gaps: { missing_grade: 1, missing_parent: 2, missing_dob: 0, parents_no_email: 1, total_students: 14 },
        weekly_breakdown: [{ week: '2026-11-02', checkins: 35, unique: 12 }],
    }],
    ['teacher-weekly-hours', 'hours and classes', {
        date_range: range, teacher_id: 'T001', teacher_name: 'Tess Example', total_hours: 12.5, class_count: 4,
        unique_students: 11, classes: [{ class_id: 'C01', name: 'Math Lab', room_id: 'R1', hours: 6.25, students: 6 }],
    }],
    ['student-monthly-progress', 'category breakdown and trend', {
        date_range: { From: '2026-11-01', To: '2026-11-30' }, student_id: 'S001', student_name: 'Alice Example',
        days_attended: 9, total_hours: 21.75, completion_pct: 72.5, engagement_level: 'Good',
        category_breakdown: [{ category: 'Homework', total: 8, done: 6, completion_pct: 75 }],
        weekly_trend: [{ week: '2026-11-02', completion_pct: 66.66666666666667 }],
        incomplete_items: [{ name: 'Reading log', due_date: '2026-11-20', is_late: true }],
        upcoming_tasks: [{ name: 'Fractions sheet', due_date: '2026-12-01', priority: 'high' }],
    }],
    ['parent-weekly-summary', 'children', {
        date_range: range, parent_id: 'P001',
        children: [
            {
                student_id: 'S001', student_name: 'Alice Example', days_attended: 3, total_hours: 7.5, completion_pct: 66.66666666666667,
                engagement_level: 'Good',
                daily_detail: [{ date: '2026-11-16', check_in: '15:02', check_out: '16:32', duration: '1h 30m' }, { date: '2026-11-18', check_in: '15:05', check_out: '', duration: '' }],
                incomplete_items: [{ name: 'Reading log', is_late: true }, { name: 'Fractions sheet', is_late: false }],
            },
            { student_id: 'S002', student_name: 'Bob Example', days_attended: 0, total_hours: 0, completion_pct: 0, engagement_level: 'Needs Attention', daily_detail: [], incomplete_items: [] },
        ],
    }],
    ['admin-audit-weekly', 'flags', {
        date_range: range, total_flags: 2, fraud_flag_count: 2,
        flagged_events: [{ student_id: 'S002', device_id: 'kiosk-2', reason: 'duplicate device', time: '2026-11-17 15:10' }],
        repeat_offenders: [{ student_id: 'S002', count: 2 }],
    }],
    ['teacher-biweekly-summary', 'empty period', { date_range: range, students: [] }],
    ['admin-daily-attendance', 'no data', {}],
];
for (const [type, label, value] of others) samples.push([type, label, JSON.stringify(value)]);

// The builder's golden payloads, one per report type, when IMPL carries them.
const GOLDEN = 'internal/reports/testdata';
const goldenDir = path.join(impl, GOLDEN);
if (fs.existsSync(goldenDir)) {
    for (const name of fs.readdirSync(goldenDir).filter((f) => f.endsWith('.golden.json')).sort()) {
        const type = name.slice(0, -'.golden.json'.length);
        if (type === 'catalog') continue;
        samples.push([type, `builder golden ${GOLDEN}/${name}`, fs.readFileSync(path.join(goldenDir, name), 'utf8')]);
    }
}

const before = execFileSync('git', ['-C', impl, 'show', `${base}:${TEMPLATE}`], { encoding: 'utf8', maxBuffer: 16 * 1024 * 1024 });
const after = fs.readFileSync(path.join(impl, TEMPLATE), 'utf8');
const moduleSource = fs.readFileSync(path.join(impl, MODULE), 'utf8');

let diffs = 0;
for (const [type, label, dataText] of samples) {
    const a = renderWith(before, null, type, dataText);
    const b = renderWith(after, moduleSource, type, dataText);
    const same = a === b && a !== '';
    if (!same) diffs++;
    process.stdout.write(`${same ? 'same' : 'DIFF'} ${type} ${label}\n`);
}
process.stdout.write(`parity: ${samples.length - diffs}/${samples.length} identical to ${base.slice(0, 12)}\n`);
process.exit(diffs ? 1 : 0);
