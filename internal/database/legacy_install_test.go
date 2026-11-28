package database_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"classgo/internal/database"
	"classgo/internal/database/testdata/legacyfixture"
)

func fileDigest(t *testing.T, path string) ([32]byte, []byte) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return sha256.Sum256(b), b
}

func columnExists(t *testing.T, db *sql.DB, table, column string) bool {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`, table, column).Scan(&n); err != nil {
		t.Fatalf("pragma_table_info(%s, %s): %v", table, column, err)
	}
	return n > 0
}

func TestLegacyInstall_MigrateDBAndMemos_IdempotentAndUntouched(t *testing.T) {
	tmpDir := t.TempDir()
	classgoPath := filepath.Join(tmpDir, "classgo.db")
	memosDir := filepath.Join(tmpDir, "memos")
	if err := os.MkdirAll(memosDir, 0755); err != nil {
		t.Fatalf("mkdir memos: %v", err)
	}
	memosPath := filepath.Join(memosDir, "memos_prod.db")

	if err := legacyfixture.CreateOldSchemaClassGoDB(classgoPath, false); err != nil {
		t.Fatalf("CreateOldSchemaClassGoDB: %v", err)
	}
	if err := legacyfixture.CreateLegacyMemosDB(memosPath, legacyfixture.DefaultSyntheticMemosUsers()); err != nil {
		t.Fatalf("CreateLegacyMemosDB: %v", err)
	}

	memosHashBefore, memosBytesBefore := fileDigest(t, memosPath)

	db, err := database.OpenDB(classgoPath)
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	// First boot migration + Memos credential import.
	if err := database.MigrateDB(db); err != nil {
		t.Fatalf("first MigrateDB: %v", err)
	}
	imported1, err := database.MigrateUsersFromMemos(db, memosPath)
	if err != nil {
		t.Fatalf("first MigrateUsersFromMemos: %v", err)
	}
	if imported1 != 3 {
		t.Fatalf("first MigrateUsersFromMemos imported = %d, want 3", imported1)
	}

	// Verify old attendance columns renamed and data preserved.
	if columnExists(t, db, "attendance", "sign_in_time") || columnExists(t, db, "attendance", "sign_out_time") {
		t.Errorf("expected sign_in_time/sign_out_time to be renamed on attendance")
	}
	if !columnExists(t, db, "attendance", "check_in_time") || !columnExists(t, db, "attendance", "check_out_time") || !columnExists(t, db, "attendance", "student_id") {
		t.Errorf("expected check_in_time, check_out_time, and student_id columns on attendance")
	}
	var attStudentName string
	if err := db.QueryRow(`SELECT student_name FROM attendance WHERE id = 1 AND check_in_time IS NOT NULL`).Scan(&attStudentName); err != nil || attStudentName != "Student One" {
		t.Errorf("legacy attendance row after MigrateDB = (%q, %v), want Student One", attStudentName, err)
	}

	// Verify tracker_responses 'adhoc' -> 'personal' migration and updated CHECK constraint.
	var itemType string
	if err := db.QueryRow(`SELECT item_type FROM tracker_responses WHERE id = 2`).Scan(&itemType); err != nil || itemType != "personal" {
		t.Errorf("tracker_responses id=2 item_type = %q (err=%v), want 'personal'", itemType, err)
	}
	if _, err := db.Exec(`INSERT INTO tracker_responses (student_id, student_name, item_type, item_id, item_name, status) VALUES ('S001', 'Student One', 'adhoc', 1, 'X', 'done')`); err == nil {
		t.Errorf("expected 'adhoc' item_type to be rejected after migration")
	}

	// Verify due_date -> end_date column renames and post-initial columns added.
	for _, tbl := range []string{"tracker_items", "student_tracker_items"} {
		if columnExists(t, db, tbl, "due_date") || !columnExists(t, db, tbl, "end_date") {
			t.Errorf("expected due_date renamed to end_date on %s", tbl)
		}
	}
	for _, col := range []string{"email", "deleted", "profile_status", "personal_pin", "english_name"} {
		if !columnExists(t, db, "students", col) {
			t.Errorf("missing migrated column students.%s", col)
		}
	}
	if !columnExists(t, db, "schedules", "type") {
		t.Errorf("missing migrated column schedules.type")
	}

	// Verify user_preferences recreated with composite PK (user_id, user_type, pref_key).
	var prefVal string
	if err := db.QueryRow(`SELECT pref_value FROM user_preferences WHERE user_id = 'S001' AND user_type = '' AND pref_key = 'compact_view'`).Scan(&prefVal); err != nil || prefVal != "true" {
		t.Errorf("legacy user_preference row lost or altered: val=%q err=%v", prefVal, err)
	}
	if _, err := db.Exec(`INSERT INTO user_preferences (user_id, user_type, pref_key, pref_value) VALUES ('S001', 'student', 'compact_view', 'false')`); err != nil {
		t.Errorf("composite PK on user_preferences should allow distinct user_type: %v", err)
	}

	// Verify new tables exist and Memos users landed lowercased once.
	for _, tbl := range []string{"users", "task_items", "task_groups", "teacher_attendance", "attendance_edits", "checkin_audit", "report_subscriptions", "timeoff"} {
		if !columnExists(t, db, tbl, "id") && tbl != "users" && tbl != "attendance_meta" {
			t.Errorf("expected table %s to exist", tbl)
		}
	}
	var userCount int
	_ = db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&userCount)
	if userCount != 3 {
		t.Errorf("users count = %d, want 3", userCount)
	}
	for _, wantUser := range []struct{ username, hash string }{
		{"s001", "synthetic-bcrypt-hash-s001"},
		{"t01", "synthetic-bcrypt-hash-t01"},
		{"p001", "synthetic-bcrypt-hash-p001"},
	} {
		var gotHash string
		if err := db.QueryRow(`SELECT password_hash FROM users WHERE username = ?`, wantUser.username).Scan(&gotHash); err != nil || gotHash != wantUser.hash {
			t.Errorf("users[%s] hash = %q (err=%v), want %q", wantUser.username, gotHash, err, wantUser.hash)
		}
	}

	// Second and third runs: MigrateDB and MigrateUsersFromMemos must be idempotent.
	for run := 2; run <= 3; run++ {
		if err := database.MigrateDB(db); err != nil {
			t.Fatalf("MigrateDB run #%d failed: %v", run, err)
		}
		n, err := database.MigrateUsersFromMemos(db, memosPath)
		if err != nil {
			t.Fatalf("MigrateUsersFromMemos run #%d failed: %v", run, err)
		}
		if n != 0 {
			t.Errorf("MigrateUsersFromMemos run #%d imported = %d, want 0", run, n)
		}
	}

	// Even if another Memos DB with an additional user is offered later, local users is non-empty so 0 are imported.
	extraMemosPath := filepath.Join(memosDir, "memos_extra.db")
	extraUsers := append(legacyfixture.DefaultSyntheticMemosUsers(), legacyfixture.MemosUser{
		Username:     "s999",
		PasswordHash: "synthetic-bcrypt-hash-s999",
		Nickname:     "Late Addition",
		Email:        "s999@example.test",
	})
	if err := legacyfixture.CreateLegacyMemosDB(extraMemosPath, extraUsers); err != nil {
		t.Fatalf("CreateLegacyMemosDB extra: %v", err)
	}
	if n, err := database.MigrateUsersFromMemos(db, extraMemosPath); err != nil || n != 0 {
		t.Errorf("MigrateUsersFromMemos with non-empty local users = (%d, %v), want (0, nil)", n, err)
	}
	_ = db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&userCount)
	if userCount != 3 {
		t.Errorf("users count after subsequent runs = %d, want 3", userCount)
	}

	// Verify the original Memos DB file is byte-for-byte untouched and no sidecar write files remain.
	memosHashAfter, memosBytesAfter := fileDigest(t, memosPath)
	if memosHashAfter != memosHashBefore || !bytes.Equal(memosBytesAfter, memosBytesBefore) {
		t.Errorf("legacy memos_prod.db was modified during migration")
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Stat(memosPath + suffix); err == nil {
			t.Errorf("unexpected SQLite write sidecar left next to read-only Memos DB: %s", filepath.Base(memosPath+suffix))
		}
	}
}

// legacyTaskItemRows lists the task_items rows that came from a legacy table,
// ordered by legacy table and id, one string per row.
func legacyTaskItemRows(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT legacy_table, legacy_id, id, scope, COALESCE(student_id, '-'), type, name
		FROM task_items WHERE legacy_table IS NOT NULL ORDER BY legacy_table, legacy_id`)
	if err != nil {
		t.Fatalf("query legacy task_items: %v", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var table, student, typ, name string
		var legacyID, id, scope int
		if err := rows.Scan(&table, &legacyID, &id, &scope, &student, &typ, &name); err != nil {
			t.Fatalf("scan legacy task_items: %v", err)
		}
		out = append(out, fmt.Sprintf("%s #%d -> #%d scope %d student %s type %s name %s", table, legacyID, id, scope, student, typ, name))
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("legacy task_items rows: %v", err)
	}
	return out
}

