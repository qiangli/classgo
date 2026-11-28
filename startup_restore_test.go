package main

import (
	"archive/zip"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"classgo/internal/backup"
	"classgo/internal/database"
)

// TestStartupAutoRestore_OnlyFromRecordedBackup covers the startup path in
// main(): with attendance empty, a backup-*.zip that classgo did not record
// is not restored, even when it sorts last; the recorded one is used.
func TestStartupAutoRestore_OnlyFromRecordedBackup(t *testing.T) {
	tmp := t.TempDir()
	db, err := database.OpenDB(filepath.Join(tmp, "classgo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.MigrateDB(db); err != nil {
		t.Fatal(err)
	}
	backupDir := filepath.Join(tmp, "backups")
	manifestPath := filepath.Join(tmp, backup.ManifestName)
	dbs := map[string]*sql.DB{"classgo": db}

	db.Exec(`INSERT INTO rooms (id, name, capacity, deleted) VALUES ('R01', 'Room One', 8, 0)`)
	recorded, err := backup.RunRecorded(backupDir, manifestPath, dbs)
	if err != nil {
		t.Fatal(err)
	}

	planted := filepath.Join(backupDir, "backup-zzzz.zip")
	f, err := os.Create(planted)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, _ := zw.Create("classgo/users.csv")
	w.Write([]byte("username,password_hash,nickname,email\nzz-unrecorded,$2a$10$abcdefghijklmnopqrstuv,x,x@example.test\n"))
	zw.Close()
	f.Close()

	db.Exec(`DELETE FROM rooms`)
	db.Exec(`DELETE FROM attendance`)

	used, _ := autoRestoreIfEmpty(db, backupDir, manifestPath)
	if used != recorded {
		t.Errorf("startup restore used %q, want recorded %q", used, recorded)
	}
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM users WHERE username = 'zz-unrecorded'`).Scan(&n)
	if n != 0 {
		t.Error("startup restore loaded users from an unrecorded backup")
	}
	var rooms int
	db.QueryRow(`SELECT COUNT(*) FROM rooms`).Scan(&rooms)
	if rooms != 1 {
		t.Errorf("rooms = %d, want 1 from the recorded backup", rooms)
	}
}
