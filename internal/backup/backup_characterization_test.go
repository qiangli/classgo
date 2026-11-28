package backup_test

import (
	"archive/zip"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"classgo/internal/backup"
	"classgo/internal/database"
)

// seedAllTablesForRoundTrip populates every user table in classgo.db with
// synthetic data where NOT NULL columns contain non-empty strings, while
// nullable columns exercise NULLs, commas, quotes, numbers, and timestamps.
func seedAllTablesForRoundTrip(t *testing.T, db *sql.DB) {
	t.Helper()
	stmts := []string{
		`INSERT INTO parents (id, first_name, last_name, email, phone, email2, phone2, address, notes, deleted, row_hash) VALUES
			('P001', 'Parent', 'Alpha', 'p001@example.test', '555-0101', NULL, NULL, '100 Synthetic Way, Apt "A"', 'Prefers SMS, email', 0, 'hash-p001'),
			('P002', 'Parent', 'Beta', 'p002@example.test', '555-0102', 'p002b@example.test', '555-0199', NULL, NULL, 0, 'hash-p002')`,

		`INSERT INTO teachers (id, first_name, last_name, email, phone, address, subjects, active, deleted, row_hash) VALUES
			('T01', 'Teacher', 'Alpha', 't01@example.test', '555-0201', '200 Oak Ave', 'Math;Science', 1, 0, 'hash-t01')`,

		`INSERT INTO rooms (id, name, capacity, notes, deleted, row_hash) VALUES
			('R01', 'Room Alpha', 12, 'Projector, whiteboard', 0, 'hash-r01')`,

		`INSERT INTO students (id, first_name, last_name, grade, school, parent_id, email, phone, address, notes, dob, birthplace, years_in_us, first_language, previous_schools, courses_outside, english_name, package, major, enroll_term, graduation, profile_status, active, deleted, row_hash, require_pin, personal_pin, pin_generated_date) VALUES
			('S001', 'Student', 'One', '10', 'Synthetic High', 'P001', 's001@example.test', '555-0301', '100 Synthetic Way', 'Note with "quotes" and, comma', '2010-05-01', 'CA', '10', 'English', NULL, NULL, 'Stu', 'Standard', 'STEM', '2025-Fall', '2028', 'complete', 1, 0, 'hash-s001', 1, '4321', '2026-02-11'),
			('S002', 'Student', 'Two', '9', 'Synthetic High', 'P002', NULL, NULL, NULL, NULL, '2011-06-15', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 'pending', 1, 0, 'hash-s002', 0, NULL, NULL)`,

		`INSERT INTO schedules (id, day_of_week, start_time, end_time, teacher_id, room_id, subject, student_ids, effective_from, effective_until, type, deleted, row_hash) VALUES
			('SCH01', 'Monday', '09:00', '11:00', 'T01', 'R01', 'Math', 'S001;S002', '2026-01-01', '2026-12-31', 'class', 0, 'hash-sch01')`,

		`INSERT INTO attendance (id, student_id, student_name, device_type, check_in_time, check_out_time) VALUES
			(1, 'S001', 'Student One', 'kiosk', '2026-02-11T09:00:00Z', '2026-02-11T11:00:00Z'),
			(2, 'S002', 'Student Two', 'mobile', '2026-02-11T09:15:00Z', NULL)`,

		`INSERT INTO teacher_attendance (id, teacher_id, teacher_name, device_type, check_in_time, check_out_time) VALUES
			(1, 'T01', 'Teacher Alpha', 'kiosk', '2026-02-11T08:45:00Z', '2026-02-11T16:00:00Z')`,

		`INSERT INTO attendance_edits (id, attendance_id, user_type, old_check_in_time, new_check_in_time, old_check_out_time, new_check_out_time, reason, edited_by, edited_at) VALUES
			(1, 1, 'student', '2026-02-11T09:05:00Z', '2026-02-11T09:00:00Z', NULL, '2026-02-11T11:00:00Z', 'Corrected kiosk tap', 'admin', '2026-02-11T12:00:00Z')`,

		`INSERT INTO attendance_meta (attendance_id, student_id, schedule_id) VALUES
			(1, 'S001', 'SCH01'),
			(2, 'S002', 'SCH01')`,

		`INSERT INTO import_log (id, filename, file_hash, imported_at, row_count) VALUES
			(1, 'students.csv', 'sha256-synthetic', '2026-02-01T08:00:00Z', 2)`,

		`INSERT INTO tracker_items (id, name, notes, start_date, end_date, priority, recurrence, category, created_by, requires_signoff, active, deleted, created_at, updated_at) VALUES
			(1, 'Legacy Global Item', 'Notes', '2026-02-01', '2026-02-28', 'medium', 'daily', 'General', 'admin', 1, 1, 0, '2026-02-01T08:00:00Z', '2026-02-01T08:00:00Z')`,

		`INSERT INTO student_tracker_items (id, student_id, name, notes, start_date, end_date, priority, recurrence, category, created_by, owner_type, completed, completed_at, completed_by, requires_signoff, active, deleted, created_at, updated_at) VALUES
			(1, 'S001', 'Legacy Personal Item', 'Personal notes', '2026-02-01', '2026-02-28', 'high', 'none', 'Math', 'T01', 'teacher', 0, NULL, NULL, 1, 1, 0, '2026-02-01T08:00:00Z', '2026-02-01T08:00:00Z')`,

		`INSERT INTO task_groups (id, name, min_required, enforce_order) VALUES
			('GRP01', 'Onboarding Steps', 2, 1)`,

		`INSERT INTO task_items (id, scope, schedule_id, student_id, type, name, notes, start_date, end_date, priority, recurrence, category, criteria, group_id, group_order, created_by, owner_type, completed, completed_at, completed_by, active, deleted, created_at, updated_at) VALUES
			(1, 1, NULL, NULL, 'todo', 'Daily Goal', 'Write goal', '2026-02-01', '2026-02-28', 'medium', 'daily', 'Reflection', NULL, 'GRP01', 1, 'admin', 'admin', 0, NULL, NULL, 1, 0, '2026-02-01T08:00:00Z', '2026-02-01T08:00:00Z'),
			(2, 3, NULL, 'S001', 'todo', 'Worksheet 1', 'Show work', '2026-02-09', '2026-02-15', 'high', 'none', 'Math', NULL, NULL, NULL, 'T01', 'teacher', 1, '2026-02-11T11:00:00Z', 'S001', 1, 0, '2026-02-09T08:00:00Z', '2026-02-11T11:00:00Z')`,

		`INSERT INTO tracker_responses (id, student_id, student_name, item_type, item_id, item_name, status, notes, response_date, attendance_id, responded_at, due_date, is_late, responded_by) VALUES
			(1, 'S001', 'Student One', 'global', 1, 'Daily Goal', 'done', 'Completed, checked', '2026-02-11', 1, '2026-02-11T11:00:00Z', '2026-02-11', 0, 'S001')`,

		`INSERT INTO checkin_audit (id, attendance_id, student_name, student_id, device_type, client_ip, fingerprint, device_id, action, created_at, flagged, flag_reason) VALUES
			(1, 1, 'Student One', 'S001', 'kiosk', '10.0.0.10', 'fp-1', 'dev-1', 'checkin', '2026-02-11T09:00:00Z', 0, NULL)`,

		`INSERT INTO user_preferences (user_id, user_type, pref_key, pref_value, updated_at) VALUES
			('S001', 'student', 'theme', 'light', '2026-02-11T09:00:00Z')`,

		`INSERT INTO report_subscriptions (id, user_id, user_type, report_type, frequency, day_of_week, channel, active, created_at, updated_at) VALUES
			(1, 'P001', 'parent', 'parent-child-activity', 'weekly', 'friday', 'email', 1, '2026-02-01T08:00:00Z', '2026-02-01T08:00:00Z')`,

		`INSERT INTO timeoff (id, user_id, user_type, date, type, schedule_type, hours, notes, created_by, created_at) VALUES
			(1, 'T01', 'teacher', '2026-02-11', 'sick', 'class', 1.5, 'Half-session leave', 'admin', '2026-02-01T08:00:00Z')`,

		`INSERT INTO users (username, password_hash, nickname, email, created_at, updated_at) VALUES
			('s001', 'synthetic-hash-s001', 'Student One', 's001@example.test', '2026-02-01T08:00:00Z', '2026-02-01T08:00:00Z'),
			('t01', 'synthetic-hash-t01', 'Teacher Alpha', 't01@example.test', '2026-02-01T08:00:00Z', '2026-02-01T08:00:00Z')`,
	}

	for i, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("seed statement #%d failed: %v\nSQL: %s", i+1, err, stmt)
		}
	}
}