// responseRows lists every tracker response, ordered by id, one string per row.
func responseRows(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT id, item_type, item_id, item_name, status, COALESCE(due_date, 'null'), is_late, COALESCE(responded_by, 'null')
		FROM tracker_responses ORDER BY id`)
	if err != nil {
		t.Fatalf("query tracker_responses: %v", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var typ, name, status, due, by string
		var id, itemID, late int
		if err := rows.Scan(&id, &typ, &itemID, &name, &status, &due, &late, &by); err != nil {
			t.Fatalf("scan tracker_responses: %v", err)
		}
		out = append(out, fmt.Sprintf("#%d %s item %d %s %s due_date %s is_late %d responded_by %s", id, typ, itemID, name, status, due, late, by))
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("tracker_responses rows: %v", err)
	}
	return out
}

func indexExists(t *testing.T, db *sql.DB, name string) bool {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?`, name).Scan(&n); err != nil {
		t.Fatalf("sqlite_master index %s: %v", name, err)
	}
	return n > 0
}

// The legacy items of the fixture as they must arrive in task_items, and the
// fixture's two responses relinked to the new task_items ids.
var (
	wantLegacyTaskItems = []string{
		"student_tracker_items #1 -> #2 scope 3 student S001 type todo name Legacy Adhoc Homework",
		"tracker_items #1 -> #1 scope 1 student - type todo name Legacy Global Check",
	}
	wantLegacyResponses = []string{
		"#1 global item 1 Legacy Global Check done due_date null is_late 0 responded_by null",
		"#2 personal item 2 Legacy Adhoc Homework not_done due_date null is_late 0 responded_by null",
	}
)

func assertLegacyItemsCarried(t *testing.T, db *sql.DB, when string) {
	t.Helper()
	if got := legacyTaskItemRows(t, db); strings.Join(got, "\n") != strings.Join(wantLegacyTaskItems, "\n") {
		t.Errorf("%s: legacy task_items =\n%s\nwant\n%s", when, strings.Join(got, "\n"), strings.Join(wantLegacyTaskItems, "\n"))
	}
	if got := responseRows(t, db); strings.Join(got, "\n") != strings.Join(wantLegacyResponses, "\n") {
		t.Errorf("%s: tracker_responses =\n%s\nwant\n%s", when, strings.Join(got, "\n"), strings.Join(wantLegacyResponses, "\n"))
	}
	var total int
	if err := db.QueryRow(`SELECT COUNT(*) FROM task_items`).Scan(&total); err != nil || total != len(wantLegacyTaskItems) {
		t.Errorf("%s: task_items count = %d (err=%v), want %d (legacy items only, no sample items)", when, total, err, len(wantLegacyTaskItems))
	}
	for _, col := range []string{"due_date", "is_late", "responded_by"} {
		if !columnExists(t, db, "tracker_responses", col) {
			t.Errorf("%s: tracker_responses.%s missing", when, col)
		}
	}
	for _, idx := range []string{"idx_tr_student_date", "idx_tr_attendance", "idx_tr_due_date"} {
		if !indexExists(t, db, idx) {
			t.Errorf("%s: index %s missing", when, idx)
		}
	}
}

