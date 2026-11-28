package database

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"

	"classgo/internal/fsperm"

	_ "modernc.org/sqlite"
)

// IsFileDB reports whether path names an on-disk database file, as opposed
// to "", ":memory:" or a "file:" URI.
func IsFileDB(path string) bool {
	return path != "" && path != ":memory:" && !strings.HasPrefix(path, "file:")
}

// OpenDB opens the SQLite database at path. A database file that does not
// exist yet is first created empty with mode 0600, so the database is
// created owner-only whatever the umask. SQLite gives the -journal, -wal
// and -shm files it creates the same mode as the database file, so they
// are owner-only too. In-memory databases and "file:" URIs are passed
// through unchanged.
func OpenDB(path string) (*sql.DB, error) {
	if IsFileDB(path) {
		// Best effort: if this fails (e.g. a missing directory), the open
		// below reports the real error.
		_ = fsperm.CreatePrivateFile(path)
	}
	return sql.Open("sqlite", path)
}

func MigrateDB(db *sql.DB) error {
	// Migrate old column names if they exist
	migrateColumns(db)

	// Rename item_type 'adhoc' -> 'personal' and recreate table constraint
	if err := migrateTrackerItemType(db); err != nil {
		return err
	}
	// Add new columns to existing tables
	addMissingColumns(db)
	// Recreate user_preferences with user_type in primary key
	migrateUserPreferences(db)

	schema := `
	CREATE TABLE IF NOT EXISTS attendance (
		id           INTEGER PRIMARY KEY AUTOINCREMENT,
		student_id   TEXT NOT NULL DEFAULT '',
		student_name TEXT NOT NULL,
		device_type  TEXT NOT NULL CHECK(device_type IN ('mobile','kiosk')),
		check_in_time DATETIME DEFAULT (datetime('now','localtime')),
		check_out_time DATETIME
	);
	CREATE INDEX IF NOT EXISTS idx_attendance_date ON attendance(date(check_in_time));

	CREATE TABLE IF NOT EXISTS teacher_attendance (
		id             INTEGER PRIMARY KEY AUTOINCREMENT,
		teacher_id     TEXT NOT NULL DEFAULT '',
		teacher_name   TEXT NOT NULL,
		device_type    TEXT NOT NULL CHECK(device_type IN ('mobile','kiosk')),
		check_in_time  DATETIME DEFAULT (datetime('now','localtime')),
		check_out_time DATETIME
	);
	CREATE INDEX IF NOT EXISTS idx_teacher_attendance_date ON teacher_attendance(date(check_in_time));

	CREATE TABLE IF NOT EXISTS attendance_edits (
		id                    INTEGER PRIMARY KEY AUTOINCREMENT,
		attendance_id         INTEGER NOT NULL,
		user_type             TEXT NOT NULL CHECK(user_type IN ('student','teacher')),
		old_check_in_time     DATETIME,
		new_check_in_time     DATETIME,
		old_check_out_time    DATETIME,
		new_check_out_time    DATETIME,
		reason                TEXT NOT NULL,
		edited_by             TEXT NOT NULL,
		edited_at             DATETIME DEFAULT (datetime('now','localtime'))
	);
	CREATE INDEX IF NOT EXISTS idx_attendance_edits_row ON attendance_edits(attendance_id, user_type);

	CREATE TABLE IF NOT EXISTS students (
		id               TEXT PRIMARY KEY,
		first_name       TEXT NOT NULL,
		last_name        TEXT NOT NULL,
		grade            TEXT,
		school           TEXT,
		parent_id        TEXT,
		email            TEXT,
		phone            TEXT,
		address          TEXT,
		notes            TEXT,
		dob              TEXT,
		birthplace       TEXT,
		years_in_us      TEXT,
		first_language   TEXT,
		previous_schools TEXT,
		courses_outside  TEXT,
		english_name     TEXT,
		package          TEXT,
		major            TEXT,
		enroll_term      TEXT,
		graduation       TEXT,
		profile_status   TEXT NOT NULL DEFAULT '',
		active           INTEGER NOT NULL DEFAULT 1,
		deleted          INTEGER NOT NULL DEFAULT 0,
		deleted_at       DATETIME,
		deleted_by       TEXT,
		row_hash         TEXT,
		pin_hash           TEXT,
		require_pin        INTEGER NOT NULL DEFAULT 0,
		personal_pin       TEXT,
		pin_generated_date TEXT
	);

	CREATE TABLE IF NOT EXISTS parents (
		id         TEXT PRIMARY KEY,
		first_name TEXT NOT NULL,
		last_name  TEXT NOT NULL,
		email      TEXT,
		phone      TEXT,
		email2     TEXT,
		phone2     TEXT,
		address    TEXT,
		notes      TEXT,
		deleted    INTEGER NOT NULL DEFAULT 0,
		deleted_at DATETIME,
		deleted_by TEXT,
		row_hash   TEXT
	);

	CREATE TABLE IF NOT EXISTS teachers (
		id         TEXT PRIMARY KEY,
		first_name TEXT NOT NULL,
		last_name  TEXT NOT NULL,
		email      TEXT,
		phone      TEXT,
		address    TEXT,
		subjects   TEXT,
		active     INTEGER NOT NULL DEFAULT 1,
		deleted    INTEGER NOT NULL DEFAULT 0,
		deleted_at DATETIME,
		deleted_by TEXT,
		row_hash   TEXT
	);

	CREATE TABLE IF NOT EXISTS rooms (
		id       TEXT PRIMARY KEY,
		name     TEXT NOT NULL,
		capacity INTEGER,
		notes    TEXT,
		deleted    INTEGER NOT NULL DEFAULT 0,
		deleted_at DATETIME,
		deleted_by TEXT,
		row_hash   TEXT
	);

	CREATE TABLE IF NOT EXISTS schedules (
		id              TEXT PRIMARY KEY,
		day_of_week     TEXT NOT NULL,
		start_time      TEXT NOT NULL,
		end_time        TEXT NOT NULL,
		teacher_id      TEXT,
		room_id         TEXT,
		subject         TEXT,
		student_ids     TEXT,
		effective_from  TEXT,
		effective_until TEXT,
		type            TEXT NOT NULL DEFAULT 'class',
		deleted         INTEGER NOT NULL DEFAULT 0,
		deleted_at      DATETIME,
		deleted_by      TEXT,
		row_hash        TEXT
	);
	CREATE INDEX IF NOT EXISTS idx_schedules_day ON schedules(day_of_week);
	CREATE INDEX IF NOT EXISTS idx_schedules_room ON schedules(room_id);
	CREATE INDEX IF NOT EXISTS idx_schedules_teacher ON schedules(teacher_id);

	CREATE TABLE IF NOT EXISTS attendance_meta (
		attendance_id INTEGER PRIMARY KEY,
		student_id    TEXT,
		schedule_id   TEXT
	);

	CREATE TABLE IF NOT EXISTS import_log (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		filename    TEXT NOT NULL,
		file_hash   TEXT NOT NULL,
		imported_at DATETIME DEFAULT (datetime('now','localtime')),
		row_count   INTEGER
	);

	CREATE TABLE IF NOT EXISTS tracker_items (
		id              INTEGER PRIMARY KEY AUTOINCREMENT,
		name            TEXT NOT NULL,
		notes           TEXT,
		start_date      TEXT,
		end_date        TEXT,
		priority        TEXT NOT NULL DEFAULT 'medium',
		recurrence      TEXT NOT NULL DEFAULT 'daily',
		category        TEXT,
		created_by      TEXT NOT NULL DEFAULT 'admin',
		requires_signoff INTEGER NOT NULL DEFAULT 1,
		active          INTEGER NOT NULL DEFAULT 1,
		deleted         INTEGER NOT NULL DEFAULT 0,
		created_at      DATETIME DEFAULT (datetime('now','localtime')),
		updated_at      DATETIME DEFAULT (datetime('now','localtime'))
	);

	CREATE TABLE IF NOT EXISTS student_tracker_items (
		id           INTEGER PRIMARY KEY AUTOINCREMENT,
		student_id   TEXT NOT NULL,
		name         TEXT NOT NULL,
		notes        TEXT,
		start_date   TEXT,
		end_date     TEXT,
		priority     TEXT NOT NULL DEFAULT 'medium',
		recurrence   TEXT NOT NULL DEFAULT 'none',
		category     TEXT,
		created_by   TEXT,
		owner_type   TEXT NOT NULL DEFAULT 'admin',
		completed        INTEGER NOT NULL DEFAULT 0,
		completed_at     TEXT,
		completed_by     TEXT,
		requires_signoff INTEGER NOT NULL DEFAULT 1,
		active           INTEGER NOT NULL DEFAULT 1,
		deleted      INTEGER NOT NULL DEFAULT 0,
		created_at   DATETIME DEFAULT (datetime('now','localtime')),
		updated_at   DATETIME DEFAULT (datetime('now','localtime'))
	);
	CREATE INDEX IF NOT EXISTS idx_sti_student ON student_tracker_items(student_id);
	CREATE INDEX IF NOT EXISTS idx_sti_created_by ON student_tracker_items(created_by);

	CREATE TABLE IF NOT EXISTS task_items (
		id              INTEGER PRIMARY KEY AUTOINCREMENT,
		scope           INTEGER NOT NULL DEFAULT 1 CHECK(scope IN (1, 2, 3)),
		schedule_id     TEXT,
		student_id      TEXT,
		type            TEXT NOT NULL DEFAULT 'task',
		name            TEXT NOT NULL,
		notes           TEXT,
		start_date      TEXT,
		end_date        TEXT,
		priority        TEXT NOT NULL DEFAULT 'medium',
		recurrence      TEXT NOT NULL DEFAULT 'daily',
		category        TEXT,
		criteria        TEXT,
		group_id        TEXT,
		group_order     INTEGER,
		created_by      TEXT NOT NULL DEFAULT 'admin',
		owner_type      TEXT NOT NULL DEFAULT 'admin',
		completed       INTEGER NOT NULL DEFAULT 0,
		completed_at    TEXT,
		completed_by    TEXT,
		active          INTEGER NOT NULL DEFAULT 1,
		deleted         INTEGER NOT NULL DEFAULT 0,
		deleted_at      DATETIME,
		deleted_by      TEXT,
		created_at      DATETIME DEFAULT (datetime('now','localtime')),
		updated_at      DATETIME DEFAULT (datetime('now','localtime')),
		legacy_table    TEXT,
		legacy_id       INTEGER
	);
	CREATE INDEX IF NOT EXISTS idx_task_items_scope ON task_items(scope);
	CREATE INDEX IF NOT EXISTS idx_task_items_student ON task_items(student_id) WHERE student_id IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_task_items_schedule ON task_items(schedule_id) WHERE schedule_id IS NOT NULL;
	CREATE INDEX IF NOT EXISTS idx_task_items_created_by ON task_items(created_by);
	CREATE INDEX IF NOT EXISTS idx_task_items_group ON task_items(group_id) WHERE group_id IS NOT NULL;

	CREATE TABLE IF NOT EXISTS task_groups (
		id             TEXT PRIMARY KEY,
		name           TEXT NOT NULL,
		min_required   INTEGER,
		enforce_order  INTEGER NOT NULL DEFAULT 0
	);

	CREATE TABLE IF NOT EXISTS tracker_responses (
		id            INTEGER PRIMARY KEY AUTOINCREMENT,
		student_id    TEXT NOT NULL,
		student_name  TEXT NOT NULL,
		item_type     TEXT NOT NULL CHECK(item_type IN ('global','personal')),
		item_id       INTEGER NOT NULL,
		item_name     TEXT NOT NULL,
		status        TEXT NOT NULL CHECK(status IN ('done','not_done')),
		notes         TEXT,
		response_date DATE NOT NULL DEFAULT (date('now','localtime')),
		attendance_id INTEGER,
		responded_at  DATETIME DEFAULT (datetime('now','localtime')),
		due_date      TEXT,
		is_late       INTEGER NOT NULL DEFAULT 0,
		responded_by  TEXT
	);
	CREATE INDEX IF NOT EXISTS idx_tr_student_date ON tracker_responses(student_id, response_date);
	CREATE INDEX IF NOT EXISTS idx_tr_attendance ON tracker_responses(attendance_id);
	CREATE INDEX IF NOT EXISTS idx_tr_due_date ON tracker_responses(student_id, due_date);

	CREATE TABLE IF NOT EXISTS checkin_audit (
		id            INTEGER PRIMARY KEY AUTOINCREMENT,
		attendance_id INTEGER,
		student_name  TEXT NOT NULL,
		student_id    TEXT,
		device_type   TEXT NOT NULL,
		client_ip     TEXT NOT NULL,
		fingerprint   TEXT,
		device_id     TEXT,
		action        TEXT NOT NULL CHECK(action IN ('checkin','checkout')),
		created_at    DATETIME DEFAULT (datetime('now','localtime')),
		flagged       INTEGER NOT NULL DEFAULT 0,
		flag_reason   TEXT
	);
	CREATE INDEX IF NOT EXISTS idx_audit_ip_date ON checkin_audit(client_ip, date(created_at));
	CREATE INDEX IF NOT EXISTS idx_audit_flagged ON checkin_audit(flagged) WHERE flagged = 1;
	CREATE INDEX IF NOT EXISTS idx_audit_device ON checkin_audit(client_ip, fingerprint, device_id, date(created_at));

	CREATE TABLE IF NOT EXISTS user_preferences (
		user_id    TEXT NOT NULL,
		user_type  TEXT NOT NULL DEFAULT '',
		pref_key   TEXT NOT NULL,
		pref_value TEXT NOT NULL,
		updated_at DATETIME DEFAULT (datetime('now','localtime')),
		PRIMARY KEY (user_id, user_type, pref_key)
	);

	CREATE TABLE IF NOT EXISTS report_subscriptions (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id     TEXT NOT NULL,
		user_type   TEXT NOT NULL,
		report_type TEXT NOT NULL,
		frequency   TEXT NOT NULL CHECK(frequency IN ('weekly','biweekly','monthly')),
		day_of_week TEXT NOT NULL DEFAULT 'friday',
		channel     TEXT NOT NULL DEFAULT 'email' CHECK(channel IN ('email','text','chat')),
		active      INTEGER NOT NULL DEFAULT 1,
		created_at  DATETIME DEFAULT (datetime('now','localtime')),
		updated_at  DATETIME DEFAULT (datetime('now','localtime'))
	);
	CREATE INDEX IF NOT EXISTS idx_report_sub_user ON report_subscriptions(user_id, user_type);
	CREATE INDEX IF NOT EXISTS idx_report_sub_active ON report_subscriptions(active) WHERE active = 1;

	CREATE TABLE IF NOT EXISTS timeoff (
		id            INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id       TEXT NOT NULL,
		user_type     TEXT NOT NULL DEFAULT '',
		date          TEXT NOT NULL,
		type          TEXT NOT NULL CHECK(type IN ('holiday','sick','personal')),
		schedule_type TEXT NOT NULL DEFAULT '',
		hours         REAL NOT NULL DEFAULT 0,
		notes         TEXT,
		created_by    TEXT,
		created_at    DATETIME DEFAULT (datetime('now','localtime')),
		UNIQUE(user_id, user_type, date, schedule_type)
	);
	CREATE INDEX IF NOT EXISTS idx_timeoff_user ON timeoff(user_id, user_type);
	CREATE INDEX IF NOT EXISTS idx_timeoff_date ON timeoff(date);

	-- Local credential store. Replaces the embedded Memos user table.
	-- Username convention: lowercased entity_id (e.g. "s001", "t042").
	CREATE TABLE IF NOT EXISTS users (
		username       TEXT PRIMARY KEY,
		password_hash  TEXT NOT NULL,
		nickname       TEXT NOT NULL DEFAULT '',
		email          TEXT NOT NULL DEFAULT '',
		created_at     DATETIME DEFAULT (datetime('now','localtime')),
		updated_at     DATETIME DEFAULT (datetime('now','localtime'))
	);
	`
	if _, err := db.Exec(schema); err != nil {
		return err
	}
	// Both legacy copy steps write the marker columns, which addMissingColumns
	// (or the schema) adds. If adding them failed, skip both for this start.
	if ok, err := hasLegacyMarkerColumns(db); err != nil || !ok {
		log.Printf("Legacy tracker item copy skipped this start: task_items has no legacy_table/legacy_id column (adding it failed)")
		return nil
	}
	// Copy legacy tracker items into the unified task_items table. This must run
	// after the schema has created task_items and before SeedSampleData fills it.
	if err := migrateToTaskItems(db); err != nil {
		return err
	}
	// Recover the legacy items of an install that an earlier build upgraded
	// without them (the sample items filled task_items first).
	return recoverLegacyTaskItems(db)
}

