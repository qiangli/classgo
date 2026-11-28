// parity: the lift check. It runs the page script of templates/reports.html
// as it was before the lift (git revision BASE) and as it is now in IMPL
// (with the shared module loaded), on the same synthetic report objects.
//
// The markup put into #report-content must be byte-identical, except the
// leading date line <div class="text-xs text-gray-400 mb-4">...</div>, whose
// text the owner-approved fix of KI-3 (sprint 741, B3) changed on purpose:
// before the fix it read `undefined` for every builder payload. So the
// leading date line is stripped on both sides and the rest compared byte for
// byte; then the date text of the current page is checked on its own. For a
// payload carrying date_range it must read From, or From to To when they
// differ (the lowercase from/to when From/To are absent, rule 2 of the
// contract). A renderer that draws no date line on either side (the parent
// reports' renderer resets the markup; whether they should show one is an
// open owner question) is compared as a whole. For a payload without
// date_range, the date line (or its absence) must be the same on both sides.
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
// Prints one "same|DIFF|FAIL <report type> <sample>" line per sample and a
// total: DIFF is markup other than the date line that differs, FAIL a date
// line that does not show the payload's dates. Exits 1 on any DIFF or FAIL.
// Reads only; runs `git show` in IMPL.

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

// splitDate removes the leading date line, when there is one, and returns
// its text and the rest of the markup.
const DATE_OPEN = '<div class="text-xs text-gray-400 mb-4">';
function splitDate(markup) {
    if (!markup.startsWith(DATE_OPEN)) return { date: null, rest: markup };
    const end = markup.indexOf('</div>', DATE_OPEN.length);
    if (end < 0) return { date: null, rest: markup };
    return { date: markup.slice(DATE_OPEN.length, end), rest: markup.slice(end + '</div>'.length) };
}

// expectedDate is the date text a payload carrying date_range must show.
function expectedDate(range) {
    const from = range.From !== undefined ? range.From : range.from;
    const to = range.To !== undefined ? range.To : range.to;
    return `${from}${from !== to ? ' to ' + to : ''}`;
}

let diffs = 0;
let fails = 0;
for (const [type, label, dataText] of samples) {
    const a = renderWith(before, null, type, dataText);
    const b = renderWith(after, moduleSource, type, dataText);
    const sa = splitDate(a);
    const sb = splitDate(b);
    const data = JSON.parse(dataText);
    let status = 'same';
    if (a === '' || b === '' || sa.rest !== sb.rest) {
        status = 'DIFF';
    } else if (data && data.date_range && !(sa.date === null && sb.date === null)) {
        if (sb.date !== expectedDate(data.date_range)) status = 'FAIL';
    } else if (sa.date !== sb.date) {
        status = 'FAIL';
    }
    if (status === 'DIFF') diffs++;
    if (status === 'FAIL') fails++;
    process.stdout.write(`${status} ${type} ${label}\n`);
}
const ok = samples.length - diffs - fails;
process.stdout.write(`parity: ${ok}/${samples.length} identical to ${base.slice(0, 12)} apart from the date line, which shows the payload's dates (${diffs} DIFF, ${fails} FAIL)\n`);
process.exit(diffs || fails ? 1 : 0);
