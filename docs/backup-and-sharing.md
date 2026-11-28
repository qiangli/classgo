To fulfill your requirements for a local-first, **[ClassGo](https://github.com/qiangli/classgo)**-based system with a "hassle-free" cloud layer, here is the summarized architecture and execution plan.

---

## 1. Core Architecture
The app functions as a **Local-First hybrid**. Your Go backend manages the business logic and the filesystem, while Google Drive acts as a **passive mirror** for data safety and external "read-only" views.

* **Primary Database:** [modernc.org/sqlite](https://modernc.org/sqlite) (Pure Go) used for high-speed indexing.
* **Source of Truth:** A local `./data` folder containing human-readable JSON files.
* **User Interface:** [Memos](https://usememos.com/docs/configuration/storage) (configured for Local Filesystem storage) handles the teacher/student timeline and progress notes.

---

## 2. Google Drive Backup & Sharing Logic
To maintain a "hassle-free" experience, the app uses [OAuth 2.0](https://developers.google.com/identity/protocols/oauth2) to connect to the Admin's account.

### **The "One-Way Mirror" Strategy**
* **Automated Sync:** The Go backend watches for local file changes. When a student signs out or a teacher saves a note, the file is pushed to Google Drive in the background.
* **Disaster Recovery:** Drive is only used to **Restore** data if the local laptop's filesystem is corrupted or lost.

### **Automated View Sharing**
The app uses the [Google Drive Permissions API](https://developers.google.com/drive/api/v3/reference/permissions) to automate different "Views" without manual admin intervention:

| Audience | Access Method | What They See |
| :--- | :--- | :--- |
| **Admin** | **Root Folder Access** | All raw data, billing, and system configs. |
| **Tutors** | **Shared Sub-folder** | Daily attendance logs and schedules. |
| **Parents** | **Individual Folder** | Specific progress reports (PDFs) and their child's attendance history. |

---

## 3. Security & Safety Guardrails
To prevent "accidental sharing" with the wrong person, the app implements programmatic controls:

* **Programmatic Provisioning:** Only the Go app can create or share folders. This removes human error from the Google Drive UI.
* **Permission Scoping:** The app uses the `drive.appdata` scope (hidden storage) or specific `reader` roles for parents to ensure they cannot delete or modify records.
* **Visibility Toggles:** Only memos tagged `#public` or `#parent` in the [Memos UI](https://usememos.com/docs/configuration/storage) are exported to the shared Google Drive folders.

---

## 4. MVP Feature Summary
1.  **Kiosk Mode:** Tablet-optimized student sign-in/out (based on **[ClassGo](https://github.com/qiangli/classgo)**).
2.  **Profile Management:** Admin-only CRUD for staff, teachers, and student/parent links.
3.  **Conflict-Free Scheduling:** Room and tutor availability tracking on the filesystem.
4.  **Credit Tracking:** Automatic deduction of prepaid hours upon student sign-out.
5.  **Cloud-Mirror:** Zero-config background backup to the Admin's Google Drive.

---

## 5. Implementation Roadmap
* **Step 1:** Expand the `classgo` JSON schema to include `parent_email` and `credits`.
* **Step 2:** Integrate the [Google Drive API](https://developers.google.com/workspace/drive/api/guides/manage-sharing) permissions module.
* **Step 3:** Set up a [Memos](https://usememos.com/docs/configuration/storage) instance with local storage pointing to your Go data directory.
* **Step 4:** Build the "Export to PDF/CSV" routine that places clean reports into the shared Drive folders.

This plan delivers a professional, cloud-synced experience for users while keeping the technical complexity hidden and the data 100% under the tutoring center's control.


---

## ClassGo backups (current behaviour)

ClassGo writes a CSV-in-ZIP backup of `classgo.db` every day at 10:00 PM and
on shutdown, as `backup-YYYY-MM-DD_HHMMSS.zip` in the backup directory
(`--backup-dir`, default `<data-dir>/backups`).

* **Permissions.** Backups contain every table, including the `users` table,
  so they are written owner-only: the backup directory is `0700` and each
  backup file is `0600`. An existing backup directory that is open to group
  or other users is narrowed to `0700` on the next backup, with one log line,
  and older backup files in it are set to `0600`. If the backup directory is
  a symlink or is owned by another user, ClassGo treats it as shared: it
  leaves its permissions alone and logs one warning that backups there may
  be readable by others.
* **Database, data folder and config.json.** `classgo.db` holds the
  `users` table and `config.json` may hold the outpost SSO secret, so other
  accounts are kept out of them. What ClassGo creates is owner-only: a new
  database is `0600` (SQLite gives its `-journal`, `-wal` and `-shm` files
  the same mode), new folders are `0700`, and `config.json` is written
  `0600` whenever ClassGo writes it. For what already exists, ClassGo
  removes only world access at startup, before the database is opened, and
  keeps group access: an operator who shares the data folder or the
  database with a group on purpose keeps that sharing, including a
  folder's setgid bit. This covers the database's folder, the data folder
  (`--data-dir`) and `~/.classgo` (when it holds the loaded `config.json`),
  the database and its side files, and the loaded `config.json`. The
  working directory, and any folder that contains it, is never changed, even
  when `--db` is a relative path, and in-memory or `file:` database paths
  are skipped. Upgraded installs
  see one log line, `Removed other users' access: ...`, on the first start
  that changes anything, and none afterwards. Spreadsheet files are left as
  they are. A folder that is a symlink or is owned by another user is
  treated as shared: it and the files in it are left alone, with one
  warning per start.
* **Manifest.** Every backup ClassGo writes is recorded in
  `backup-manifest.json` (file name, size, SHA-256, time), kept next to
  `classgo.db` with mode `0600`. Each update re-reads the manifest just
  before replacing it and merges records by file name. There is no
  cross-process lock: two ClassGo processes sharing one database location
  (not a supported setup) can still race, and one record can be lost; that
  backup is then only restorable by hand.
* **Automatic restore.** When ClassGo starts with an empty `attendance`
  table, it restores empty tables from the newest backup whose SHA-256
  matches its manifest record. Any `backup-*.zip` that is not recorded, or
  whose contents changed, is skipped with a log line and is never restored
  automatically. Installs upgraded from an earlier version have no manifest
  yet, so their existing backups are skipped until the operator restores one
  deliberately, as below. New backups are recorded from the first run.

### Known limits

* **Windows permissions.** ClassGo does not inspect or tighten Windows ACLs;
  the Unix-style `0700`/`0600` modes do not apply there. Set the ACLs of
  the backup folder and of the folders holding `classgo.db`, the manifest
  and `config.json` so only the account ClassGo runs as, such as its
  service account, can read them.
* **Permission changes that are not made.** ClassGo changes a mode
  through the open file, so an owned file or folder whose mode prevents a
  read-only open (for example a `0222` file) is left unchanged. At startup
  a folder in that state is reported with a log line; a file is skipped
  without one. On Linux, when the owning account is not a member of the
  file's or folder's group and has no extra privileges, the kernel may
  clear the setgid bit when ClassGo removes world access; set the group
  so the ClassGo account is a member to keep it. A device node or FIFO put
  in place of the database or a backup file after ClassGo checks it is
  opened (without waiting) before its type is checked through the open
  file; it is then left unchanged.
* **Large backups.** Automatic restore reads at most 512 MiB. A valid
  backup larger than 512 MiB is skipped with a log line and must be
  restored manually, as below.
* **Two processes, one manifest.** The manifest has no cross-process lock.
  Two ClassGo processes sharing one database location (not a supported
  setup) can still race when recording backups, and one record can be lost;
  that backup then needs a manual restore.

### Restoring a backup manually

There is no restore button or CLI flag; restoring is an operator action.

1. Stop ClassGo.
2. Copy the backup ZIP to a private working folder and unzip it. Review its
   contents before using it, in particular `classgo/users.csv` (login
   accounts and password hashes): only restore a backup you know ClassGo
   wrote for this install.
3. Make a copy of the current `classgo.db`.
4. Either:
   * **Let ClassGo restore it.** Add an entry for the file to
     `backup-manifest.json` next to `classgo.db` (create it with
     `{"version": 1, "backups": []}` if missing), using its file name, its
     size in bytes, and its SHA-256 (`shasum -a 256 <file>` or
     `sha256sum <file>`). Keep the file `0600`. Start ClassGo with an empty
     `attendance` table; it restores tables that are empty and logs
     `Restored N tables from <file>`.
   * **Or import tables yourself** with the `sqlite3` shell, one CSV per
     table, into tables you have emptied:
     `sqlite3 classgo.db ".import --csv --skip 1 classgo/rooms.csv rooms"`.
     The CSV columns follow the table's column order at backup time.
5. Start ClassGo and check the data.
