package backup

import (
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

// recordBackup hashes the finished backup at zipPath and appends it to the
// manifest at manifestPath. Records whose file is gone from the backup
// folder are dropped. The manifest is replaced atomically and is 0600.
func recordBackup(manifestPath, zipPath string) error {
	sum, size, err := hashFile(zipPath)
	if err != nil {
		return err
	}

	manifestMu.Lock()
	defer manifestMu.Unlock()

	m, _, err := LoadManifest(manifestPath)
	if err != nil {
		// An unreadable manifest must not block new backups; start a
		// fresh one. Older backups then need a deliberate restore.
		log.Printf("Backup: manifest %s unreadable (%v); starting a new one", manifestPath, err)
		m = &Manifest{Version: 1}
	}
	backupDir := filepath.Dir(zipPath)
	name := filepath.Base(zipPath)
	kept := m.Backups[:0]
	for _, e := range m.Backups {
		if e.File == name {
			continue
		}
		if _, err := os.Stat(filepath.Join(backupDir, e.File)); err != nil {
			continue
		}
		kept = append(kept, e)
	}
	m.Version = 1
	m.Backups = append(kept, ManifestEntry{
		File:      name,
		Size:      size,
		SHA256:    sum,
		CreatedAt: time.Now(),
	})
	return writeManifest(manifestPath, m)
}

func writeManifest(path string, m *Manifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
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

func hashFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// RunRecorded writes a backup like Run and records it in the manifest at
// manifestPath, so a later automatic restore may use it. A failure to
// update the manifest is logged; the backup itself is kept.
func RunRecorded(backupDir, manifestPath string, databases map[string]*sql.DB) (string, error) {
	zipPath, err := Run(backupDir, databases)
	if err != nil {
		return zipPath, err
	}
	if err := recordBackup(manifestPath, zipPath); err != nil {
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
		sum, size, err := hashFile(path)
		if err != nil {
			log.Printf("Backup: skipped %s for automatic restore: cannot read it: %v", path, err)
			continue
		}
		if size != rec.Size || sum != rec.SHA256 {
			log.Printf("Backup: skipped %s for automatic restore: contents do not match its manifest record "+
				"(size %d, recorded %d). To restore it deliberately, follow \"Restoring a backup manually\" in docs/backup-and-sharing.md",
				path, size, rec.Size)
			continue
		}
		if unrecorded > 1 {
			log.Printf("Backup: %d unrecorded backup file(s) newer than %s were skipped", unrecorded, name)
		}
		log.Printf("Backup: automatic restore using recorded backup %s", name)
		restored, err := restoreFrom(path, databases)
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
