//go:build !windows

package backup_test

import (
	"bytes"
	"database/sql"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"classgo/internal/backup"
	"classgo/internal/database"
)

// withUmask022 runs the test body under the common default umask so the
// assertions prove the modes are set explicitly, not inherited.
func withUmask022(t *testing.T) {
	t.Helper()
	old := syscall.Umask(0o022)
	t.Cleanup(func() { syscall.Umask(old) })
}

func openMigrated(t *testing.T, dir string) map[string]*sql.DB {
	t.Helper()
	db, err := database.OpenDB(filepath.Join(dir, "perm.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.MigrateDB(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return map[string]*sql.DB{"classgo": db}
}

func modeOf(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	return info.Mode().Perm()
}

func TestBackupRun_NewDirAndFileAreOwnerOnly(t *testing.T) {
	withUmask022(t)
	tmp := t.TempDir()
	dbs := openMigrated(t, tmp)
	backupDir := filepath.Join(tmp, "nested", "backups")

	zipPath, err := backup.Run(backupDir, dbs)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := modeOf(t, backupDir); got != 0o700 {
		t.Errorf("backup dir mode = %04o, want 0700", got)
	}
	if got := modeOf(t, zipPath); got != 0o600 {
		t.Errorf("backup file mode = %04o, want 0600", got)
	}

	// RunOnShutdown goes through the same writer.
	backup.RunOnShutdown(backupDir, dbs)
	entries, _ := os.ReadDir(backupDir)
	for _, e := range entries {
		if got := modeOf(t, filepath.Join(backupDir, e.Name())); got != 0o600 {
			t.Errorf("%s mode = %04o, want 0600", e.Name(), got)
		}
	}
}

func TestBackupRun_TightensExistingOpenDirAndLogsOnce(t *testing.T) {
	withUmask022(t)
	tmp := t.TempDir()
	dbs := openMigrated(t, tmp)
	backupDir := filepath.Join(tmp, "backups")
	if err := os.Mkdir(backupDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(backupDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// A backup written by an older build, readable by others.
	old := filepath.Join(backupDir, "backup-2026-01-01_000000.zip")
	if err := os.WriteFile(old, []byte("PK"), 0o644); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	if _, err := backup.Run(backupDir, dbs); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := modeOf(t, backupDir); got != 0o700 {
		t.Errorf("existing backup dir mode = %04o, want 0700", got)
	}
	if got := modeOf(t, old); got != 0o600 {
		t.Errorf("pre-existing backup file mode = %04o, want 0600", got)
	}

	// Second run: no further notice.
	if _, err := backup.Run(backupDir, dbs); err != nil {
		t.Fatalf("Run 2: %v", err)
	}
	if n := strings.Count(buf.String(), "restricted backup directory"); n != 1 {
		t.Errorf("permission notice logged %d times, want 1; log:\n%s", n, buf.String())
	}
}
