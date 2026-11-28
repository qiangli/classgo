# ClassGo feature apps

ClassGo runs eight feature apps in one Go deployment. Each app owns its route registrations and the corresponding templates or sections of the shared admin and dashboard frames.

## The partition (101 routes)

| # | App | Routes | Templates and sections | Reach |
|---|---|---|---|---|
| A | **Shell** (shared platform) | `/home`, `/login`, `/logout`, `/api/login`, `/api/account/{list,switch,remove,add}`, `/api/users/search`, `/api/students/search`, `/api/teachers/search`, `/api/settings`, `/api/v1/preferences`, `/api/version`, `/admin`, `/admin/login`, `/admin/api/login`, `/dashboard` (frame), `/static/`, scheduler monitor `/api/v1/scheduler/{jobs,jobs/,status,ws}` + `/static/scheduler/` — **24** | `home.html`, `account_switcher.html`, `admin_login.html`, the `admin.html` and `dashboard.html` frames, admin `scheduler` section | LAN + cloud |
| B | **Check-in** (students + staff) | `/`, `/kiosk`, `/api/checkin`, `/api/checkout`, `/api/status`, `/api/teacher/{checkin,checkout,status}`, `/api/pin/check`, `/api/student/pin/setup`, `/api/tracker/{due,respond,late-signoff}`, `/api/admin/pin`, `/api/admin/pin/{toggle,mode}`, `/api/v1/student/pin/{reset,require}`, `/api/v1/audit/{flags,devices,dismiss}` — **21** | `entry.html`, `kiosk.html`, admin `checkin` and `audit` sections | Physical surfaces LAN-only |
| C | **Attendance records** | `/api/attendees`, `/api/attendees/metrics`, `/api/v1/attendance/edit` — **3** | admin `attendance` section | Admin, LAN + cloud |
| D | **Tasks** (tracker) | `/api/tracker/student-items`, `/api/tracker/student-items/delete`, `/api/tracker/complete`, `/api/dashboard/{all-tasks,teacher-items,progress,bulk-assign,assign-library-item}`, `/api/v1/tracker/{items,items/delete,field-values,responses,override}`, `/api/v1/admin/{user-tasks,progress-summary}` — **15** | dashboard `tasks`, `my-items` and `progress`, plus admin `progress` | LAN + cloud |
| E | **Classes & Schedule** (incl. staff time off) | `/admin/schedule`, `/api/v1/schedule/{today,week,conflicts}`, `/api/dashboard/{my-classes,classes,enroll,unenroll,schedule,schedule/delete,rooms,my-timeoff}`, `/api/v1/timeoff`, `/api/v1/timeoff/{save,delete}` — **15** | dashboard `classes`, plus admin `schedule` and `staff` | LAN + cloud |
| F | **People & Profiles** (roster) | `/profile`, `/api/v1/user/profile`, `/admin/directory`, `/admin/profile`, `/api/v1/directory`, `/api/v1/student/profile`, `/api/v1/data`, `/api/v1/password-reset`, `/api/dashboard/my-students` — **9** | `profile.html`, `profile_standalone.html`, dashboard `students` and admin `data` | LAN + cloud |
| G | **Data management** | `/admin/export`, `/admin/export/{xlsx,csv,csv/zip}`, `/api/v1/import/{upload,execute}`, `/api/v1/restore`, `/api/v1/purge`, `/api/v1/purge/{bulk,preview}` — **10** | admin `import` section | Restore and purge are superadmin-only (`RequireSuperAdminAPI`). The Outpost SSO superadmin rule bars cloud access. |
| H | **Reports** | `/reports`, `/api/v1/reports/{catalog,data,subscriptions}` — **4** | `reports.html` | LAN + cloud |

Shell also owns shared sessions, Outpost SSO, and the `NoCache` and `RequireLAN` middleware. Data management owns the file watcher and `--rebuild-db`.

## Features by user

Check-in and Attendance records each serve multiple user types. Available features depend on the user type.

**B — Check-in**

| User | Features |
|---|---|
| Student | Self check-in and checkout on the mobile page or kiosk, with status lookup, center or personal PIN entry, and first-time personal PIN setup. Students answer due sign-off tasks at checkout. Responses and checkout commit together. |
| Staff (teacher) | Check-in/out and status on the same pages, through the teacher endpoints. No PIN, and no task sign-off gate at checkout. Can record a late sign-off for a student. |
| Admin | Runs the front-desk kiosk, configures the center PIN and PIN enforcement, and resets or requires a student's personal PIN. Reviews and dismisses device and audit flags and can record late sign-offs. |
| Parent | None. |

**C — Attendance records**

| User | Features |
|---|---|
| Admin | Lists attendees and attendance metrics. Corrects student and staff attendance records, with the editor recorded. |
| Student, staff, parent | None in this app. Their own attendance appears through Reports (H). |

## In-process links

1. **Checkout sign-off, B → D.** The Check-in route calls the tracker store directly. Task responses and checkout commit in one transaction.
2. **Profile save auto-assigns tasks, F → D.** Saving through the user profile path calls task auto-assignment directly. The admin profile path saves profile changes only.
3. **One scheduler, owned by A.** It runs G's daily backup and export jobs and H's scheduled report jobs. The Shell mounts the monitor routes after gocron starts.
4. **Shared frames.** Shell owns navigation and the shared layout in `admin.html` and `dashboard.html`. The partition table gives ownership of the feature sections within those templates.
5. **One SQLite database, one session store, one binary.**

## Route registration files

| App | Registration file |
|---|---|
| A | [`routes_shell.go`](../internal/handlers/routes_shell.go) |
| B | [`routes_checkin.go`](../internal/handlers/routes_checkin.go) |
| C | [`routes_attendance.go`](../internal/handlers/routes_attendance.go) |
| D | [`routes_tasks.go`](../internal/handlers/routes_tasks.go) |
| E | [`routes_schedule.go`](../internal/handlers/routes_schedule.go) |
| F | [`routes_people.go`](../internal/handlers/routes_people.go) |
| G | [`routes_data.go`](../internal/handlers/routes_data.go) |
| H | [`routes_reports.go`](../internal/handlers/routes_reports.go) |

The [route golden](../e2e/golden/route-matrix.json) lists each literal registered path, its owning app, and its anonymous GET response headers and status for LAN and forwarded-prefix requests.