func userTables(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		t.Fatalf("list user tables: %v", err)
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan table name: %v", err)
		}
		tables = append(tables, name)
	}
	return tables
}

type tableSnapshot struct {
	Columns []string
	Rows    [][]string
}

func snapshotDatabase(t *testing.T, db *sql.DB) map[string]tableSnapshot {
	t.Helper()
	out := make(map[string]tableSnapshot)
	for _, tbl := range userTables(t, db) {
		rows, err := db.Query(fmt.Sprintf(`SELECT * FROM "%s"`, tbl))
		if err != nil {
			t.Fatalf("query %s: %v", tbl, err)
		}
		cols, err := rows.Columns()
		if err != nil {
			rows.Close()
			t.Fatalf("columns %s: %v", tbl, err)
		}
		var data [][]string
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		for rows.Next() {
			if err := rows.Scan(ptrs...); err != nil {
				rows.Close()
				t.Fatalf("scan %s: %v", tbl, err)
			}
			rec := make([]string, len(cols))
			for i, v := range vals {
				if v == nil {
					rec[i] = "<NULL>"
				} else if b, ok := v.([]byte); ok {
					rec[i] = string(b)
				} else {
					rec[i] = fmt.Sprintf("%v", v)
				}
			}
			data = append(data, rec)
		}
		rows.Close()
		sort.Slice(data, func(i, j int) bool {
			return strings.Join(data[i], "\x00") < strings.Join(data[j], "\x00")
		})
		out[tbl] = tableSnapshot{Columns: cols, Rows: data}
	}
	return out
}

