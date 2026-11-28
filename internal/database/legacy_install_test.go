package database_test

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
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

// TestLegacyInstall_LegacyTrackerItemsMigration_PinnedBehavior pins current
// MigrateDB behavior when an old-schema classgo.db already contains rows in
// tracker_items and student_tracker_items.
func TestLegacyInstall_LegacyTrackerItemsMigration_PinnedBehavior(t *testing.T) {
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

		// Boot 2: idempotent because SeedSampleData populated task_items on Boot 1.
		if err := database.MigrateDB(db); err != nil {
			t.Fatalf("boot 2 MigrateDB: %v", err)
		}
		database.SeedSampleData(db)
		if n, err := database.MigrateUsersFromMemos(db, memosPath); err != nil || n != 0 {
			t.Fatalf("boot 2 MigrateUsersFromMemos = (%d, %v), want (0, nil)", n, err)
		}

		// Pinned current behavior: migrateToTaskItems ran before task_items was created on Boot 1,
		// and skipped on Boot 2 because SeedSampleData made task_items non-empty, so legacy_table rows = 0.
		var migratedLegacyCount int
		_ = db.QueryRow(`SELECT COUNT(*) FROM task_items WHERE legacy_table IS NOT NULL`).Scan(&migratedLegacyCount)
		if migratedLegacyCount != 0 {
			t.Errorf("pinned legacy_table count in task_items = %d, want 0", migratedLegacyCount)
		}
	})

	t.Run("DirectSecondMigrateDBWithoutSeedSampleData", func(t *testing.T) {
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

		// First MigrateDB succeeds and creates empty task_items at the end of schema execution.
		if err := database.MigrateDB(db); err != nil {
			t.Fatalf("first MigrateDB: %v", err)
		}
		var taskCount int
		_ = db.QueryRow(`SELECT COUNT(*) FROM task_items`).Scan(&taskCount)
		if taskCount != 0 {
			t.Errorf("pinned task_items count after first MigrateDB = %d, want 0", taskCount)
		}

		// Pinned current behavior: a second MigrateDB with empty task_items and non-empty
		// tracker_items enters migrateToTaskItems, recreates tracker_responses without due_date,
		// and errors when creating idx_tr_due_date.
		err = database.MigrateDB(db)
		if err == nil || !strings.Contains(err.Error(), "due_date") {
			t.Errorf("pinned second MigrateDB error = %v, want due_date index error", err)
		}
	})
}
