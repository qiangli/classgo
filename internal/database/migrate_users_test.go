package database_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"classgo/internal/database"

	_ "modernc.org/sqlite"
)

// seedLegacyMemosDB writes a minimal memos_prod.db with `user` table rows
// matching the Memos 0.27.1 schema columns we read.
func seedLegacyMemosDB(t *testing.T, path string, rows [][4]string) {
	t.Helper()
	memDB, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open seed db: %v", err)
	}
	defer memDB.Close()
	_, err = memDB.Exec(`CREATE TABLE user (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT NOT NULL UNIQUE,
		password_hash TEXT NOT NULL,
		nickname TEXT NOT NULL DEFAULT '',
		email TEXT NOT NULL DEFAULT ''
	)`)
	if err != nil {
		t.Fatalf("create user table: %v", err)
	}
	for _, r := range rows {
		_, err = memDB.Exec(
			`INSERT INTO user (username, password_hash, nickname, email) VALUES (?, ?, ?, ?)`,
			r[0], r[1], r[2], r[3],
		)
		if err != nil {
			t.Fatalf("seed row: %v", err)
		}
	}
}

func TestMigrateUsersFromMemos_HappyPath(t *testing.T) {
	tmpDir := t.TempDir()
	classgoPath := filepath.Join(tmpDir, "classgo.db")
	memosPath := filepath.Join(tmpDir, "memos_prod.db")

	seedLegacyMemosDB(t, memosPath, [][4]string{
		{"s001", "hash-1", "Alice", "alice@example.com"},
		{"t042", "hash-2", "Mr. Lee", "lee@example.com"},
		{"P010", "hash-3", "", ""}, // mixed-case username should land lowercased
	})

	db, err := database.OpenDB(classgoPath)
	if err != nil {
		t.Fatalf("open classgo: %v", err)
	}
	defer db.Close()
	if err := database.MigrateDB(db); err != nil {
		t.Fatalf("migrate classgo: %v", err)
	}

	n, err := database.MigrateUsersFromMemos(db, memosPath)
	if err != nil {
		t.Fatalf("MigrateUsersFromMemos: %v", err)
	}
	if n != 3 {
		t.Errorf("imported = %d, want 3", n)
	}

	var count int
	db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	if count != 3 {
		t.Errorf("users count = %d, want 3", count)
	}

	var hash, nickname string
	db.QueryRow("SELECT password_hash, nickname FROM users WHERE username = 's001'").Scan(&hash, &nickname)
	if hash != "hash-1" || nickname != "Alice" {
		t.Errorf("row s001 = %q/%q, want hash-1/Alice", hash, nickname)
	}

	// mixed-case "P010" → lowercased "p010"
	var lowercased string
	db.QueryRow("SELECT username FROM users WHERE password_hash = 'hash-3'").Scan(&lowercased)
	if lowercased != "p010" {
		t.Errorf("uppercase username should land lowercased, got %q", lowercased)
	}
}

func TestMigrateUsersFromMemos_Idempotent(t *testing.T) {
	tmpDir := t.TempDir()
	classgoPath := filepath.Join(tmpDir, "classgo.db")
	memosPath := filepath.Join(tmpDir, "memos_prod.db")

	seedLegacyMemosDB(t, memosPath, [][4]string{
		{"s001", "hash-1", "Alice", "alice@example.com"},
	})

	db, _ := database.OpenDB(classgoPath)
	defer db.Close()
	database.MigrateDB(db)

	n1, _ := database.MigrateUsersFromMemos(db, memosPath)
	if n1 != 1 {
		t.Errorf("first run imported = %d, want 1", n1)
	}

	// Second invocation: users table is no longer empty, so it must skip.
	n2, err := database.MigrateUsersFromMemos(db, memosPath)
	if err != nil {
		t.Fatalf("second call errored: %v", err)
	}
	if n2 != 0 {
		t.Errorf("second run imported = %d, want 0 (idempotent)", n2)
	}
}

func TestMigrateUsersFromMemos_NoLegacyDB(t *testing.T) {
	tmpDir := t.TempDir()
	classgoPath := filepath.Join(tmpDir, "classgo.db")
	missingPath := filepath.Join(tmpDir, "nonexistent.db")

	db, _ := database.OpenDB(classgoPath)
	defer db.Close()
	database.MigrateDB(db)

	n, err := database.MigrateUsersFromMemos(db, missingPath)
	if err != nil {
		t.Errorf("expected nil error for missing legacy DB, got %v", err)
	}
	if n != 0 {
		t.Errorf("expected 0 imported with no legacy DB, got %d", n)
	}
}

func TestMigrateUsersFromMemos_SkipsEmptyPasswords(t *testing.T) {
	tmpDir := t.TempDir()
	classgoPath := filepath.Join(tmpDir, "classgo.db")
	memosPath := filepath.Join(tmpDir, "memos_prod.db")

	// The SELECT in MigrateUsersFromMemos filters `WHERE password_hash != ''`
	// so a user with no password (e.g. SSO-only stub row) is not imported.
	seedLegacyMemosDB(t, memosPath, [][4]string{
		{"s001", "hash-1", "Alice", ""},
		{"sso042", "", "SSO User", ""},
	})

	db, _ := database.OpenDB(classgoPath)
	defer db.Close()
	database.MigrateDB(db)

	n, _ := database.MigrateUsersFromMemos(db, memosPath)
	if n != 1 {
		t.Errorf("imported = %d, want 1 (sso042 should be skipped)", n)
	}
	var has int
	db.QueryRow("SELECT COUNT(*) FROM users WHERE username = 'sso042'").Scan(&has)
	if has != 0 {
		t.Errorf("sso042 should not have been imported")
	}

	// Manually check the file we expect to be intact (read-only open).
	if _, err := os.Stat(memosPath); err != nil {
		t.Errorf("legacy db file disappeared: %v", err)
	}
}
