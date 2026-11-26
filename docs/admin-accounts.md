# Admin Accounts

ClassGo has two admin tiers: **admin** and **super-admin**. Both log in through `/admin/login` using **OS credentials** (PAM on Linux, `dscl` on macOS, `LogonUserW` on Windows) — there is no separate admin password store. Account assignment lives in `~/.classgo/config.json`.

## First-run bootstrap

On the very first start, ClassGo creates `~/.classgo/` and writes a `config.json` that lists the OS user who launched the process as a super-admin. No manual setup needed for the first account.

The OS user who started the server process is **always** treated as a super-admin, even if they are not listed in `config.json` (see `internal/handlers/app.go`'s `getAdminRole`). This guarantees you can never lock yourself out of the host.

## Logging in

1. Start the server: `./bin/classgo` (or `make start`).
2. Open `http://<host>:8080/admin/login`.
3. Enter your **OS username** and **OS password**.
4. You land on `/admin`.

If login fails, double-check that the username you typed exists as a real OS user on the machine running ClassGo, and that you can `su - <username>` (or otherwise authenticate) at the system level.

## Adding more admins

There is no UI for admin management — accounts are declared in config and read at startup. To add another admin:

1. Make sure the user has an OS account on the host.
2. Edit `~/.classgo/config.json`:

   ```json
   {
     "administrators": [
       {"username": "you",       "role": "superadmin"},
       {"username": "colleague", "role": "admin"},
       {"username": "ops",       "role": "superadmin"}
     ]
   }
   ```

3. Restart ClassGo (`make stop && make start`, or restart your binary).
4. The new admin logs in at `/admin/login` with their OS credentials.

`role` values: `"superadmin"` or `"admin"`. Anything else is treated as no admin role.

## Capability matrix

| Action                                                | admin | super-admin |
| ----------------------------------------------------- | :---: | :---------: |
| View dashboard, data tabs, edit existing records      |  yes  |     yes     |
| Soft-delete records (`Del` button)                    |       |     yes     |
| **Restore** soft-deleted records                      |       |     yes     |
| **Purge** soft-deleted records (per-row or bulk)      |       |     yes     |
| Tracker item delete                                   |       |     yes     |
| Scheduler / job-management tab                        |       |     yes     |

Enforcement points:

- **HTTP middleware**: `RequireAdminAPI` and `RequireSuperAdminAPI` in `internal/handlers/app.go`.
- **Templates**: `{{if .IsSuperAdmin}}` blocks hide UI from regular admins; the JS constant `IS_SUPER_ADMIN` in `templates/admin.html` gates client-side action buttons.

## Notes and pitfalls

- **OS user, not Memos user.** Admin login is *not* the same login system as students/parents/teachers. Those use Memos with bcrypt-hashed passwords in the Memos DB and authenticate at `/login`. Admins use the host OS directly via `/admin/login`.
- **Config is read at startup.** Changes to `administrators` only take effect after a restart.
- **The process owner override is intentional.** If you remove yourself from the `administrators` array but you started the process, you remain super-admin for that run.
- **Backups include the config-driven admin list implicitly** only insofar as `config.json` is in the data directory; the actual permissions are not stored in the SQLite database.