func TestBackupWipeRestore_CompareRowCountsAndContents(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "classgo.db")
	backupDir := filepath.Join(tmpDir, "backups")

	db, err := database.OpenDB(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	if err := database.MigrateDB(db); err != nil {
		t.Fatalf("migrate db: %v", err)
	}

	seedAllTablesForRoundTrip(t, db)

	tables := userTables(t, db)
	before := snapshotDatabase(t, db)
	for _, tbl := range tables {
		if len(before[tbl].Rows) == 0 {
			t.Fatalf("expected every user table to be seeded before backup, but %q is empty", tbl)
		}
	}

	dbs := map[string]*sql.DB{"classgo": db}
	zipPath, err := backup.Run(backupDir, dbs)
	if err != nil {
		t.Fatalf("backup.Run: %v", err)
	}
	if _, err := os.Stat(zipPath); err != nil {
		t.Fatalf("backup zip missing at %s: %v", zipPath, err)
	}

	// Verify ZIP structure contains classgo/<table>.csv for every table.
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open backup zip: %v", err)
	}
	zipEntries := map[string]bool{}
	for _, f := range zr.File {
		zipEntries[f.Name] = true
	}
	zr.Close()
	for _, tbl := range tables {
		wantEntry := "classgo/" + tbl + ".csv"
		if !zipEntries[wantEntry] {
			t.Errorf("missing ZIP entry %q", wantEntry)
		}
	}

	// Wipe every user table in-place and confirm row counts drop to 0.
	for _, tbl := range tables {
		if _, err := db.Exec(fmt.Sprintf(`DELETE FROM "%s"`, tbl)); err != nil {
			t.Fatalf("wipe %s: %v", tbl, err)
		}
	}
	wiped := snapshotDatabase(t, db)
	for _, tbl := range tables {
		if len(wiped[tbl].Rows) != 0 {
			t.Fatalf("table %s still has %d rows after wipe", tbl, len(wiped[tbl].Rows))
		}
	}

	// Restore into the wiped database and compare row counts + contents.
	restoredZip, restoredTables, err := backup.Restore(backupDir, dbs)
	if err != nil {
		t.Fatalf("backup.Restore: %v", err)
	}
	if restoredZip != zipPath {
		t.Errorf("restoredZip = %q, want %q", restoredZip, zipPath)
	}
	if restoredTables != len(tables) {
		t.Errorf("restoredTables = %d, want %d", restoredTables, len(tables))
	}

	after := snapshotDatabase(t, db)
	for _, tbl := range tables {
		if len(after[tbl].Rows) != len(before[tbl].Rows) {
			t.Errorf("table %s row count = %d, want %d", tbl, len(after[tbl].Rows), len(before[tbl].Rows))
			continue
		}
		if !reflect.DeepEqual(after[tbl], before[tbl]) {
			t.Errorf("table %s content mismatch after restore:\ngot:  %+v\nwant: %+v", tbl, after[tbl], before[tbl])
		}
	}

	// Also verify restoring into a brand-new migrated SQLite file matches identically.
	freshDB, err := database.OpenDB(filepath.Join(tmpDir, "fresh.db"))
	if err != nil {
		t.Fatalf("open fresh db: %v", err)
	}
	defer freshDB.Close()
	if err := database.MigrateDB(freshDB); err != nil {
		t.Fatalf("migrate fresh db: %v", err)
	}
	if _, freshRestored, err := backup.Restore(backupDir, map[string]*sql.DB{"classgo": freshDB}); err != nil {
		t.Fatalf("restore into fresh db: %v", err)
	} else if freshRestored != len(tables) {
		t.Errorf("freshRestored = %d, want %d", freshRestored, len(tables))
	}
	freshSnap := snapshotDatabase(t, freshDB)
	if !reflect.DeepEqual(freshSnap, before) {
		t.Errorf("fresh db snapshot differs from original snapshot")
	}
}

