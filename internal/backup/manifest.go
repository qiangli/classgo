package backup

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// ManifestName is the file name of the backup manifest. ClassGo keeps it
// next to its SQLite database (see main.go), not in the backup folder.
//
// The manifest lists every backup ClassGo itself wrote: file name, size,
// SHA-256 and time. Automatic restore at startup only uses a backup whose
// current contents still match its record, so a backup-*.zip that ClassGo
// did not write is never restored automatically.
//
// Trust limit: the manifest is a plain hash list, not a signature. It is
// only as trustworthy as the directory it lives in. Anyone who can write
// that directory can rewrite the manifest to bless any file. It sits next
// to classgo.db on purpose: whoever can write there can already change the
// database (and the credentials in it) directly, so the manifest adds no
// weaker point of trust. It does not protect against a writer of that
// directory; it protects the database from a writer of the backup folder
// alone.
const ManifestName = "backup-manifest.json"

const manifestMode os.FileMode = 0o600

// ManifestEntry records one backup ClassGo wrote.
type ManifestEntry struct {
	File      string    `json:"file"`
	Size      int64     `json:"size"`
	SHA256    string    `json:"sha256"`
	CreatedAt time.Time `json:"created_at"`
}

// Manifest is the on-disk record of backups ClassGo wrote.
type Manifest struct {
	Version int             `json:"version"`
	Backups []ManifestEntry `json:"backups"`
}

var manifestMu sync.Mutex

// Test hooks (nil outside tests): called right after a backup is written
// and right after a backup is verified for automatic restore.
var (
	testHookAfterWrite  func(path string)
	testHookAfterVerify func(path string)
	// testHookBeforeManifestUpdate runs while a record is being added,
	// standing in for another process updating the manifest meanwhile.
	testHookBeforeManifestUpdate func()
)

// LoadManifest reads the manifest at path. The bool reports whether the
// file exists; a missing file is not an error and yields an empty manifest.
func LoadManifest(path string) (*Manifest, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &Manifest{Version: 1}, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, true, fmt.Errorf("parse %s: %w", path, err)
	}
	return &m, true, nil
}

func (m *Manifest) lookup(name string) (ManifestEntry, bool) {
	for i := len(m.Backups) - 1; i >= 0; i-- {
		if m.Backups[i].File == name {
			return m.Backups[i], true
		}
	}
	return ManifestEntry{}, false
}

// recordBackup adds a record for the backup at zipPath, with the SHA-256
// and size computed while classgo wrote it (never re-read from the path),
// to the manifest at manifestPath. The manifest is replaced atomically,
// mode 0600.
func recordBackup(manifestPath, zipPath, sum string, size int64) error {
	manifestMu.Lock()
	defer manifestMu.Unlock()

	if testHookBeforeManifestUpdate != nil {
		testHookBeforeManifestUpdate()
	}
	return writeManifestMerged(manifestPath, filepath.Dir(zipPath), ManifestEntry{
		File:      filepath.Base(zipPath),
		Size:      size,
		SHA256:    sum,
		CreatedAt: time.Now(),
	})
}

// writeManifestMerged writes the manifest with add included. The temp file
// is created first (os.CreateTemp: O_CREATE|O_EXCL, 0600); the current
// manifest is then re-read just before the rename and merged by file name,
// so a record another writer added in the meantime is kept. Records whose
// file is gone from backupDir are dropped.
//
// Residual: there is no cross-process lock. Two classgo processes sharing a
// database location (not a supported setup) can still race between the
// re-read and the rename, and one record can be lost; that backup is then
// only restorable by hand. The in-process mutex covers one process.
func writeManifestMerged(path, backupDir string, add ManifestEntry) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".backup-manifest-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(manifestMode); err != nil {
		tmp.Close()
		return err
	}

	cur, _, err := LoadManifest(path)
	if err != nil {
		// An unreadable manifest must not block new backups; start a
		// fresh one. Older backups then need a deliberate restore.
		log.Printf("Backup: manifest %s unreadable (%v); starting a new one", path, err)
		cur = &Manifest{Version: 1}
	}
	m := &Manifest{Version: 1}
	seen := map[string]bool{add.File: true}
	for _, e := range cur.Backups {
		if seen[e.File] {
			continue
		}
		if _, err := os.Lstat(filepath.Join(backupDir, e.File)); err != nil {
			continue
		}
		seen[e.File] = true
		m.Backups = append(m.Backups, e)
	}
	m.Backups = append(m.Backups, add)

	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// maxAutoRestoreSize caps how much of a backup is read into memory for an
// automatic restore: 512 MiB. Backups are CSV in a ZIP and are normally far
// smaller. Known limit: a valid backup larger than this is not restored
// automatically; it is skipped with a log line and needs the manual restore
// in docs/backup-and-sharing.md.
const maxAutoRestoreSize = 512 << 20