// TestLegacyInstall_LegacyTrackerItemsMigration_CarriedAndIdempotent checks
// MigrateDB on an old-schema classgo.db that already contains rows in
// tracker_items and student_tracker_items: the legacy items are carried into
// task_items (and the sample items are then not seeded), the responses are kept
// and relinked to the new ids, and every later MigrateDB is a no-op.
func TestLegacyInstall_LegacyTrackerItemsMigration_CarriedAndIdempotent(t *testing.T) {
	t.Run("ProductionBootSequenceWithSeedSampleData", func(t *testing.T) {
		tmpDir := t.TempDir()
		classgoPath := filepath.Join(tmpDir, "classgo.db")
		memosPath := filepath.Join(tmpDir, "memos_prod.db")

		if err := legacyfixture.CreateOldSchemaClassGoDB(classgoPath, true); err != nil {
			t.Fatalf("CreateOldSchemaClassGoDB: %v", err)
		}
		if err := legacyfixture.CreateLegacyMemosDB(memosPath, legacyfixture.DefaultSyntheticMemosUsers()); err != nil {
			t.Fatalf("CreateLegacyMemosDB: %v", err)
		}

		db, err := database.OpenDB(classgoPath)
		if err != nil {
			t.Fatalf("OpenDB: %v", err)
		}
		defer db.Close()

		// Boot 1 (matches main.go: MigrateDB -> SeedSampleData -> MigrateUsersFromMemos).
		if err := database.MigrateDB(db); err != nil {
			t.Fatalf("boot 1 MigrateDB: %v", err)
		}
		database.SeedSampleData(db)
		if n, err := database.MigrateUsersFromMemos(db, memosPath); err != nil || n != 3 {
			t.Fatalf("boot 1 MigrateUsersFromMemos = (%d, %v), want (3, nil)", n, err)
		}
		assertLegacyItemsCarried(t, db, "after boot 1")

		// Boot 2: nothing is copied again and nothing is seeded.
		if err := database.MigrateDB(db); err != nil {
			t.Fatalf("boot 2 MigrateDB: %v", err)
		}
		database.SeedSampleData(db)
		if n, err := database.MigrateUsersFromMemos(db, memosPath); err != nil || n != 0 {
			t.Fatalf("boot 2 MigrateUsersFromMemos = (%d, %v), want (0, nil)", n, err)
		}
		assertLegacyItemsCarried(t, db, "after boot 2")
	})

	t.Run("RepeatedMigrateDBWithoutSeedSampleData", func(t *testing.T) {
		tmpDir := t.TempDir()
		classgoPath := filepath.Join(tmpDir, "classgo.db")
		if err := legacyfixture.CreateOldSchemaClassGoDB(classgoPath, true); err != nil {
			t.Fatalf("CreateOldSchemaClassGoDB: %v", err)
		}

		db, err := database.OpenDB(classgoPath)
		if err != nil {
			t.Fatalf("OpenDB: %v", err)
		}
		defer db.Close()

		// A start that stops between MigrateDB and SeedSampleData already has the
		// legacy items in task_items, and every later MigrateDB is a no-op.
		for run := 1; run <= 3; run++ {
			if err := database.MigrateDB(db); err != nil {
				t.Fatalf("MigrateDB run #%d: %v", run, err)
			}
			assertLegacyItemsCarried(t, db, fmt.Sprintf("after MigrateDB run #%d", run))
		}
	})
}

// openLegacyTrackerDB makes the old-schema fixture with legacy tracker items,
// runs the extra statements on it, and opens it.
func openLegacyTrackerDB(t *testing.T, extra ...string) *sql.DB {
	t.Helper()
	classgoPath := filepath.Join(t.TempDir(), "classgo.db")
	if err := legacyfixture.CreateOldSchemaClassGoDB(classgoPath, true); err != nil {
		t.Fatalf("CreateOldSchemaClassGoDB: %v", err)
	}
	db, err := database.OpenDB(classgoPath)
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	for _, stmt := range extra {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("fixture statement %q: %v", stmt, err)
		}
	}
	return db
}