// MigrateUsersFromMemos imports credentials from a legacy embedded-Memos sqlite
// store, if one is present and the local users table is still empty. Idempotent
// and non-destructive — the Memos DB is opened read-only and never touched.
// Reads only the columns we care about (username, password_hash, nickname,
// email), so it survives minor Memos schema drift.
//
// REMOVE_IN_FUTURE_RELEASE: once all production deployments have been started
// at least once on the post-migration binary, this function and its call site
// in main.go can be deleted along with any leftover memos_prod.db files.
func MigrateUsersFromMemos(db *sql.DB, memosDBPath string) (int, error) {
	if memosDBPath == "" {
		return 0, nil
	}
	if _, err := os.Stat(memosDBPath); err != nil {
		return 0, nil // no legacy DB → nothing to migrate
	}
	var localCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM users").Scan(&localCount); err != nil {
		return 0, err
	}
	if localCount > 0 {
		return 0, nil // already migrated (or fresh user added) — leave alone
	}

	src, err := sql.Open("sqlite", memosDBPath+"?mode=ro")
	if err != nil {
		return 0, err
	}
	defer src.Close()

	rows, err := src.Query(`SELECT LOWER(username), password_hash,
	         COALESCE(nickname,''), COALESCE(email,'')
	    FROM user WHERE password_hash != ''`)
	if err != nil {
		// Table missing or schema drift — treat as nothing-to-migrate rather than fail boot.
		return 0, nil
	}
	defer rows.Close()

	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`INSERT OR IGNORE INTO users (username, password_hash, nickname, email)
	    VALUES (?, ?, ?, ?)`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	var imported int
	for rows.Next() {
		var u, h, n, e string
		if err := rows.Scan(&u, &h, &n, &e); err != nil {
			return imported, err
		}
		if u == "" || h == "" {
			continue
		}
		res, err := stmt.Exec(u, h, n, e)
		if err != nil {
			return imported, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			imported++
		}
	}
	if err := rows.Err(); err != nil {
		return imported, err
	}
	if err := tx.Commit(); err != nil {
		return imported, err
	}
	return imported, nil
}