// readVerified opens path once and returns its bytes only if their size and
// SHA-256 match rec. The open file is Stat'ed first: if its size is not the
// recorded size it is rejected before anything is allocated. Then exactly
// the recorded size is read through a LimitReader of size+1, so a file that
// grows in the meantime shows up as one extra byte and is a mismatch.
func readVerified(path string, rec ManifestEntry) ([]byte, error) {
	if rec.Size < 0 || rec.Size > maxAutoRestoreSize {
		return nil, fmt.Errorf("recorded size %d is outside the %d-byte (512 MiB) automatic restore limit", rec.Size, maxAutoRestoreSize)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read it: %w", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("cannot read it: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file")
	}
	if info.Size() != rec.Size {
		return nil, fmt.Errorf("contents do not match its manifest record (size %d, recorded %d; not read)", info.Size(), rec.Size)
	}
	data, err := io.ReadAll(io.LimitReader(f, rec.Size+1))
	if err != nil {
		return nil, fmt.Errorf("cannot read it: %w", err)
	}
	if int64(len(data)) != rec.Size {
		return nil, fmt.Errorf("contents do not match its manifest record (read %d bytes, recorded %d)", len(data), rec.Size)
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != rec.SHA256 {
		return nil, fmt.Errorf("contents do not match its manifest record (SHA-256 differs)")
	}
	return data, nil
}

// RunRecorded writes a backup like Run and records it in the manifest at
// manifestPath, so a later automatic restore may use it. A failure to
// update the manifest is logged; the backup itself is kept.
func RunRecorded(backupDir, manifestPath string, databases map[string]*sql.DB) (string, error) {
	zipPath, sum, size, err := writeBackup(backupDir, databases)
	if err != nil {
		return zipPath, err
	}
	if testHookAfterWrite != nil {
		testHookAfterWrite(zipPath)
	}
	if err := recordBackup(manifestPath, zipPath, sum, size); err != nil {
		log.Printf("Backup: could not record %s in manifest %s: %v", filepath.Base(zipPath), manifestPath, err)
	}
	return zipPath, nil
}

// RunOnShutdownRecorded is RunOnShutdown with the backup recorded in the
// manifest.
func RunOnShutdownRecorded(backupDir, manifestPath string, databases map[string]*sql.DB) {
	log.Println("Backup: creating shutdown backup...")
	path, err := RunRecorded(backupDir, manifestPath, databases)
	if err != nil {
		log.Printf("Backup: shutdown backup failed: %v", err)
		return
	}
	log.Printf("Backup: shutdown backup saved to %s", path)
}

// RestoreRecorded is the automatic (startup) restore. It walks backup-*.zip
// files in backupDir from newest to oldest and restores from the first one
// whose size and SHA-256 match its manifest record. Files that are not
// recorded, or whose contents no longer match, are skipped and logged, and
// are never restored by this function. With no manifest at all nothing is
// restored. Returns the backup used ("" if none), tables restored, error.
func RestoreRecorded(backupDir, manifestPath string, databases map[string]*sql.DB) (string, int, error) {
	candidates, err := listBackups(backupDir)
	if err != nil || len(candidates) == 0 {
		return "", 0, nil // no backups found — not an error
	}

	manifestMu.Lock()
	m, exists, err := LoadManifest(manifestPath)
	manifestMu.Unlock()
	if err != nil {
		log.Printf("Backup: automatic restore skipped: manifest %s unreadable: %v", manifestPath, err)
		m = &Manifest{Version: 1}
	} else if !exists {
		log.Printf("Backup: no backup manifest at %s; only backups recorded there are restored automatically", manifestPath)
	}

	unrecorded := 0
	for _, path := range candidates {
		name := filepath.Base(path)
		rec, ok := m.lookup(name)
		if !ok {
			if unrecorded == 0 {
				log.Printf("Backup: skipped %s for automatic restore: not recorded in %s. "+
					"To restore it deliberately, follow \"Restoring a backup manually\" in docs/backup-and-sharing.md", path, manifestPath)
			}
			unrecorded++
			continue
		}
		// Read the file once, verify those bytes, and restore from the
		// same bytes: the file is never reopened by name after checking.
		data, err := readVerified(path, rec)
		if err != nil {
			log.Printf("Backup: skipped %s for automatic restore: %v. "+
				"To restore it deliberately, follow \"Restoring a backup manually\" in docs/backup-and-sharing.md", path, err)
			continue
		}
		if unrecorded > 1 {
			log.Printf("Backup: %d unrecorded backup file(s) newer than %s were skipped", unrecorded, name)
		}
		if testHookAfterVerify != nil {
			testHookAfterVerify(path)
		}
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return path, 0, fmt.Errorf("open backup: %w", err)
		}
		log.Printf("Backup: automatic restore using recorded backup %s", name)
		restored, err := restoreZip(zr, databases)
		return path, restored, err
	}
	if unrecorded > 1 {
		log.Printf("Backup: %d unrecorded backup file(s) skipped in total; nothing restored automatically", unrecorded)
	}
	return "", 0, nil
}

// listBackups returns regular backup-*.zip files in dir, newest name first.
func listBackups(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() && isBackupName(e.Name()) {
			names = append(names, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	paths := make([]string, len(names))
	for i, n := range names {
		paths[i] = filepath.Join(dir, n)
	}
	return paths, nil
}
