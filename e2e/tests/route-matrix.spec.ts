import { expect, request, test } from '@playwright/test';
import { mkdirSync, readFileSync, writeFileSync } from 'fs';
import path from 'path';

type App = 'A' | 'B' | 'C' | 'D' | 'E' | 'F' | 'G' | 'H';

// Inventory at the pre-partition revision: main.go (96) and
// scheduler.RegisterRoutes (5). Ownership is from the sprint 733 plan.
const routes: Readonly<Record<string, App>> = {
  '/': 'B',
  '/admin': 'A',
  '/admin/api/login': 'A',
  '/admin/directory': 'F',
  '/admin/export': 'G',
  '/admin/export/csv': 'G',
  '/admin/export/csv/zip': 'G',
  '/admin/export/xlsx': 'G',
  '/admin/login': 'A',
  '/admin/profile': 'F',
  '/admin/schedule': 'E',
  '/api/account/add': 'A',
  '/api/account/list': 'A',
  '/api/account/remove': 'A',
  '/api/account/switch': 'A',
  '/api/admin/pin': 'B',
  '/api/admin/pin/mode': 'B',
  '/api/admin/pin/toggle': 'B',
  '/api/attendees': 'C',
  '/api/attendees/metrics': 'C',
  '/api/checkin': 'B',
  '/api/checkout': 'B',
  '/api/dashboard/all-tasks': 'D',
  '/api/dashboard/assign-library-item': 'D',
  '/api/dashboard/bulk-assign': 'D',
  '/api/dashboard/classes': 'E',
  '/api/dashboard/enroll': 'E',
  '/api/dashboard/my-classes': 'E',
  '/api/dashboard/my-students': 'F',
  '/api/dashboard/my-timeoff': 'E',
  '/api/dashboard/progress': 'D',
  '/api/dashboard/rooms': 'E',
  '/api/dashboard/schedule': 'E',
  '/api/dashboard/schedule/delete': 'E',
  '/api/dashboard/teacher-items': 'D',
  '/api/dashboard/unenroll': 'E',
  '/api/login': 'A',
  '/api/pin/check': 'B',
  '/api/settings': 'A',
  '/api/status': 'B',
  '/api/student/pin/setup': 'B',
  '/api/students/search': 'A',
  '/api/teacher/checkin': 'B',
  '/api/teacher/checkout': 'B',
  '/api/teacher/status': 'B',
  '/api/teachers/search': 'A',
  '/api/tracker/complete': 'D',
  '/api/tracker/due': 'B',
  '/api/tracker/late-signoff': 'B',
  '/api/tracker/respond': 'B',
  '/api/tracker/student-items': 'D',
  '/api/tracker/student-items/delete': 'D',
  '/api/users/search': 'A',
  '/api/v1/admin/progress-summary': 'D',
  '/api/v1/admin/user-tasks': 'D',
  '/api/v1/attendance/edit': 'C',
  '/api/v1/audit/devices': 'B',
  '/api/v1/audit/dismiss': 'B',
  '/api/v1/audit/flags': 'B',
  '/api/v1/data': 'F',
  '/api/v1/directory': 'F',
  '/api/v1/import/execute': 'G',
  '/api/v1/import/upload': 'G',
  '/api/v1/password-reset': 'F',
  '/api/v1/preferences': 'A',
  '/api/v1/purge': 'G',
  '/api/v1/purge/bulk': 'G',
  '/api/v1/purge/preview': 'G',
  '/api/v1/reports/catalog': 'H',
  '/api/v1/reports/data': 'H',
  '/api/v1/reports/subscriptions': 'H',
  '/api/v1/restore': 'G',
  '/api/v1/schedule/conflicts': 'E',
  '/api/v1/schedule/today': 'E',
  '/api/v1/schedule/week': 'E',
  '/api/v1/scheduler/jobs': 'A',
  '/api/v1/scheduler/jobs/': 'A',
  '/api/v1/scheduler/status': 'A',
  '/api/v1/scheduler/ws': 'A',
  '/api/v1/student/pin/require': 'B',
  '/api/v1/student/pin/reset': 'B',
  '/api/v1/student/profile': 'F',
  '/api/v1/timeoff': 'E',
  '/api/v1/timeoff/delete': 'E',
  '/api/v1/timeoff/save': 'E',
  '/api/v1/tracker/field-values': 'D',
  '/api/v1/tracker/items': 'D',
  '/api/v1/tracker/items/delete': 'D',
  '/api/v1/tracker/override': 'D',
  '/api/v1/tracker/responses': 'D',
  '/api/v1/user/profile': 'F',
  '/api/version': 'A',
  '/dashboard': 'A',
  '/home': 'A',
  '/kiosk': 'B',
  '/login': 'A',
  '/logout': 'A',
  '/profile': 'F',
  '/reports': 'H',
  '/static/': 'A',
  '/static/scheduler/': 'A',
};

const goldenPath = path.join(__dirname, '..', 'golden', 'route-matrix.json');
const forwardedPrefix = '/h/e2e/app/lern';

async function probe(baseURL: string, route: string, prefix?: string) {
  // Each probe gets an empty cookie jar, including probes after /logout.
  const client = await request.newContext({
    baseURL,
    extraHTTPHeaders: prefix ? { 'X-Forwarded-Prefix': prefix } : {},
  });
  try {
    const response = await client.get(route, { maxRedirects: 0 });
    const headers = response.headers();
    return {
      status: response.status(),
      location: headers.location ?? null,
      cacheControl: headers['cache-control'] ?? null,
      contentType: headers['content-type'] ?? null,
    };
  } finally {
    await client.dispose();
  }
}

test('anonymous LAN and forwarded-prefix route matrix', async ({ baseURL }) => {
  if (!baseURL) throw new Error('Route matrix requires the Playwright baseURL.');

  const results = [];
  for (const [route, app] of Object.entries(routes)) {
    results.push({
      route,
      app,
      lan: await probe(baseURL, route),
      forwarded: await probe(baseURL, route, forwardedPrefix),
    });
  }

  if (process.env.CLASSGO_UPDATE_ROUTE_MATRIX === '1') {
    mkdirSync(path.dirname(goldenPath), { recursive: true });
    writeFileSync(goldenPath, JSON.stringify(results, null, 2) + '\n');
    return;
  }

  const expected = JSON.parse(readFileSync(goldenPath, 'utf8')) as typeof results;
  expect(results.map(({ route }) => route)).toEqual(expected.map(({ route }) => route));
  for (const [index, result] of results.entries()) {
    expect.soft(result, result.route).toEqual(expected[index]);
  }
});
