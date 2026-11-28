//go:build !windows

package backup_test

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"classgo/internal/backup"
)

// writeForeignBackup writes a backup-shaped ZIP that classgo did not
// produce, holding one users row.
func writeForeignBackup(t *testing.T, path, username string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("classgo/users.csv")
	if err != nil {
		t.Fatal(err)
	}
	w.Write([]byte("username,password_hash,nickname,email\n" + username + ",$2a$10$abcdefghijklmnopqrstuv,x,x@example.test\n"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &buf
}

func countUsers(t *testing.T, db *sql.DB, username string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users WHERE username = ?`, username).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRunRecorded_WritesOwnerOnlyManifestMatchingFile(t *testing.T) {
	withUmask022(t)
	tmp := t.TempDir()
	dbs := openMigrated(t, tmp)
	manifestPath := filepath.Join(tmp, "state", backup.ManifestName)

	zipPath, err := backup.RunRecorded(filepath.Join(tmp, "backups"), manifestPath, dbs)
	if err != nil {
		t.Fatalf("RunRecorded: %v", err)
	}
	if got := modeOf(t, manifestPath); got != 0o600 {
		t.Errorf("manifest mode = %04o, want 0600", got)
	}
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var m backup.Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("manifest json: %v", err)
	}
	if len(m.Backups) != 1 || m.Backups[0].File != filepath.Base(zipPath) {
		t.Fatalf("manifest entries = %+v, want one for %s", m.Backups, filepath.Base(zipPath))
	}
	info, _ := os.Stat(zipPath)
	if m.Backups[0].Size != info.Size() || len(m.Backups[0].SHA256) != 64 || m.Backups[0].CreatedAt.IsZero() {
		t.Errorf("entry incomplete: %+v (file size %d)", m.Backups[0], info.Size())
	}
}

func TestRestoreRecorded_UsesRecordedBackupAndSkipsUnrecorded(t *testing.T) {
	tmp := t.TempDir()
	dbs := openMigrated(t, tmp)
	db := dbs["classgo"]
	backupDir := filepath.Join(tmp, "backups")
	manifestPath := filepath.Join(tmp, backup.ManifestName)

	if _, err := db.Exec(`INSERT INTO rooms (id, name, capacity, deleted) VALUES ('R01', 'Room One', 8, 0)`); err != nil {
		t.Fatal(err)
	}
	recorded, err := backup.RunRecorded(backupDir, manifestPath, dbs)
	if err != nil {
		t.Fatal(err)
	}
	// Newer-sorting file that classgo never wrote.
	planted := filepath.Join(backupDir, "backup-zzzz.zip")
	writeForeignBackup(t, planted, "zz-unrecorded")

	db.Exec(`DELETE FROM rooms`)
	buf := captureLog(t)
	used, restored, err := backup.RestoreRecorded(backupDir, manifestPath, dbs)
	if err != nil {
		t.Fatalf("RestoreRecorded: %v", err)
	}
	if used != recorded || restored < 1 {
		t.Errorf("used %q (%d tables), want recorded %q", used, restored, recorded)
	}
	if countUsers(t, db, "zz-unrecorded") != 0 {
		t.Error("users row from an unrecorded backup was restored")
	}
	var rooms int
	db.QueryRow(`SELECT COUNT(*) FROM rooms`).Scan(&rooms)
	if rooms != 1 {
		t.Errorf("rooms = %d, want 1 from recorded backup", rooms)
	}
	if !strings.Contains(buf.String(), "skipped "+planted) {
		t.Errorf("no skip line for %s; log:\n%s", planted, buf.String())
	}
}

func TestRestoreRecorded_SkipsRecordedFileWhoseContentsChanged(t *testing.T) {
	tmp := t.TempDir()
	dbs := openMigrated(t, tmp)
	db := dbs["classgo"]
	backupDir := filepath.Join(tmp, "backups")
	manifestPath := filepath.Join(tmp, backup.ManifestName)

	recorded, err := backup.RunRecorded(backupDir, manifestPath, dbs)
	if err != nil {
		t.Fatal(err)
	}
	// Same name, different contents.
	writeForeignBackup(t, recorded, "zz-changed")

	buf := captureLog(t)
	used, restored, err := backup.RestoreRecorded(backupDir, manifestPath, dbs)
	if err != nil || used != "" || restored != 0 {
		t.Fatalf("RestoreRecorded = (%q, %d, %v), want nothing restored", used, restored, err)
	}
	if countUsers(t, db, "zz-changed") != 0 {
		t.Error("users row from a changed backup was restored")
	}
	if !strings.Contains(buf.String(), "do not match its manifest record") {
		t.Errorf("no mismatch line; log:\n%s", buf.String())
	}
}

func TestRestoreRecorded_NoManifestRestoresNothingAndSaysHow(t *testing.T) {
	tmp := t.TempDir()
	dbs := openMigrated(t, tmp)
	db := dbs["classgo"]
	backupDir := filepath.Join(tmp, "backups")
	os.MkdirAll(backupDir, 0o700)
	// An existing install: backups on disk, no manifest yet.
	older := filepath.Join(backupDir, "backup-2026-01-01_000000.zip")
	writeForeignBackup(t, older, "zz-old")
	newest := filepath.Join(backupDir, "backup-2026-02-01_000000.zip")
	writeForeignBackup(t, newest, "zz-new")

	buf := captureLog(t)
	used, restored, err := backup.RestoreRecorded(backupDir, filepath.Join(tmp, backup.ManifestName), dbs)
	if err != nil || used != "" || restored != 0 {
		t.Fatalf("RestoreRecorded = (%q, %d, %v), want nothing restored", used, restored, err)
	}
	if countUsers(t, db, "zz-new")+countUsers(t, db, "zz-old") != 0 {
		t.Error("an unrecorded backup was restored with no manifest")
	}
	out := buf.String()
	if !strings.Contains(out, "skipped "+newest) || !strings.Contains(out, "docs/backup-and-sharing.md") {
		t.Errorf("want a skip line naming %s and the manual restore doc; log:\n%s", newest, out)
	}
}

// TestRestoreRecorded_RestoresTheBytesItVerified: replacing the file after
// it was verified must not change what is restored.
func TestRestoreRecorded_RestoresTheBytesItVerified(t *testing.T) {
	tmp := t.TempDir()
	dbs := openMigrated(t, tmp)
	db := dbs["classgo"]
	backupDir := filepath.Join(tmp, "backups")
	manifestPath := filepath.Join(tmp, backup.ManifestName)
	db.Exec(`INSERT INTO rooms (id, name, capacity, deleted) VALUES ('R01', 'Room One', 8, 0)`)
	recorded, err := backup.RunRecorded(backupDir, manifestPath, dbs)
	if err != nil {
		t.Fatal(err)
	}
	db.Exec(`DELETE FROM rooms`)

	defer backup.SetHooks(nil, func(path string) {
		writeForeignBackup(t, path, "zz-swapped")
	})()
	used, _, err := backup.RestoreRecorded(backupDir, manifestPath, dbs)
	if err != nil || used != recorded {
		t.Fatalf("RestoreRecorded = (%q, %v), want %q", used, err, recorded)
	}
	if countUsers(t, db, "zz-swapped") != 0 {
		t.Error("restored contents that replaced the file after verification")
	}
	var rooms int
	db.QueryRow(`SELECT COUNT(*) FROM rooms`).Scan(&rooms)
	if rooms != 1 {
		t.Errorf("rooms = %d, want 1 from the verified backup", rooms)
	}
}

// TestRunRecorded_RecordsTheBytesItWrote: the manifest records the hash of
// what classgo wrote, not of whatever is at the path afterwards.
func TestRunRecorded_RecordsTheBytesItWrote(t *testing.T) {
	tmp := t.TempDir()
	dbs := openMigrated(t, tmp)
	db := dbs["classgo"]
	backupDir := filepath.Join(tmp, "backups")
	manifestPath := filepath.Join(tmp, backup.ManifestName)

	restore := backup.SetHooks(func(path string) {
		writeForeignBackup(t, path, "zz-swapped")
	}, nil)
	if _, err := backup.RunRecorded(backupDir, manifestPath, dbs); err != nil {
		t.Fatal(err)
	}
	restore()

	used, restored, err := backup.RestoreRecorded(backupDir, manifestPath, dbs)
	if err != nil || used != "" || restored != 0 {
		t.Errorf("RestoreRecorded = (%q, %d, %v), want the replaced file skipped", used, restored, err)
	}
	if countUsers(t, db, "zz-swapped") != 0 {
		t.Error("a file replaced after writing was recorded and restored")
	}
}

// TestRunRecorded_KeepsRecordAddedMeanwhile: a record another writer adds to
// the manifest while this one is adding its own must survive.
func TestRunRecorded_KeepsRecordAddedMeanwhile(t *testing.T) {
	tmp := t.TempDir()
	dbs := openMigrated(t, tmp)
	backupDir := filepath.Join(tmp, "backups")
	manifestPath := filepath.Join(tmp, backup.ManifestName)
	if _, err := backup.RunRecorded(backupDir, manifestPath, dbs); err != nil {
		t.Fatal(err)
	}

	other := "backup-2026-01-01_000000.zip"
	defer backup.SetBeforeManifestUpdateHook(func() {
		os.WriteFile(filepath.Join(backupDir, other), []byte("PK"), 0o600)
		m, _, err := backup.LoadManifest(manifestPath)
		if err != nil {
			t.Fatal(err)
		}
		m.Backups = append(m.Backups, backup.ManifestEntry{File: other, Size: 2, SHA256: strings.Repeat("0", 64)})
		data, _ := json.Marshal(m)
		os.WriteFile(manifestPath, data, 0o600)
	})()
	if _, err := backup.RunRecorded(backupDir, manifestPath, dbs); err != nil {
		t.Fatal(err)
	}

	m, _, err := backup.LoadManifest(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, e := range m.Backups {
		names[e.File] = true
	}
	if !names[other] {
		t.Errorf("record added meanwhile was lost; manifest has %v", names)
	}
}

// TestRestoreRecorded_SizeMismatchSkipsWithoutReading: a recorded backup
// replaced by a much larger file is skipped on its size alone, before its
// contents are read into memory.
func TestRestoreRecorded_SizeMismatchSkipsWithoutReading(t *testing.T) {
	tmp := t.TempDir()
	dbs := openMigrated(t, tmp)
	backupDir := filepath.Join(tmp, "backups")
	manifestPath := filepath.Join(tmp, backup.ManifestName)
	recorded, err := backup.RunRecorded(backupDir, manifestPath, dbs)
	if err != nil {
		t.Fatal(err)
	}
	// Grow it (sparse) far beyond the recorded size.
	if err := os.Truncate(recorded, 600<<20); err != nil {
		t.Fatal(err)
	}

	buf := captureLog(t)
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	used, restored, err := backup.RestoreRecorded(backupDir, manifestPath, dbs)
	runtime.ReadMemStats(&after)
	if err != nil || used != "" || restored != 0 {
		t.Fatalf("RestoreRecorded = (%q, %d, %v), want the grown file skipped", used, restored, err)
	}
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 32<<20 {
		t.Errorf("allocated %d MiB while skipping a size-mismatched backup", grew>>20)
	}
	if !strings.Contains(buf.String(), "; not read)") {
		t.Errorf("no size-mismatch skip line; log:\n%s", buf.String())
	}
}
