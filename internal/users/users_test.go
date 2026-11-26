package users_test

import (
	"database/sql"
	"errors"
	"os"
	"testing"

	"classgo/internal/database"
	"classgo/internal/users"
)

func setupDB(t *testing.T) *sql.DB {
	t.Helper()
	tmpFile, err := os.CreateTemp("", "users-test-*.db")
	if err != nil {
		t.Fatal(err)
	}
	tmpFile.Close()
	dbPath := tmpFile.Name()

	db, err := database.OpenDB(dbPath)
	if err != nil {
		os.Remove(dbPath)
		t.Fatal(err)
	}
	if err := database.MigrateDB(db); err != nil {
		db.Close()
		os.Remove(dbPath)
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Close()
		os.Remove(dbPath)
	})
	return db
}

func TestEnsure_CreatesAndIsIdempotent(t *testing.T) {
	db := setupDB(t)

	u, err := users.Ensure(db, "S001", "Alice", "alice@example.com", "hunter2")
	if err != nil {
		t.Fatalf("Ensure first call: %v", err)
	}
	if u.Username != "s001" {
		t.Errorf("Username = %q, want lowercased %q", u.Username, "s001")
	}
	if u.PasswordHash == "" {
		t.Error("PasswordHash empty")
	}
	originalHash := u.PasswordHash

	// Second call with a DIFFERENT password should not change anything —
	// Ensure is idempotent. Callers must use ResetPassword to overwrite.
	u2, err := users.Ensure(db, "S001", "Alice2", "different@example.com", "different-password")
	if err != nil {
		t.Fatalf("Ensure second call: %v", err)
	}
	if u2.PasswordHash != originalHash {
		t.Errorf("PasswordHash changed on idempotent re-Ensure: was %q, now %q", originalHash, u2.PasswordHash)
	}
	if u2.Nickname != "Alice" {
		t.Errorf("Nickname changed on re-Ensure: was %q, now %q", "Alice", u2.Nickname)
	}
}

func TestGet_VerifyPassword(t *testing.T) {
	db := setupDB(t)

	if _, err := users.Ensure(db, "T042", "Mr. Lee", "lee@example.com", "correct-horse"); err != nil {
		t.Fatalf("seed: %v", err)
	}

	u, err := users.Get(db, "T042")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if err := users.VerifyPassword(u, "correct-horse"); err != nil {
		t.Errorf("VerifyPassword with correct password failed: %v", err)
	}
	if err := users.VerifyPassword(u, "wrong-password"); err == nil {
		t.Error("VerifyPassword with wrong password unexpectedly succeeded")
	}
}

func TestGet_NotFound(t *testing.T) {
	db := setupDB(t)

	_, err := users.Get(db, "S999")
	if !errors.Is(err, users.ErrNotFound) {
		t.Errorf("expected ErrNotFound for missing user, got %v", err)
	}
}

func TestResetPassword(t *testing.T) {
	db := setupDB(t)

	if _, err := users.Ensure(db, "P010", "Parent", "p@example.com", "old"); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := users.ResetPassword(db, "P010", "new"); err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}
	u, _ := users.Get(db, "P010")
	if err := users.VerifyPassword(u, "old"); err == nil {
		t.Error("old password still valid after ResetPassword")
	}
	if err := users.VerifyPassword(u, "new"); err != nil {
		t.Errorf("new password rejected after ResetPassword: %v", err)
	}
}

func TestResetPassword_UnknownUser(t *testing.T) {
	db := setupDB(t)

	if err := users.ResetPassword(db, "ghost", "x"); !errors.Is(err, users.ErrNotFound) {
		t.Errorf("expected ErrNotFound for unknown user, got %v", err)
	}
}
