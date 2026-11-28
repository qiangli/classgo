/**
 * Student weekly summary: the one presentation source (data -> DOM) for the
 * "student-weekly-summary" report.
 *
 * Loaded by templates/reports.html and by the standalone fixture preview in
 * shapeware/reports-weekly-summary/. It only turns a report object into
 * markup: no fetching, no storage, no role logic. Querying, access checks,
 * subscriptions and schedules stay in Go.
 *
 * Usage: ReportsWeeklySummary.render(element, data)
 */
(function (root) {
    'use strict';

    // The cards, in display order: report key, then label.
    var METRICS = [
        ['total_hours', 'Total Hours'],
        ['days_attended', 'Days Attended'],
        ['tasks_completed', 'Tasks Done'],
        ['tasks_total', 'Tasks Total'],
        ['completion_pct', 'Completion %'],
        ['late_count', 'Late'],
        ['streak', 'Streak']
    ];

    // Whole numbers print as they are, other numbers with one decimal.
    function formatValue(v) {
        if (typeof v !== 'number') return v;
        return Number.isInteger(v) ? v : v.toFixed(1);
    }

    function html(data) {
        var out = '';

        if (data.date_range) {
            // The Go builder sends From and To (reports.DateRange has no
            // JSON key names); lowercase from and to are still read when
            // From and To are absent.
            var range = data.date_range;
            var from = range.From !== undefined ? range.From : range.from;
            var to = range.To !== undefined ? range.To : range.to;
            out += '<div class="text-xs text-gray-400 mb-4">' + from +
                (from !== to ? ' to ' + to : '') + '</div>';
        }

        var cards = '';
        for (var i = 0; i < METRICS.length; i++) {
            var v = data[METRICS[i][0]];
            if (v === undefined || v === null) continue;
            cards += '<div class="bg-gray-50 dark:bg-gray-700 rounded-lg p-3 text-center">\n' +
                '                    <div class="text-2xl font-bold text-gray-800 dark:text-gray-100">' + formatValue(v) + '</div>\n' +
                '                    <div class="text-xs text-gray-500 dark:text-gray-400 mt-1">' + METRICS[i][1] + '</div>\n' +
                '                </div>';
        }
        if (cards) {
            out += '<div class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-3 mb-6">' + cards + '</div>';
        }

        if (!out) out = '<div class="text-center text-gray-400 py-8">No data for selected period</div>';
        return out;
    }

    function render(el, data) {
        el.innerHTML = html(data);
    }

    root.ReportsWeeklySummary = {
        type: 'student-weekly-summary',
        html: html,
        render: render
    };
})(typeof window !== 'undefined' ? window : globalThis);