// TestLegacyInstall_TrackerResponsesKeptThroughUpgrade checks two response
// states of a legacy install through the boot order, twice: the 'adhoc'
// rebuild of tracker_responses keeps every column and its data, and the
// relink of personal responses never moves a response onto another student's
// item.
func TestLegacyInstall_TrackerResponsesKeptThroughUpgrade(t *testing.T) {
	boot := func(t *testing.T, db *sql.DB) {
		t.Helper()
		for run := 1; run <= 2; run++ {
			if err := database.MigrateDB(db); err != nil {
				t.Fatalf("boot %d MigrateDB: %v", run, err)
			}
			database.SeedSampleData(db)
		}
	}

	t.Run("AdhocCheckWithLateSignoffColumns", func(t *testing.T) {
		// tracker_responses keeps its old 'adhoc' CHECK but already has the
		// late sign-off columns, with data, and one column no schema knows.
		db := openLegacyTrackerDB(t,
			`ALTER TABLE tracker_responses ADD COLUMN due_date TEXT`,
			`ALTER TABLE tracker_responses ADD COLUMN is_late INTEGER NOT NULL DEFAULT 0`,
			`ALTER TABLE tracker_responses ADD COLUMN responded_by TEXT`,
			`ALTER TABLE tracker_responses ADD COLUMN legacy_extra TEXT`,
			`INSERT INTO tracker_responses (id, student_id, student_name, item_type, item_id, item_name, status, notes, response_date, attendance_id, responded_at, due_date, is_late, responded_by, legacy_extra) VALUES
				(3, 'S001', 'Student One', 'adhoc', 1, 'Legacy Adhoc Homework', 'done', 'late', '2026-02-16', 1, '2026-02-16 11:00:00', '2026-02-15', 1, 'T01', 'kept')`,
		)
		boot(t, db)
		want := append(append([]string{}, wantLegacyResponses...),
			"#3 personal item 2 Legacy Adhoc Homework done due_date 2026-02-15 is_late 1 responded_by T01")
		if got := responseRows(t, db); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("tracker_responses =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		var extra string
		if err := db.QueryRow(`SELECT COALESCE(legacy_extra, 'null') FROM tracker_responses WHERE id = 3`).Scan(&extra); err != nil || extra != "kept" {
			t.Errorf("tracker_responses.legacy_extra of #3 = %q (err=%v), want kept", extra, err)
		}
		for _, idx := range []string{"idx_tr_student_date", "idx_tr_attendance", "idx_tr_due_date"} {
			if !indexExists(t, db, idx) {
				t.Errorf("index %s missing", idx)
			}
		}
	})

	t.Run("PersonalResponseOfAnotherStudent", func(t *testing.T) {
		// S002's personal response names item id 1, which is S001's legacy item.
		db := openLegacyTrackerDB(t,
			`INSERT INTO students (id, first_name, last_name, grade, school, parent_id, notes, active, row_hash) VALUES
				('S002', 'Student', 'Two', '10', 'Synthetic High', 'P001', 'Legacy student', 1, 'rh-s002')`,
			`INSERT INTO tracker_responses (id, student_id, student_name, item_type, item_id, item_name, status, notes, response_date, attendance_id, responded_at) VALUES
				(3, 'S002', 'Student Two', 'adhoc', 1, 'Other Student Homework', 'done', 'other', '2026-02-01', 1, '2026-02-01 11:00:00')`,
		)
		boot(t, db)
		want := append(append([]string{}, wantLegacyResponses...),
			"#3 personal item 1 Other Student Homework done due_date null is_late 0 responded_by null")
		if got := responseRows(t, db); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("tracker_responses =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if got := legacyTaskItemRows(t, db); strings.Join(got, "\n") != strings.Join(wantLegacyTaskItems, "\n") {
			t.Errorf("legacy task_items =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(wantLegacyTaskItems, "\n"))
		}
	})
}

// captureLog runs fn with the standard logger writing into a buffer, and
// returns what it logged.
func captureLog(t *testing.T, fn func()) string {
	t.Helper()
	var buf bytes.Buffer
	prev, flags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	defer func() { log.SetOutput(prev); log.SetFlags(flags) }()
	fn()
	return buf.String()
}

// recoveredLines lists the "Recovered ..." and "Skipped ..." lines of a log.
func recoveredLines(logged string) []string {
	var out []string
	for _, line := range strings.Split(logged, "\n") {
		if strings.HasPrefix(line, "Recovered ") || strings.HasPrefix(line, "Skipped ") {
			out = append(out, line)
		}
	}
	return out
}

// tableDump lists every row of a table, every column, ordered by id.
func tableDump(t *testing.T, db *sql.DB, table string) []string {
	t.Helper()
	rows, err := db.Query(`SELECT * FROM ` + table + ` ORDER BY id`)
	if err != nil {
		t.Fatalf("query %s: %v", table, err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		t.Fatalf("columns of %s: %v", table, err)
	}
	var out []string
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatalf("scan %s: %v", table, err)
		}
		out = append(out, fmt.Sprintf("%v", vals))
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("%s rows: %v", table, err)
	}
	return out
}

// bootTwice runs the production boot order (MigrateDB, then SeedSampleData)
// twice and returns the "Recovered ..." and "Skipped ..." log lines of each
// boot.
func bootTwice(t *testing.T, db *sql.DB) (first, second []string) {
	t.Helper()
	for run := 1; run <= 2; run++ {
		logged := captureLog(t, func() {
			if err := database.MigrateDB(db); err != nil {
				t.Fatalf("boot %d MigrateDB: %v", run, err)
			}
			database.SeedSampleData(db)
		})
		if run == 1 {
			first = recoveredLines(logged)
		} else {
			second = recoveredLines(logged)
		}
	}
	return first, second
}

// buggyUpgradedDB makes the state a build before the copy fix left: the
// current schema and the sample items (as a first boot makes them), no
// migration_state (that build had none), student
// S001, the legacy rows that boot did not copy, and responses: two legacy ones
// and two made since (#3 names sample item 1, the same id as legacy
// tracker_items #1). extra statements run after that.
func buggyUpgradedDB(t *testing.T, extra ...string) *sql.DB {
	t.Helper()
	db, err := database.OpenDB(filepath.Join(t.TempDir(), "classgo.db"))
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	captureLog(t, func() {
		if err := database.MigrateDB(db); err != nil {
			t.Fatalf("buggy-state MigrateDB: %v", err)
		}
		database.SeedSampleData(db)
	})
	stmts := []string{
		// The buggy build had no migration_state: no legacy record.
		`DROP TABLE IF EXISTS migration_state`,
		`INSERT INTO students (id, first_name, last_name, grade, active) VALUES ('S001', 'Student', 'One', '10', 1)`,
		`INSERT INTO tracker_items (id, name, notes, end_date, requires_signoff, active, deleted, created_at) VALUES
			(1, 'Legacy Global Check', 'Daily check', '2026-02-28', 1, 1, 0, '2026-01-15 08:00:00'),
			(2, 'Retired Legacy Check', 'Old check', NULL, 0, 0, 0, '2026-01-16 08:00:00')`,
		`INSERT INTO student_tracker_items (id, student_id, name, end_date, created_by, requires_signoff, active, deleted, created_at) VALUES
			(1, 'S001', 'Legacy Adhoc Homework', '2026-02-15', 'T01', 1, 1, 0, '2026-01-20 08:00:00')`,
		`INSERT INTO tracker_responses (id, student_id, student_name, item_type, item_id, item_name, status, notes, response_date, attendance_id, responded_at, responded_by, due_date, is_late) VALUES
			(1, 'S001', 'Student One', 'global', 1, 'Legacy Global Check', 'done', 'ok', '2026-02-01', 1, '2026-02-01 11:00:00', NULL, NULL, 0),
			(2, 'S001', 'Student One', 'personal', 1, 'Legacy Adhoc Homework', 'not_done', 'retry', '2026-02-01', 1, '2026-02-01 11:00:00', NULL, NULL, 0),
			(3, 'S001', 'Student One', 'global', 1, 'Weighted GPA Update', 'done', 'since upgrade', '2026-03-02', NULL, '2026-03-02 10:00:00', NULL, NULL, 0),
			(4, 'S001', 'Student One', 'personal', 22, 'Algebra Chapter 5 Homework', 'done', 'late', '2026-03-11', NULL, '2026-03-11 10:00:00', 'T01', '2026-03-10', 1)`,
	}
	for _, stmt := range append(stmts, extra...) {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("buggy-state statement %q: %v", stmt, err)
		}
	}
	return db
}

