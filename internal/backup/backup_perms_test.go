//go:build !windows

package backup_test

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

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

// TestBackupRun_DoesNotWriteThroughPlantedSymlink: a symlink sitting at the
// backup's (predictable) file name must be replaced, never written through.
func TestBackupRun_DoesNotWriteThroughPlantedSymlink(t *testing.T) {
	withUmask022(t)
	tmp := t.TempDir()
	dbs := openMigrated(t, tmp)
	backupDir := filepath.Join(tmp, "backups")
	if err := os.Mkdir(backupDir, 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(tmp, "precious.db")
	const original = "do not overwrite"
	if err := os.WriteFile(target, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	// Cover the names of the next few seconds.
	now := time.Now()
	for i := 0; i < 4; i++ {
		name := fmt.Sprintf("backup-%s.zip", now.Add(time.Duration(i)*time.Second).Format("2006-01-02_150405"))
		if err := os.Symlink(target, filepath.Join(backupDir, name)); err != nil {
			t.Fatal(err)
		}
	}

	zipPath, err := backup.Run(backupDir, dbs)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got, _ := os.ReadFile(target); string(got) != original {
		t.Fatalf("symlink target was overwritten (%d bytes)", len(got))
	}
	info, err := os.Lstat(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 {
		t.Errorf("backup at %s: mode %v, want a regular 0600 file", zipPath, info.Mode())
	}
	if _, err := zip.OpenReader(zipPath); err != nil {
		t.Errorf("backup is not a readable zip: %v", err)
	}
	// No temp files left behind.
	entries, _ := os.ReadDir(backupDir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("temp file left behind: %s", e.Name())
		}
	}
}

func TestBackupRun_TightensOldBackupsInAlreadyPrivateDir(t *testing.T) {
	withUmask022(t)
	tmp := t.TempDir()
	dbs := openMigrated(t, tmp)
	backupDir := filepath.Join(tmp, "backups")
	if err := os.Mkdir(backupDir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(backupDir, "backup-2026-01-01_000000.zip")
	if err := os.WriteFile(old, []byte("PK"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(old, 0o644); err != nil {
		t.Fatal(err)
	}
	// A symlink with a backup name must be skipped, and its target untouched.
	outside := filepath.Join(tmp, "outside.txt")
	os.WriteFile(outside, []byte("x"), 0o644)
	os.Chmod(outside, 0o644)
	if err := os.Symlink(outside, filepath.Join(backupDir, "backup-2026-01-02_000000.zip")); err != nil {
		t.Fatal(err)
	}

	if _, err := backup.Run(backupDir, dbs); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := modeOf(t, old); got != 0o600 {
		t.Errorf("older backup in a 0700 dir: mode %04o, want 0600", got)
	}
	if got := modeOf(t, outside); got != 0o644 {
		t.Errorf("symlink target mode changed to %04o", got)
	}
}

func TestBackupRun_SymlinkedBackupDirIsLeftAloneWithOneWarning(t *testing.T) {
	withUmask022(t)
	tmp := t.TempDir()
	dbs := openMigrated(t, tmp)
	shared := filepath.Join(tmp, "shared")
	if err := os.Mkdir(shared, 0o755); err != nil {
		t.Fatal(err)
	}
	os.Chmod(shared, 0o755)
	backupDir := filepath.Join(tmp, "backups")
	if err := os.Symlink(shared, backupDir); err != nil {
		t.Fatal(err)
	}
	buf := captureLog(t)

	for i := 0; i < 2; i++ {
		p, err := backup.Run(backupDir, dbs)
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if got := modeOf(t, p); got != 0o600 {
			t.Errorf("backup file mode = %04o, want 0600", got)
		}
	}
	if got := modeOf(t, shared); got != 0o755 {
		t.Errorf("symlinked dir target chmodded to %04o, want left at 0755", got)
	}
	if n := strings.Count(buf.String(), "treated as shared"); n != 1 {
		t.Errorf("shared-dir warning logged %d times, want 1; log:\n%s", n, buf.String())
	}
}

func TestBackupRun_DirNotOwnedByUserIsLeftAloneWithOneWarning(t *testing.T) {
	withUmask022(t)
	tmp := t.TempDir()
	dbs := openMigrated(t, tmp)
	backupDir := filepath.Join(tmp, "backups")
	if err := os.Mkdir(backupDir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.Chmod(backupDir, 0o755)
	defer backup.SetOwnershipCheck(func(os.FileInfo) bool { return false })()
	buf := captureLog(t)

	for i := 0; i < 2; i++ {
		p, err := backup.Run(backupDir, dbs)
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if got := modeOf(t, p); got != 0o600 {
			t.Errorf("backup file mode = %04o, want 0600", got)
		}
	}
	if got := modeOf(t, backupDir); got != 0o755 {
		t.Errorf("foreign-owned dir chmodded to %04o, want left at 0755", got)
	}
	if n := strings.Count(buf.String(), "treated as shared"); n != 1 {
		t.Errorf("shared-dir warning logged %d times, want 1; log:\n%s", n, buf.String())
	}
}