// migrateColumns renames sign_in_time/sign_out_time to check_in_time/check_out_time
// in existing databases. Safe to call on databases that already have the new names.
func migrateColumns(db *sql.DB) {
	// Check if old column names exist
	var count int
	err := db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('attendance') WHERE name = 'sign_in_time'").Scan(&count)
	if err != nil || count == 0 {
		return
	}
	db.Exec("ALTER TABLE attendance RENAME COLUMN sign_in_time TO check_in_time")
	db.Exec("ALTER TABLE attendance RENAME COLUMN sign_out_time TO check_out_time")
	db.Exec("DROP INDEX IF EXISTS idx_attendance_date")
}

// migrateTrackerItemType renames item_type 'adhoc' to 'personal' in tracker_responses
// and recreates the table to update the CHECK constraint (rebuildTrackerResponses:
// every column and its data are kept, and all three indexes are recreated). It
// runs in one transaction and returns any error, so a failed copy never drops
// the old table.
func migrateTrackerItemType(db *sql.DB) error {
	// Check if migration is needed (the table may not exist yet on a fresh install)
	var adhocCount int
	db.QueryRow("SELECT COUNT(*) FROM tracker_responses WHERE item_type = 'adhoc'").Scan(&adhocCount)

	// Check the old CHECK constraint by trying to detect the old schema
	var tableSQL string
	db.QueryRow("SELECT sql FROM sqlite_master WHERE type='table' AND name='tracker_responses'").Scan(&tableSQL)
	needsRecreate := strings.Contains(tableSQL, "'adhoc'")

	if adhocCount == 0 && !needsRecreate {
		return nil
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("migrate tracker_responses item_type: %w", err)
	}
	defer tx.Rollback()
	if err := rebuildTrackerResponses(tx, "'global','personal'"); err != nil {
		return fmt.Errorf("migrate tracker_responses item_type: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("migrate tracker_responses item_type: %w", err)
	}
	return nil
}

// rebuildTrackerResponses recreates tracker_responses inside tx with the
// current columns and an item_type CHECK of itemTypes, copying every column
// the old table has (the list comes from PRAGMA table_info; a column the
// current schema does not know is kept as it is). item_type 'adhoc' becomes
// 'personal'. All three tracker_responses indexes are recreated.
func rebuildTrackerResponses(tx *sql.Tx, itemTypes string) error {
	known := map[string]bool{
		"id": true, "student_id": true, "student_name": true, "item_type": true,
		"item_id": true, "item_name": true, "status": true, "notes": true,
		"response_date": true, "attendance_id": true, "responded_at": true,
		"due_date": true, "is_late": true, "responded_by": true,
	}
	rows, err := tx.Query("SELECT name, type FROM pragma_table_info('tracker_responses') ORDER BY cid")
	if err != nil {
		return err
	}
	var cols, exprs, extra []string
	for rows.Next() {
		var name, typ string
		if err := rows.Scan(&name, &typ); err != nil {
			rows.Close()
			return err
		}
		q := `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
		cols = append(cols, q)
		switch name {
		case "item_type":
			exprs = append(exprs, "CASE WHEN item_type = 'adhoc' THEN 'personal' ELSE item_type END")
		case "is_late":
			exprs = append(exprs, "COALESCE(is_late, 0)")
		default:
			exprs = append(exprs, q)
		}
		if !known[name] {
			extra = append(extra, ",\n\t\t"+q+" "+typ)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if len(cols) == 0 {
		return fmt.Errorf("tracker_responses has no columns")
	}

	stmts := []string{
		"DROP TABLE IF EXISTS tracker_responses_new",
		`CREATE TABLE tracker_responses_new (
		id            INTEGER PRIMARY KEY AUTOINCREMENT,
		student_id    TEXT NOT NULL,
		student_name  TEXT NOT NULL,
		item_type     TEXT NOT NULL CHECK(item_type IN (` + itemTypes + `)),
		item_id       INTEGER NOT NULL,
		item_name     TEXT NOT NULL,
		status        TEXT NOT NULL CHECK(status IN ('done','not_done')),
		notes         TEXT,
		response_date DATE NOT NULL DEFAULT (date('now','localtime')),
		attendance_id INTEGER,
		responded_at  DATETIME DEFAULT (datetime('now','localtime')),
		due_date      TEXT,
		is_late       INTEGER NOT NULL DEFAULT 0,
		responded_by  TEXT` + strings.Join(extra, "") + `
	)`,
		"INSERT INTO tracker_responses_new (" + strings.Join(cols, ", ") + ")\n\t\tSELECT " + strings.Join(exprs, ", ") + " FROM tracker_responses",
		"DROP TABLE tracker_responses",
		"ALTER TABLE tracker_responses_new RENAME TO tracker_responses",
		"CREATE INDEX IF NOT EXISTS idx_tr_student_date ON tracker_responses(student_id, response_date)",
		"CREATE INDEX IF NOT EXISTS idx_tr_attendance ON tracker_responses(attendance_id)",
		"CREATE INDEX IF NOT EXISTS idx_tr_due_date ON tracker_responses(student_id, due_date)",
	}
	for _, stmt := range stmts {
		if _, err := tx.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

// addMissingColumns adds columns that were introduced after initial schema creation.
// ALTER TABLE ADD COLUMN is safe to run on columns that already exist — SQLite returns
// an error which we simply ignore.
func addMissingColumns(db *sql.DB) {
	alters := []string{
		"ALTER TABLE students ADD COLUMN email TEXT",
		"ALTER TABLE students ADD COLUMN phone TEXT",
		"ALTER TABLE students ADD COLUMN address TEXT",
		"ALTER TABLE parents ADD COLUMN address TEXT",
		"ALTER TABLE teachers ADD COLUMN address TEXT",
		"ALTER TABLE students ADD COLUMN deleted INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE parents ADD COLUMN deleted INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE teachers ADD COLUMN deleted INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE rooms ADD COLUMN deleted INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE schedules ADD COLUMN deleted INTEGER NOT NULL DEFAULT 0",
		// Tracker item enhancements
		"ALTER TABLE tracker_items ADD COLUMN start_date TEXT",
		"ALTER TABLE tracker_items ADD COLUMN due_date TEXT",
		"ALTER TABLE tracker_items ADD COLUMN priority TEXT NOT NULL DEFAULT 'medium'",
		"ALTER TABLE tracker_items ADD COLUMN recurrence TEXT NOT NULL DEFAULT 'daily'",
		"ALTER TABLE tracker_items ADD COLUMN category TEXT",
		"ALTER TABLE tracker_items ADD COLUMN created_by TEXT NOT NULL DEFAULT 'admin'",
		"ALTER TABLE tracker_items ADD COLUMN updated_at DATETIME",
		// Student tracker item enhancements
		"ALTER TABLE student_tracker_items ADD COLUMN notes TEXT",
		"ALTER TABLE student_tracker_items ADD COLUMN start_date TEXT",
		"ALTER TABLE student_tracker_items ADD COLUMN due_date TEXT",
		"ALTER TABLE student_tracker_items ADD COLUMN priority TEXT NOT NULL DEFAULT 'medium'",
		"ALTER TABLE student_tracker_items ADD COLUMN recurrence TEXT NOT NULL DEFAULT 'none'",
		"ALTER TABLE student_tracker_items ADD COLUMN category TEXT",
		"ALTER TABLE student_tracker_items ADD COLUMN owner_type TEXT NOT NULL DEFAULT 'admin'",
		"ALTER TABLE student_tracker_items ADD COLUMN completed INTEGER NOT NULL DEFAULT 0",
		"ALTER TABLE student_tracker_items ADD COLUMN completed_at TEXT",
		"ALTER TABLE student_tracker_items ADD COLUMN completed_by TEXT",
		"ALTER TABLE student_tracker_items ADD COLUMN updated_at DATETIME",
		// Tracker response enhancements
		"ALTER TABLE tracker_responses ADD COLUMN notes TEXT",
		// Sign-off requirement per task item
		"ALTER TABLE student_tracker_items ADD COLUMN requires_signoff INTEGER NOT NULL DEFAULT 1",
		// Per-student PIN
		"ALTER TABLE students ADD COLUMN pin_hash TEXT",
		"ALTER TABLE students ADD COLUMN require_pin INTEGER NOT NULL DEFAULT 0",
		// Student profile fields
		"ALTER TABLE students ADD COLUMN profile_status TEXT NOT NULL DEFAULT ''",
		"ALTER TABLE students ADD COLUMN dob TEXT",
		"ALTER TABLE students ADD COLUMN birthplace TEXT",
		"ALTER TABLE students ADD COLUMN years_in_us TEXT",
		"ALTER TABLE students ADD COLUMN first_language TEXT",
		"ALTER TABLE students ADD COLUMN previous_schools TEXT",
		"ALTER TABLE students ADD COLUMN courses_outside TEXT",
		// Parent additional contact fields
		"ALTER TABLE parents ADD COLUMN email2 TEXT",
		"ALTER TABLE parents ADD COLUMN phone2 TEXT",
		// Requires sign-off on global tracker items
		"ALTER TABLE tracker_items ADD COLUMN requires_signoff INTEGER NOT NULL DEFAULT 1",
		// Rename due_date -> end_date
		"ALTER TABLE tracker_items RENAME COLUMN due_date TO end_date",
		"ALTER TABLE student_tracker_items RENAME COLUMN due_date TO end_date",
		// Admin-controlled personal PIN (plaintext, auto-rotated daily)
		"ALTER TABLE students ADD COLUMN personal_pin TEXT",
		"ALTER TABLE students ADD COLUMN pin_generated_date TEXT",
		// Unified task_items extensions
		"ALTER TABLE task_items ADD COLUMN type TEXT NOT NULL DEFAULT 'task'",
		"ALTER TABLE task_items ADD COLUMN criteria TEXT",
		"ALTER TABLE task_items ADD COLUMN group_id TEXT",
		"ALTER TABLE task_items ADD COLUMN group_order INTEGER",
		// Late signoff support on tracker_responses
		"ALTER TABLE tracker_responses ADD COLUMN due_date TEXT",
		"ALTER TABLE tracker_responses ADD COLUMN is_late INTEGER NOT NULL DEFAULT 0",
		// Admin override attribution — who authored this response (admin entity_id on override, else student_id/empty)
		"ALTER TABLE tracker_responses ADD COLUMN responded_by TEXT",
		// Soft-delete audit columns
		"ALTER TABLE students ADD COLUMN deleted_at DATETIME",
		"ALTER TABLE students ADD COLUMN deleted_by TEXT",
		"ALTER TABLE parents ADD COLUMN deleted_at DATETIME",
		"ALTER TABLE parents ADD COLUMN deleted_by TEXT",
		"ALTER TABLE teachers ADD COLUMN deleted_at DATETIME",
		"ALTER TABLE teachers ADD COLUMN deleted_by TEXT",
		"ALTER TABLE rooms ADD COLUMN deleted_at DATETIME",
		"ALTER TABLE rooms ADD COLUMN deleted_by TEXT",
		"ALTER TABLE schedules ADD COLUMN deleted_at DATETIME",
		"ALTER TABLE schedules ADD COLUMN deleted_by TEXT",
		"ALTER TABLE task_items ADD COLUMN deleted_at DATETIME",
		"ALTER TABLE task_items ADD COLUMN deleted_by TEXT",
		// Legacy marker of rows copied from tracker_items/student_tracker_items;
		// migrateToTaskItems and recoverLegacyTaskItems rely on it.
		"ALTER TABLE task_items ADD COLUMN legacy_table TEXT",
		"ALTER TABLE task_items ADD COLUMN legacy_id INTEGER",
		// Attendance student_id
		"ALTER TABLE attendance ADD COLUMN student_id TEXT NOT NULL DEFAULT ''",
		// User preferences: add user_type for uniqueness across user types
		"ALTER TABLE user_preferences ADD COLUMN user_type TEXT NOT NULL DEFAULT ''",
		// Schedule type (class, office, tutoring)
		"ALTER TABLE schedules ADD COLUMN type TEXT NOT NULL DEFAULT 'class'",
		// Namelist import fields
		"ALTER TABLE students ADD COLUMN english_name TEXT",
		"ALTER TABLE students ADD COLUMN package TEXT",
		"ALTER TABLE students ADD COLUMN major TEXT",
		"ALTER TABLE students ADD COLUMN enroll_term TEXT",
		"ALTER TABLE students ADD COLUMN graduation TEXT",
	}
	for _, stmt := range alters {
		db.Exec(stmt) // ignore "duplicate column" errors
	}
}

// migrateUserPreferences recreates user_preferences with user_type in the primary key.
// Safe to call multiple times — skips if user_type is already part of the primary key.
func migrateUserPreferences(db *sql.DB) {
	// Check if user_preferences exists but has the old primary key (without user_type).
	var count int
	err := db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('user_preferences') WHERE name = 'user_type' AND pk > 0").Scan(&count)
	if err != nil || count > 0 {
		return // table doesn't exist yet or already has user_type in PK
	}
	// Check if the table exists at all
	var tableExists int
	err = db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('user_preferences')").Scan(&tableExists)
	if err != nil || tableExists == 0 {
		return // table will be created by schema
	}
	// Recreate with user_type in primary key
	db.Exec(`CREATE TABLE user_preferences_new (
		user_id    TEXT NOT NULL,
		user_type  TEXT NOT NULL DEFAULT '',
		pref_key   TEXT NOT NULL,
		pref_value TEXT NOT NULL,
		updated_at DATETIME DEFAULT (datetime('now','localtime')),
		PRIMARY KEY (user_id, user_type, pref_key)
	)`)
	db.Exec(`INSERT INTO user_preferences_new (user_id, user_type, pref_key, pref_value, updated_at)
		SELECT user_id, COALESCE(user_type, ''), pref_key, pref_value, updated_at FROM user_preferences`)
	db.Exec(`DROP TABLE user_preferences`)
	db.Exec(`ALTER TABLE user_preferences_new RENAME TO user_preferences`)
}

// migrateToTaskItems copies data from tracker_items and student_tracker_items into
// the unified task_items table, then remaps tracker_responses.item_id references
// to the new task_items ids. It runs once: only while task_items has no row at
// all (so no response can refer to a task_items id yet) and no legacy record
// is in migration_state; when it copies it writes both records
// (legacyRecordGlobal, legacyRecordStudent), so an install it upgraded never
// enters recoverLegacyTaskItems. All
// of it runs in one transaction, and any error is returned.
func migrateToTaskItems(db *sql.DB) error {
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM task_items").Scan(&count); err != nil {
		return fmt.Errorf("migrate task_items: %w", err)
	}
	if count > 0 {
		return nil // already migrated, or items created since
	}
	globalDone, studentDone, err := legacyRecords(db)
	if err != nil {
		return fmt.Errorf("migrate task_items: %w", err)
	}
	if globalDone || studentDone {
		return nil // copied or recovered before; the items were deleted since
	}

	// Check if there's data to migrate
	var oldGlobal, oldStudent int
	if err := db.QueryRow("SELECT COUNT(*) FROM tracker_items").Scan(&oldGlobal); err != nil {
		return fmt.Errorf("migrate task_items: %w", err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM student_tracker_items").Scan(&oldStudent); err != nil {
		return fmt.Errorf("migrate task_items: %w", err)
	}
	if oldGlobal == 0 && oldStudent == 0 {
		// Nothing to copy (a new install, or a legacy one without items). No
		// record is written: nothing writes the legacy tables, and a freshly
		// migrated database keeps every table empty for a backup restore.
		return nil
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("migrate task_items: %w", err)
	}
	defer tx.Rollback()

	stmts := []string{
		legacyGlobalItemsCopy(""),
		legacyStudentItemsCopy(""),

		// Remap tracker_responses.item_id to new task_items IDs. A personal
		// response moves only onto the item of its own student; one whose legacy
		// item belongs to another student keeps its item_id as it is.
		`UPDATE tracker_responses SET item_id = (
		SELECT ti.id FROM task_items ti
		WHERE ti.legacy_table = 'tracker_items' AND ti.legacy_id = tracker_responses.item_id
	) WHERE item_type = 'global' AND EXISTS (
		SELECT 1 FROM task_items ti
		WHERE ti.legacy_table = 'tracker_items' AND ti.legacy_id = tracker_responses.item_id
	)`,

		`UPDATE tracker_responses SET item_id = (
		SELECT ti.id FROM task_items ti
		WHERE ti.legacy_table = 'student_tracker_items' AND ti.legacy_id = tracker_responses.item_id
			AND ti.student_id = tracker_responses.student_id
	) WHERE item_type = 'personal' AND EXISTS (
		SELECT 1 FROM task_items ti
		WHERE ti.legacy_table = 'student_tracker_items' AND ti.legacy_id = tracker_responses.item_id
			AND ti.student_id = tracker_responses.student_id
	)`,
	}
	for _, stmt := range stmts {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("migrate task_items: %w", err)
		}
	}
	// Recreate tracker_responses with updated CHECK constraint to allow 'class',
	// keeping every column (late sign-off and attribution included) and index.
	if err := rebuildTrackerResponses(tx, "'global','personal','class'"); err != nil {
		return fmt.Errorf("migrate task_items: %w", err)
	}
	if err := markLegacyDone(tx, legacyRecordGlobal, legacyRecordStudent); err != nil {
		return fmt.Errorf("migrate task_items: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("migrate task_items: %w", err)
	}
	return nil
}

// legacyGlobalItemsCopy is the INSERT that copies legacy global tracker items
// (tracker_items) into task_items as scope=1, each marked with legacy_table
// 'tracker_items' and its legacy id. where filters the legacy rows ("" for
// all). task_items has no requires_signoff column: a legacy item that required
// sign-off becomes type 'todo', else 'task'. active and deleted are kept.
func legacyGlobalItemsCopy(where string) string {
	return `INSERT INTO task_items (scope, type, name, notes, start_date, end_date, priority, recurrence, category,
		created_by, owner_type, active, deleted, created_at, updated_at, legacy_table, legacy_id)
		SELECT 1, CASE WHEN requires_signoff = 1 THEN 'todo' ELSE 'task' END, name, notes, start_date, end_date, priority, recurrence, category,
		COALESCE(created_by, 'admin'), 'admin', active, deleted, created_at, updated_at, 'tracker_items', id
		FROM tracker_items ` + where + ` ORDER BY id`
}

// legacyStudentItemsCopy is the same for legacy per-student items
// (student_tracker_items), copied as scope=3 with their student.
func legacyStudentItemsCopy(where string) string {
	return `INSERT INTO task_items (scope, student_id, type, name, notes, start_date, end_date, priority, recurrence, category,
		created_by, owner_type, completed, completed_at, completed_by, active, deleted, created_at, updated_at, legacy_table, legacy_id)
		SELECT 3, student_id, CASE WHEN requires_signoff = 1 THEN 'todo' ELSE 'task' END, name, notes, start_date, end_date, priority, recurrence, category,
		COALESCE(created_by, 'admin'), owner_type, completed, completed_at, completed_by, active, deleted, created_at, updated_at, 'student_tracker_items', id
		FROM student_tracker_items ` + where + ` ORDER BY id`
}

// The migration_state keys that record that the legacy items of a table were
// carried into task_items (by migrateToTaskItems or recoverLegacyTaskItems).
// migration_state is created by the first record (markLegacyDone), so a new
// install, which has no legacy rows, never gets it and a freshly migrated
// database keeps the same tables.
const (
	legacyRecordGlobal  = "legacy_recovery:tracker_items"
	legacyRecordStudent = "legacy_recovery:student_tracker_items"
)

// legacyRecords reports which of the two legacy records are in migration_state
// (none while the table does not exist).
func legacyRecords(db *sql.DB) (global, student bool, err error) {
	var exists bool
	if err = db.QueryRow(`SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'migration_state')`).Scan(&exists); err != nil || !exists {
		return false, false, err
	}
	err = db.QueryRow(`SELECT
		EXISTS (SELECT 1 FROM migration_state WHERE key = ?),
		EXISTS (SELECT 1 FROM migration_state WHERE key = ?)`, legacyRecordGlobal, legacyRecordStudent).Scan(&global, &student)
	return global, student, err
}

// markLegacyDone writes legacy records in tx, creating migration_state if it
// does not exist yet; a record already there is kept.
func markLegacyDone(tx *sql.Tx, keys ...string) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS migration_state (key TEXT PRIMARY KEY, done_at TEXT)`); err != nil {
		return err
	}
	for _, key := range keys {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO migration_state (key, done_at) VALUES (?, datetime('now'))`, key); err != nil {
			return err
		}
	}
	return nil
}

// hasLegacyMarkerColumns reports whether task_items has both legacy marker
// columns, legacy_table and legacy_id.
func hasLegacyMarkerColumns(db *sql.DB) (bool, error) {
	var n int
	err := db.QueryRow(`SELECT COUNT(DISTINCT lower(name)) FROM pragma_table_info('task_items') WHERE lower(name) IN ('legacy_table', 'legacy_id')`).Scan(&n)
	return n == 2, err
}

// recoverLegacyTaskItems recovers the legacy tracker items (tracker_items,
// student_tracker_items) of an install that a build before the copy fix
// upgraded: SeedSampleData filled task_items first, so migrateToTaskItems
// never ran there and never will. It works per legacy table, once: a table
// whose record (legacyRecordGlobal, legacyRecordStudent) is in migration_state
// is never looked at again, so every later start costs two primary-key
// lookups. A legacy table with no row needs no record (nothing writes the
// legacy tables), so a new install costs two EXISTS checks on empty tables.
// A table with rows and no record is recovered when it shows the signature of
// that install (no task_items row carries its marker, and no task_items row
// has only half a marker); either way its record is then written, in the same
// transaction, whether it recovered many items or none (all skipped). Recovered items are
// mapped as migrateToTaskItems maps them, with their legacy active and deleted
// state, except a per-student item whose student is not in students (it stays
// in its legacy table; the count is logged). While students has no row yet
// (for example during --rebuild-db, before the spreadsheet import) the
// per-student items wait for a later start and their record is not written;
// the global items are recovered now. It copies no response and relinks none,
// because on such an install a response's item_id may name a legacy item or a
// task item made since, and it changes no existing task_items row. It runs in
// one transaction, returns any error, and logs how many items it recovered.
func recoverLegacyTaskItems(db *sql.DB) error {
	globalDone, studentDone, err := legacyRecords(db)
	if err != nil {
		return fmt.Errorf("recover legacy task_items: %w", err)
	}
	if globalDone && studentDone {
		return nil
	}

	var globalRows, studentRows bool
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM tracker_items), EXISTS (SELECT 1 FROM student_tracker_items)`).Scan(&globalRows, &studentRows); err != nil {
		return fmt.Errorf("recover legacy task_items: %w", err)
	}
	globalOpen := !globalDone && globalRows
	studentPending := !studentDone && studentRows
	if !globalOpen && !studentPending {
		return nil
	}

	var globalMarked, studentMarked, unattributed, hasStudents bool
	if err := db.QueryRow(`SELECT
		EXISTS (SELECT 1 FROM task_items WHERE legacy_table = 'tracker_items'),
		EXISTS (SELECT 1 FROM task_items WHERE legacy_table = 'student_tracker_items'),
		EXISTS (SELECT 1 FROM task_items WHERE legacy_table IS NULL AND legacy_id IS NOT NULL),
		EXISTS (SELECT 1 FROM students)`).Scan(&globalMarked, &studentMarked, &unattributed, &hasStudents); err != nil {
		return fmt.Errorf("recover legacy task_items: %w", err)
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("recover legacy task_items: %w", err)
	}
	defer tx.Rollback()

	ran := false
	var recovered int64
	copyItems := func(stmt string) error {
		res, err := tx.Exec(stmt)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		recovered += n
		ran = true
		return err
	}
	if globalOpen {
		if !globalMarked && !unattributed {
			if err := copyItems(legacyGlobalItemsCopy("")); err != nil {
				return fmt.Errorf("recover legacy task_items: %w", err)
			}
		}
		if err := markLegacyDone(tx, legacyRecordGlobal); err != nil {
			return fmt.Errorf("recover legacy task_items: %w", err)
		}
	}
	var skipped int
	if studentPending {
		studentOpen := !studentMarked && !unattributed
		if studentOpen && !hasStudents {
			log.Printf("Legacy student tracker item recovery deferred: students is empty, so the per-student items cannot be checked yet")
		} else {
			if studentOpen {
				const studentKnown = `WHERE EXISTS (SELECT 1 FROM students s WHERE s.id = student_tracker_items.student_id)`
				if err := copyItems(legacyStudentItemsCopy(studentKnown)); err != nil {
					return fmt.Errorf("recover legacy task_items: %w", err)
				}
				if err := tx.QueryRow(`SELECT COUNT(*) FROM student_tracker_items WHERE NOT EXISTS (SELECT 1 FROM students s WHERE s.id = student_tracker_items.student_id)`).Scan(&skipped); err != nil {
					return fmt.Errorf("recover legacy task_items: %w", err)
				}
			}
			if err := markLegacyDone(tx, legacyRecordStudent); err != nil {
				return fmt.Errorf("recover legacy task_items: %w", err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("recover legacy task_items: %w", err)
	}
	if ran {
		log.Printf("Recovered %d legacy tracker item(s) into task_items", recovered)
	}
	if skipped > 0 {
		log.Printf("Skipped %d legacy student tracker item(s) whose student is not in students", skipped)
	}
	return nil
}

// DropIndexTables drops all spreadsheet-derived index tables for a full rebuild.
func DropIndexTables(db *sql.DB) error {
	tables := []string{"students", "parents", "teachers", "rooms", "schedules", "attendance_meta", "import_log"}
	for _, t := range tables {
		if _, err := db.Exec("DROP TABLE IF EXISTS " + t); err != nil {
			return err
		}
	}
	return nil
}