// TestBackupWipeRestore_EmptyNotNullColumnsRoundTrip checks that a row with
// the empty string ("") in a TEXT NOT NULL column (DEFAULT empty) comes
// back on restore. Export writes NULL and "" alike as an empty field; Restore
// maps an empty field back to NULL only for a nullable column, so such a row
// is no longer skipped by INSERT OR IGNORE (KI-1, todo 5aececfa7bf5). The
// attendance row with an empty student_id is the shape of rows written
// before that column was added.
func TestBackupWipeRestore_EmptyNotNullColumnsRoundTrip(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := database.OpenDB(filepath.Join(tmpDir, "quirk.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := database.MigrateDB(db); err != nil {
		t.Fatalf("migrate db: %v", err)
	}

	// S001 has non-empty profile_status; S002 uses default empty string profile_status = ''.
	_, err = db.Exec(`INSERT INTO students (id, first_name, last_name, profile_status, active, deleted) VALUES
		('S001', 'Student', 'NonEmpty', 'complete', 1, 0),
		('S002', 'Student', 'DefaultEmpty', '', 1, 0)`)
	if err != nil {
		t.Fatalf("seed students: %v", err)
	}
	// u1 has non-empty nickname & email; u2 has empty email ''.
	_, err = db.Exec(`INSERT INTO users (username, password_hash, nickname, email) VALUES
		('u1', 'synthetic-hash-1', 'User One', 'u1@example.test'),
		('u2', 'synthetic-hash-2', 'User Two', '')`)
	if err != nil {
		t.Fatalf("seed users: %v", err)
	}
	// Attendance row 2 has an empty student_id, as on older installs.
	_, err = db.Exec(`INSERT INTO attendance (id, student_id, student_name, device_type, check_in_time) VALUES
		(1, 'S001', 'Student NonEmpty', 'kiosk', '2026-02-11 09:00:00'),
		(2, '', 'Student DefaultEmpty', 'kiosk', '2026-02-11 09:05:00')`)
	if err != nil {
		t.Fatalf("seed attendance: %v", err)
	}
	before := snapshotDatabase(t, db)

	backupDir := filepath.Join(tmpDir, "backups")
	dbs := map[string]*sql.DB{"classgo": db}
	if _, err := backup.Run(backupDir, dbs); err != nil {
		t.Fatalf("backup.Run: %v", err)
	}

	_, _ = db.Exec(`DELETE FROM students`)
	_, _ = db.Exec(`DELETE FROM users`)
	_, _ = db.Exec(`DELETE FROM attendance`)

	if _, restored, err := backup.Restore(backupDir, dbs); err != nil {
		t.Fatalf("backup.Restore: %v", err)
	} else if restored != 3 {
		t.Errorf("restored table count = %d, want 3", restored)
	}

	after := snapshotDatabase(t, db)
	for _, tbl := range []string{"students", "users", "attendance"} {
		if len(after[tbl].Rows) != 2 {
			t.Errorf("%s count after restore = %d, want 2 (rows with '' in a TEXT NOT NULL column must come back)", tbl, len(after[tbl].Rows))
		}
		if !reflect.DeepEqual(after[tbl], before[tbl]) {
			t.Errorf("table %s content mismatch after restore:\ngot:  %+v\nwant: %+v", tbl, after[tbl], before[tbl])
		}
	}
}

func TestBackupRestore_SkipsNonEmptyTablesAndPicksLatest(t *testing.T) {
	tmpDir := t.TempDir()
	backupDir := filepath.Join(tmpDir, "backups")

	// Missing backup directory is a non-error no-op.
	db, err := database.OpenDB(filepath.Join(tmpDir, "edge.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := database.MigrateDB(db); err != nil {
		t.Fatalf("migrate db: %v", err)
	}
	dbs := map[string]*sql.DB{"classgo": db}

	if used, n, err := backup.Restore(backupDir, dbs); err != nil || used != "" || n != 0 {
		t.Fatalf("Restore on missing dir = (%q, %d, %v), want (\"\", 0, nil)", used, n, err)
	}

	// Create an older backup with 1 room, then rename it to an earlier timestamp,
	// and create a newer backup via RunOnShutdown with 2 rooms.
	_, _ = db.Exec(`INSERT INTO rooms (id, name, capacity, deleted) VALUES ('R01', 'Room One', 8, 0)`)
	olderZip, err := backup.Run(backupDir, dbs)
	if err != nil {
		t.Fatalf("first backup.Run: %v", err)
	}
	pinnedOlder := filepath.Join(backupDir, "backup-2026-01-01_000001.zip")
	if err := os.Rename(olderZip, pinnedOlder); err != nil {
		t.Fatalf("rename older backup: %v", err)
	}

	_, _ = db.Exec(`INSERT INTO rooms (id, name, capacity, deleted) VALUES ('R02', 'Room Two', 12, 0)`)
	_, _ = db.Exec(`INSERT INTO parents (id, first_name, last_name, deleted) VALUES ('P001', 'Parent', 'Alpha', 0)`)
	backup.RunOnShutdown(backupDir, dbs)

	// Wipe rooms completely, but leave parents non-empty with a different row ('P999').
	_, _ = db.Exec(`DELETE FROM rooms`)
	_, _ = db.Exec(`DELETE FROM parents`)
	_, _ = db.Exec(`INSERT INTO parents (id, first_name, last_name, deleted) VALUES ('P999', 'Existing', 'Parent', 0)`)

	used, restored, err := backup.Restore(backupDir, dbs)
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if used == pinnedOlder || used == "" {
		t.Errorf("expected latest backup to be selected, got %q", used)
	}
	if restored != 1 {
		t.Errorf("restored = %d, want 1 (only empty rooms table)", restored)
	}

	var roomCount int
	_ = db.QueryRow(`SELECT COUNT(*) FROM rooms`).Scan(&roomCount)
	if roomCount != 2 {
		t.Errorf("rooms count = %d, want 2 from latest backup", roomCount)
	}

	var parentID string
	var parentCount int
	_ = db.QueryRow(`SELECT COUNT(*), MIN(id) FROM parents`).Scan(&parentCount, &parentID)
	if parentCount != 1 || parentID != "P999" {
		t.Errorf("non-empty parents table should be untouched, got count=%d id=%q", parentCount, parentID)
	}
}

// TestBackupRestore_EmptyTextPrimaryKeyKeepsIdentity checks that an empty
// text primary key comes back as the empty key, not as NULL. SQLite reports
// a TEXT PRIMARY KEY column as nullable in PRAGMA table_info, so Restore
// treats a primary-key column like a NOT NULL one.
func TestBackupRestore_EmptyTextPrimaryKeyKeepsIdentity(t *testing.T) {
	tmpDir := t.TempDir()
	src, err := database.OpenDB(filepath.Join(tmpDir, "src.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer src.Close()
	if err := database.MigrateDB(src); err != nil {
		t.Fatalf("migrate db: %v", err)
	}
	if _, err := src.Exec(`INSERT INTO students (id, first_name, last_name) VALUES ('', 'Student', 'EmptyKey'), ('S001', 'Student', 'One')`); err != nil {
		t.Fatalf("seed students: %v", err)
	}
	if _, err := src.Exec(`INSERT INTO users (username, password_hash) VALUES ('', 'synthetic-hash-empty'), ('u1', 'synthetic-hash-1')`); err != nil {
		t.Fatalf("seed users: %v", err)
	}
	backupDir := filepath.Join(tmpDir, "backups")
	if _, err := backup.Run(backupDir, map[string]*sql.DB{"classgo": src}); err != nil {
		t.Fatalf("backup.Run: %v", err)
	}

	dst, err := database.OpenDB(filepath.Join(tmpDir, "dst.db"))
	if err != nil {
		t.Fatalf("open fresh db: %v", err)
	}
	defer dst.Close()
	if err := database.MigrateDB(dst); err != nil {
		t.Fatalf("migrate fresh db: %v", err)
	}
	if _, _, err := backup.Restore(backupDir, map[string]*sql.DB{"classgo": dst}); err != nil {
		t.Fatalf("backup.Restore: %v", err)
	}
	for _, q := range []string{
		`SELECT COUNT(*) FROM students WHERE id = ''`,
		`SELECT COUNT(*) FROM users WHERE username = ''`,
	} {
		var n int
		if err := dst.QueryRow(q).Scan(&n); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		if n != 1 {
			t.Errorf("%s = %d, want 1 (the empty key must come back as '', not NULL)", q, n)
		}
	}
	if !reflect.DeepEqual(snapshotDatabase(t, dst), snapshotDatabase(t, src)) {
		t.Errorf("restored snapshot differs from source")
	}
}

// TestBackupRestore_RowErrorRollsBackTable checks that a row that fails to
// insert rolls back its whole table and makes Restore return an error naming
// the table, instead of committing the other rows silently. Other tables of
// the same backup are still restored.
func TestBackupRestore_RowErrorRollsBackTable(t *testing.T) {
	tmpDir := t.TempDir()
	backupDir := filepath.Join(tmpDir, "backups")
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(backupDir, "backup-2026-01-01_000000.zip"))
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	entries := map[string]string{
		// Row 2's id is not an integer: INTEGER PRIMARY KEY fails with a
		// datatype mismatch, which INSERT OR IGNORE does not ignore.
		"classgo/attendance.csv": "id,student_id,student_name,device_type,check_in_time,check_out_time\n" +
			"1,S001,Student One,kiosk,2026-02-11T09:00:00Z,\n" +
			"not-an-id,S002,Student Two,kiosk,2026-02-11T09:05:00Z,\n" +
			"3,S003,Student Three,kiosk,2026-02-11T09:10:00Z,\n",
		"classgo/rooms.csv": "id,name,capacity,notes,deleted,row_hash\nR01,Room One,8,,0,\n",
	}
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()

	db, err := database.OpenDB(filepath.Join(tmpDir, "dst.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := database.MigrateDB(db); err != nil {
		t.Fatalf("migrate db: %v", err)
	}
	_, restored, err := backup.Restore(backupDir, map[string]*sql.DB{"classgo": db})
	if err == nil || !strings.Contains(err.Error(), "classgo.attendance") {
		t.Fatalf("Restore error = %v, want an error naming classgo.attendance", err)
	}
	if restored != 1 {
		t.Errorf("restored tables = %d, want 1 (rooms only)", restored)
	}
	var attendance, rooms int
	_ = db.QueryRow(`SELECT COUNT(*) FROM attendance`).Scan(&attendance)
	_ = db.QueryRow(`SELECT COUNT(*) FROM rooms`).Scan(&rooms)
	if attendance != 0 {
		t.Errorf("attendance rows = %d, want 0 (nothing committed for a table with a failing row)", attendance)
	}
	if rooms != 1 {
		t.Errorf("rooms rows = %d, want 1", rooms)
	}
}
