//go:build unix

package database_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"classgo/internal/database"
)

func checkMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s: mode %04o, want %04o", filepath.Base(path), got, want)
	}
}

// TestOpenDB_NewDatabaseAndSideFilesAreOwnerOnly: under the usual umask
// 022, a database created through OpenDB and the -journal, -wal and -shm
// files SQLite creates beside it are 0600.
func TestOpenDB_NewDatabaseAndSideFilesAreOwnerOnly(t *testing.T) {
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)

	dir := t.TempDir()
	path := filepath.Join(dir, "classgo.db")
	db, err := database.OpenDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := database.MigrateDB(db); err != nil {
		t.Fatal(err)
	}
	checkMode(t, path, 0o600)

	// Rollback journal: present while a write transaction is open.
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`CREATE TABLE perms_probe (x INTEGER)`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO perms_probe VALUES (1)`); err != nil {
		t.Fatal(err)
	}
	checkMode(t, path+"-journal", 0o600)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	// WAL mode: -wal and -shm.
	if _, err := db.Exec(`PRAGMA journal_mode=WAL`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO perms_probe VALUES (2)`); err != nil {
		t.Fatal(err)
	}
	checkMode(t, path+"-wal", 0o600)
	checkMode(t, path+"-shm", 0o600)
}