// The three legacy items of buggyUpgradedDB as they must be recovered.
var wantRecoveredItems = []string{
	"student_tracker_items #1 -> #34 scope 3 student S001 type todo name Legacy Adhoc Homework",
	"tracker_items #1 -> #32 scope 1 student - type todo name Legacy Global Check",
	"tracker_items #2 -> #33 scope 1 student - type task name Retired Legacy Check",
}

func joined(lines []string) string { return strings.Join(lines, "\n") }

// TestLegacyInstall_BuggyUpgrade_LegacyItemsRecovered checks the recovery of
// the legacy tracker items of an install that a build before the copy fix had
// already upgraded (KI-3): task_items holds the sample items and responses
// made since, the legacy rows are still in tracker_items and
// student_tracker_items. The next boot appends each legacy item once, with its
// own active state, logs how many, changes no existing task_items row and no
// response; the boot after adds nothing. It runs only on that signature (no
// task_items row has a legacy marker), so a new install, an install the copy
// step upgraded, a partly marked install and a recovered install whose item
// was deleted are left alone; it skips a per-student item of an unknown
// student, waits while students is empty, and never stops a start for a
// task_items without the marker columns.
func TestLegacyInstall_BuggyUpgrade_LegacyItemsRecovered(t *testing.T) {
	t.Run("BuggyUpgradedInstall", func(t *testing.T) {
		db := buggyUpgradedDB(t)
		itemsBefore := tableDump(t, db, "task_items")
		responsesBefore := tableDump(t, db, "tracker_responses")
		if len(itemsBefore) != 31 {
			t.Fatalf("buggy state: task_items = %d rows, want the 31 sample items", len(itemsBefore))
		}

		first, second := bootTwice(t, db)

		if got := legacyTaskItemRows(t, db); joined(got) != joined(wantRecoveredItems) {
			t.Errorf("legacy task_items =\n%s\nwant\n%s", joined(got), joined(wantRecoveredItems))
		}
		// Each recovered item keeps its legacy active state (owner default).
		for _, c := range []struct {
			table  string
			id     int
			active int
		}{{"tracker_items", 1, 1}, {"tracker_items", 2, 0}, {"student_tracker_items", 1, 1}} {
			var active int
			if err := db.QueryRow(`SELECT active FROM task_items WHERE legacy_table = ? AND legacy_id = ?`, c.table, c.id).Scan(&active); err != nil || active != c.active {
				t.Errorf("%s #%d active = %d (err=%v), want %d", c.table, c.id, active, err, c.active)
			}
		}
		// No existing task_items row changed, and no response was copied,
		// relinked or changed.
		if got := tableDump(t, db, "task_items"); len(got) < 31 || joined(got[:31]) != joined(itemsBefore) {
			t.Errorf("the 31 sample task_items changed during recovery")
		}
		if got := tableDump(t, db, "tracker_responses"); joined(got) != joined(responsesBefore) {
			t.Errorf("tracker_responses changed during recovery:\n%s\nwant\n%s", joined(got), joined(responsesBefore))
		}
		var total int
		if err := db.QueryRow(`SELECT COUNT(*) FROM task_items`).Scan(&total); err != nil || total != 34 {
			t.Errorf("task_items count = %d (err=%v), want 34 (31 sample items + 3 recovered)", total, err)
		}
		if want := []string{"Recovered 3 legacy tracker item(s) into task_items"}; joined(first) != joined(want) {
			t.Errorf("boot 1 log = %q, want %q", first, want)
		}
		if len(second) != 0 {
			t.Errorf("boot 2 log = %q, want no recovery", second)
		}
	})

	t.Run("FreshInstall", func(t *testing.T) {
		db, err := database.OpenDB(filepath.Join(t.TempDir(), "classgo.db"))
		if err != nil {
			t.Fatalf("OpenDB: %v", err)
		}
		defer db.Close()
		first, second := bootTwice(t, db)
		if len(first) != 0 || len(second) != 0 {
			t.Errorf("fresh install logged a recovery: %q, %q", first, second)
		}
		var total, legacy int
		if err := db.QueryRow(`SELECT COUNT(*), COUNT(legacy_table) FROM task_items`).Scan(&total, &legacy); err != nil || total != 31 || legacy != 0 {
			t.Errorf("fresh install task_items = %d, legacy %d (err=%v), want 31, 0", total, legacy, err)
		}
	})

	t.Run("InstallUpgradedByFixedCopy", func(t *testing.T) {
		db := openLegacyTrackerDB(t)
		first, second := bootTwice(t, db)
		if len(first) != 0 || len(second) != 0 {
			t.Errorf("install upgraded by the copy step logged a recovery: %q, %q", first, second)
		}
		assertLegacyItemsCarried(t, db, "after two boots")
	})

	// Review point 1 (and re-review P1): a task_items that lacks the marker
	// columns (a drifted install) gets them from MigrateDB before either copy
	// step runs, so no start stops. Empty, the first-start copy takes the
	// legacy items; with a row made since, the recovery does.
	t.Run("EmptyTaskItemsWithoutMarkerColumns", func(t *testing.T) {
		db := openLegacyTrackerDB(t, driftedTaskItemsDDL)
		for run := 1; run <= 2; run++ {
			if err := database.MigrateDB(db); err != nil {
				t.Fatalf("boot %d MigrateDB on an empty task_items without legacy columns: %v", run, err)
			}
			database.SeedSampleData(db)
			assertLegacyItemsCarried(t, db, fmt.Sprintf("after boot %d", run))
		}
	})

	t.Run("NonEmptyTaskItemsWithoutMarkerColumns", func(t *testing.T) {
		db := openLegacyTrackerDB(t, driftedTaskItemsDDL, `INSERT INTO task_items (id, name) VALUES (1, 'Item Made Since')`)
		first, second := bootTwice(t, db)
		for _, col := range []string{"legacy_table", "legacy_id"} {
			if !columnExists(t, db, "task_items", col) {
				t.Errorf("task_items.%s was not added", col)
			}
		}
		want := []string{
			"student_tracker_items #1 -> #3 scope 3 student S001 type todo name Legacy Adhoc Homework",
			"tracker_items #1 -> #2 scope 1 student - type todo name Legacy Global Check",
		}
		if got := legacyTaskItemRows(t, db); joined(got) != joined(want) {
			t.Errorf("legacy task_items =\n%s\nwant\n%s", joined(got), joined(want))
		}
		if w := []string{"Recovered 2 legacy tracker item(s) into task_items"}; joined(first) != joined(w) || len(second) != 0 {
			t.Errorf("logs = %q then %q, want %q then none", first, second, w)
		}
	})

	// Review points 2 and 3: the step runs only when no task_items row has a
	// legacy marker. A row with only half a marker (legacy_id NULL) counts as
	// marked, so its legacy item is not appended a second time, and a legacy
	// row added after a correct upgrade is not picked up on every start.
	t.Run("PartlyMarkedInstallIsLeftAlone", func(t *testing.T) {
		db := openLegacyTrackerDB(t)
		bootTwice(t, db)
		for _, stmt := range []string{
			// An install the copy step upgraded on a build without the records.
			`DROP TABLE IF EXISTS migration_state`,
			`UPDATE task_items SET legacy_id = NULL WHERE legacy_table = 'tracker_items'`,
			`UPDATE task_items SET legacy_table = NULL WHERE legacy_table = 'student_tracker_items'`,
			`INSERT INTO tracker_items (id, name, requires_signoff, active, deleted) VALUES (2, 'Late Legacy Row', 0, 1, 0)`,
		} {
			if _, err := db.Exec(stmt); err != nil {
				t.Fatalf("%s: %v", stmt, err)
			}
		}
		before := tableDump(t, db, "task_items")
		first, second := bootTwice(t, db)
		if len(first) != 0 || len(second) != 0 {
			t.Errorf("a partly marked install logged a recovery: %q, %q", first, second)
		}
		if got := tableDump(t, db, "task_items"); joined(got) != joined(before) {
			t.Errorf("task_items of a partly marked install changed:\n%s\nwant\n%s", joined(got), joined(before))
		}
	})

	// Review point 4: a recovered item an admin hard-deleted stays deleted
	// after a restart.
	t.Run("HardDeletedRecoveredItemStaysDeleted", func(t *testing.T) {
		db := buggyUpgradedDB(t)
		bootTwice(t, db)
		if _, err := db.Exec(`DELETE FROM task_items WHERE legacy_table = 'tracker_items' AND legacy_id = 1`); err != nil {
			t.Fatalf("hard delete: %v", err)
		}
		first, second := bootTwice(t, db)
		if len(first) != 0 || len(second) != 0 {
			t.Errorf("restart after a hard delete logged a recovery: %q, %q", first, second)
		}
		want := []string{wantRecoveredItems[0], wantRecoveredItems[2]}
		if got := legacyTaskItemRows(t, db); joined(got) != joined(want) {
			t.Errorf("legacy task_items after hard delete and restart =\n%s\nwant\n%s", joined(got), joined(want))
		}
	})

	// Review point 5: a per-student legacy item whose student is not in
	// students is skipped and counted; one of an inactive student is kept.
	t.Run("UnknownStudentItemSkipped", func(t *testing.T) {
		db := buggyUpgradedDB(t,
			`INSERT INTO students (id, first_name, last_name, grade, active) VALUES ('S002', 'Student', 'Two', '10', 0)`,
			`INSERT INTO student_tracker_items (id, student_id, name, requires_signoff, active, deleted) VALUES
				(2, 'S999', 'Orphan Homework', 1, 1, 0),
				(3, 'S002', 'Inactive Student Homework', 0, 1, 0)`,
		)
		first, second := bootTwice(t, db)
		want := []string{
			wantRecoveredItems[0],
			"student_tracker_items #3 -> #35 scope 3 student S002 type task name Inactive Student Homework",
			wantRecoveredItems[1], wantRecoveredItems[2],
		}
		if got := legacyTaskItemRows(t, db); joined(got) != joined(want) {
			t.Errorf("legacy task_items =\n%s\nwant\n%s", joined(got), joined(want))
		}
		wantLog := []string{
			"Recovered 4 legacy tracker item(s) into task_items",
			"Skipped 1 legacy student tracker item(s) whose student is not in students",
		}
		if joined(first) != joined(wantLog) || len(second) != 0 {
			t.Errorf("logs = %q then %q, want %q then none", first, second, wantLog)
		}
	})

	// Re-review P2: with legacy per-student items and no student at all yet
	// (as during --rebuild-db, before the spreadsheet import), the global
	// items are recovered now and only the per-student items wait; a later
	// start, once students is filled, recovers them and writes their markers.
	t.Run("StudentItemsDeferredWhileStudentsEmpty", func(t *testing.T) {
		db := buggyUpgradedDB(t, `DELETE FROM students`)
		logged := captureLog(t, func() {
			if err := database.MigrateDB(db); err != nil {
				t.Fatalf("MigrateDB: %v", err)
			}
		})
		if !strings.Contains(logged, "Legacy student tracker item recovery deferred") || !strings.Contains(logged, "Recovered 2 legacy tracker item(s) into task_items") {
			t.Errorf("log with no students = %q, want the deferral line and 2 recovered", logged)
		}
		if got, want := legacyTaskItemRows(t, db), wantRecoveredItems[1:]; joined(got) != joined(want) {
			t.Errorf("legacy task_items with no students =\n%s\nwant\n%s", joined(got), joined(want))
		}
		if _, err := db.Exec(`INSERT INTO students (id, first_name, last_name, grade, active) VALUES ('S001', 'Student', 'One', '10', 1)`); err != nil {
			t.Fatalf("insert student: %v", err)
		}
		first, second := bootTwice(t, db)
		if got := legacyTaskItemRows(t, db); joined(got) != joined(wantRecoveredItems) {
			t.Errorf("legacy task_items after the students arrive =\n%s\nwant\n%s", joined(got), joined(wantRecoveredItems))
		}
		if want := []string{"Recovered 1 legacy tracker item(s) into task_items"}; joined(first) != joined(want) || len(second) != 0 {
			t.Errorf("logs after the students arrive = %q then %q, want %q then none", first, second, want)
		}
	})

	// Round 3: the completion of each legacy table is recorded in
	// migration_state; a recovered table is never looked at again. The sole
	// recovered per-student item, hard-deleted while a global marker remains,
	// stays deleted.
	t.Run("HardDeletedSoleStudentItemStaysDeleted", func(t *testing.T) {
		db := buggyUpgradedDB(t)
		bootTwice(t, db)
		if _, err := db.Exec(`DELETE FROM task_items WHERE legacy_table = 'student_tracker_items'`); err != nil {
			t.Fatalf("hard delete: %v", err)
		}
		first, second := bootTwice(t, db)
		if len(first) != 0 || len(second) != 0 {
			t.Errorf("restart after the hard delete logged a recovery: %q, %q", first, second)
		}
		if got, want := legacyTaskItemRows(t, db), wantRecoveredItems[1:]; joined(got) != joined(want) {
			t.Errorf("legacy task_items after hard delete and restart =\n%s\nwant\n%s", joined(got), joined(want))
		}
		assertLegacyRecords(t, db, "after the restarts")
	})

	// A per-student table whose every item has an unknown student is
	// recovered once (nothing appended, the skip logged once), then never
	// again.
	t.Run("AllOrphanStudentTableRunsOnce", func(t *testing.T) {
		db := buggyUpgradedDB(t, `UPDATE student_tracker_items SET student_id = 'S999'`)
		var skips []string
		for run := 1; run <= 3; run++ {
			logged := captureLog(t, func() {
				if err := database.MigrateDB(db); err != nil {
					t.Fatalf("boot %d MigrateDB: %v", run, err)
				}
				database.SeedSampleData(db)
			})
			for _, line := range strings.Split(logged, "\n") {
				if strings.HasPrefix(line, "Skipped ") {
					skips = append(skips, line)
				}
			}
		}
		want := []string{"Skipped 1 legacy student tracker item(s) whose student is not in students"}
		if joined(skips) != joined(want) {
			t.Errorf("skip lines over three starts = %q, want %q once", skips, want)
		}
		if got, want := legacyTaskItemRows(t, db), wantRecoveredItems[1:]; joined(got) != joined(want) {
			t.Errorf("legacy task_items =\n%s\nwant\n%s", joined(got), joined(want))
		}
		assertLegacyRecords(t, db, "after three starts")
	})

	// Adding the marker columns can fail (here: another connection holds
	// the write lock, so every ALTER gets SQLITE_BUSY, and addMissingColumns
	// ignores errors). Both copy steps are then skipped with one log line and
	// the start succeeds; the next start adds the columns and copies.
	t.Run("FailedAddColumnSkipsBothSteps", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "classgo.db")
		db, err := database.OpenDB(path)
		if err != nil {
			t.Fatalf("OpenDB: %v", err)
		}
		defer db.Close()
		captureLog(t, func() {
			if err := database.MigrateDB(db); err != nil {
				t.Fatalf("setup MigrateDB: %v", err)
			}
		})
		for _, stmt := range []string{
			`DROP TABLE task_items`,
			driftedTaskItemsDDL,
			`CREATE INDEX idx_task_items_scope ON task_items(scope)`,
			`CREATE INDEX idx_task_items_student ON task_items(student_id) WHERE student_id IS NOT NULL`,
			`CREATE INDEX idx_task_items_schedule ON task_items(schedule_id) WHERE schedule_id IS NOT NULL`,
			`CREATE INDEX idx_task_items_created_by ON task_items(created_by)`,
			`CREATE INDEX idx_task_items_group ON task_items(group_id) WHERE group_id IS NOT NULL`,
			`INSERT INTO students (id, first_name, last_name, grade, active) VALUES ('S001', 'Student', 'One', '10', 1)`,
			`INSERT INTO tracker_items (id, name, requires_signoff, active, deleted) VALUES (1, 'Legacy Global Check', 1, 1, 0)`,
			`INSERT INTO student_tracker_items (id, student_id, name, requires_signoff, active, deleted) VALUES (1, 'S001', 'Legacy Adhoc Homework', 1, 1, 0)`,
		} {
			if _, err := db.Exec(stmt); err != nil {
				t.Fatalf("setup %q: %v", stmt, err)
			}
		}

		locker, err := database.OpenDB(path)
		if err != nil {
			t.Fatalf("OpenDB locker: %v", err)
		}
		defer locker.Close()
		ctx := context.Background()
		conn, err := locker.Conn(ctx)
		if err != nil {
			t.Fatalf("locker conn: %v", err)
		}
		if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
			t.Fatalf("BEGIN IMMEDIATE: %v", err)
		}
		logged := captureLog(t, func() {
			if err := database.MigrateDB(db); err != nil {
				t.Errorf("MigrateDB while the ALTERs cannot apply: %v", err)
			}
		})
		if !strings.Contains(logged, "Legacy tracker item copy skipped this start: task_items has no legacy_table/legacy_id column") {
			t.Errorf("log while the ALTERs cannot apply = %q, want the skip line", logged)
		}
		if columnExists(t, db, "task_items", "legacy_table") {
			t.Fatalf("legacy_table was added although the write lock was held")
		}
		conn.ExecContext(ctx, `ROLLBACK`)
		conn.Close()

		if err := database.MigrateDB(db); err != nil {
			t.Fatalf("MigrateDB after the lock is gone: %v", err)
		}
		want := []string{
			"student_tracker_items #1 -> #2 scope 3 student S001 type todo name Legacy Adhoc Homework",
			"tracker_items #1 -> #1 scope 1 student - type todo name Legacy Global Check",
		}
		if got := legacyTaskItemRows(t, db); joined(got) != joined(want) {
			t.Errorf("legacy task_items after the lock is gone =\n%s\nwant\n%s", joined(got), joined(want))
		}
		assertLegacyRecords(t, db, "after the lock is gone")
	})

	// The copy step writes both records, so an install it upgraded never
	// enters the recovery, even if every marker is then cleared by hand. A
	// new install writes none and has no migration_state (its legacy tables
	// are empty, and a freshly migrated database keeps the same tables, all
	// empty, for a backup restore) and never recovers.
	t.Run("RecordsWrittenByCopyStepNotByFreshInstall", func(t *testing.T) {
		fresh, err := database.OpenDB(filepath.Join(t.TempDir(), "classgo.db"))
		if err != nil {
			t.Fatalf("OpenDB: %v", err)
		}
		defer fresh.Close()
		first, second := bootTwice(t, fresh)
		if len(first) != 0 || len(second) != 0 {
			t.Errorf("fresh install logged a recovery: %q, %q", first, second)
		}
		var n int
		if err := fresh.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = 'migration_state'`).Scan(&n); err != nil || n != 0 {
			t.Errorf("fresh install has migration_state (%d, err=%v), want no such table", n, err)
		}

		upgraded := openLegacyTrackerDB(t)
		captureLog(t, func() {
			if err := database.MigrateDB(upgraded); err != nil {
				t.Fatalf("MigrateDB: %v", err)
			}
			database.SeedSampleData(upgraded)
		})
		assertLegacyRecords(t, upgraded, "copy step after one start")
		if _, err := upgraded.Exec(`UPDATE task_items SET legacy_table = NULL, legacy_id = NULL`); err != nil {
			t.Fatalf("clear markers: %v", err)
		}
		first, second = bootTwice(t, upgraded)
		if len(first) != 0 || len(second) != 0 {
			t.Errorf("an install the copy step upgraded logged a recovery after its markers were cleared: %q, %q", first, second)
		}
		var total int
		if err := upgraded.QueryRow(`SELECT COUNT(*) FROM task_items`).Scan(&total); err != nil || total != 2 {
			t.Errorf("task_items count = %d (err=%v), want 2", total, err)
		}
	})

	// An install the copy step upgraded on a build without the records gets
	// them on its next start, without a recovery.
	t.Run("RecordsWrittenForCopyStepInstallWithoutThem", func(t *testing.T) {
		db := openLegacyTrackerDB(t)
		bootTwice(t, db)
		if _, err := db.Exec(`DROP TABLE migration_state`); err != nil {
			t.Fatalf("drop migration_state: %v", err)
		}
		first, second := bootTwice(t, db)
		if len(first) != 0 || len(second) != 0 {
			t.Errorf("logged a recovery: %q, %q", first, second)
		}
		assertLegacyRecords(t, db, "after two starts")
		assertLegacyItemsCarried(t, db, "after two starts")
	})
}

// assertLegacyRecords checks that both legacy records are in migration_state.
func assertLegacyRecords(t *testing.T, db *sql.DB, when string) {
	t.Helper()
	rows, err := db.Query(`SELECT key FROM migration_state WHERE done_at IS NOT NULL ORDER BY key`)
	if err != nil {
		t.Errorf("%s: query migration_state: %v", when, err)
		return
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatalf("scan migration_state: %v", err)
		}
		keys = append(keys, k)
	}
	want := []string{"legacy_recovery:student_tracker_items", "legacy_recovery:tracker_items"}
	if joined(keys) != joined(want) {
		t.Errorf("%s: migration_state keys = %q, want %q", when, keys, want)
	}
}

// driftedTaskItemsDDL is a task_items of the current schema without the
// legacy marker columns (legacy_table, legacy_id).
const driftedTaskItemsDDL = `CREATE TABLE task_items (
	id INTEGER PRIMARY KEY AUTOINCREMENT, scope INTEGER NOT NULL DEFAULT 1, schedule_id TEXT, student_id TEXT,
	type TEXT NOT NULL DEFAULT 'task', name TEXT NOT NULL, notes TEXT, start_date TEXT, end_date TEXT,
	priority TEXT NOT NULL DEFAULT 'medium', recurrence TEXT NOT NULL DEFAULT 'daily', category TEXT, criteria TEXT,
	group_id TEXT, group_order INTEGER, created_by TEXT NOT NULL DEFAULT 'admin', owner_type TEXT NOT NULL DEFAULT 'admin',
	completed INTEGER NOT NULL DEFAULT 0, completed_at TEXT, completed_by TEXT, active INTEGER NOT NULL DEFAULT 1,
	deleted INTEGER NOT NULL DEFAULT 0, deleted_at DATETIME, deleted_by TEXT,
	created_at DATETIME DEFAULT (datetime('now','localtime')), updated_at DATETIME DEFAULT (datetime('now','localtime')))`
