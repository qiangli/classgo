package backup

import (
	"archive/zip"
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Backups hold every table, including the users table with password
// hashes, so they are written owner-only: the directory is 0700 and each
// file is 0600, whatever the process umask.
const (
	backupDirMode  os.FileMode = 0o700
	backupFileMode os.FileMode = 0o600
)

// dirNotices remembers which once-per-directory notices were logged.
var dirNotices sync.Map

func noticeOnce(kind, dir string) bool {
	_, seen := dirNotices.LoadOrStore(kind+"\x00"+dir, true)
	return !seen
}

// isOwnedByCurrentUser reports whether info belongs to the process user
// (always true where the platform has no uid, e.g. Windows). A variable so
// tests can stand in a foreign owner.
var isOwnedByCurrentUser = ownedByCurrentUser

// ensurePrivateDir creates dir as 0700 and keeps it and its backups
// owner-only:
//   - a group- or other-accessible directory is narrowed to 0700 (logged
//     once per directory);
//   - existing regular backup-*.zip files open to group or other are set to
//     0600 on every call; symlinks are skipped (Lstat), never followed.
//
// If dir is itself a symlink, or is not owned by the current user, it is
// treated as shared: nothing in it is chmodded and one warning is logged.
// New backup files are still created 0600 either way.
func ensurePrivateDir(dir string) error {
	dir = filepath.Clean(dir)
	if err := os.MkdirAll(dir, backupDirMode); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !isOwnedByCurrentUser(info) {
		if noticeOnce("shared", dir) {
			log.Printf("Backup: WARNING: backup directory %s is a symlink or is not owned by this user; it is treated as shared "+
				"and its permissions are left unchanged, so backups there may be readable by others. New backup files are still written %04o.",
				dir, backupFileMode)
		}
		return nil
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	if !permsApply {
		return nil
	}
	if old := info.Mode().Perm(); old&0o077 != 0 {
		if err := os.Chmod(dir, backupDirMode); err != nil {
			if noticeOnce("chmod-failed", dir) {
				log.Printf("Backup: could not restrict %s to owner-only (mode %04o): %v", dir, old, err)
			}
		} else if noticeOnce("tightened", dir) {
			log.Printf("Backup: restricted backup directory %s from %04o to %04o (owner-only)", dir, old, backupDirMode)
		}
	}
	if n := tightenExistingBackups(dir); n > 0 {
		log.Printf("Backup: set %d existing backup file(s) in %s to %04o (owner-only)", n, dir, backupFileMode)
	}
	return nil
}

// tightenExistingBackups sets regular backup-*.zip files in dir that grant
// group or other access to 0600. Symlinks and files owned by someone else
// are left alone.
func tightenExistingBackups(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if !isBackupName(e.Name()) {
			continue
		}
		p := filepath.Join(dir, e.Name())
		info, err := os.Lstat(p)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 == 0 || !isOwnedByCurrentUser(info) {
			continue
		}
		if os.Chmod(p, backupFileMode) == nil {
			n++
		}
	}
	return n
}

func isBackupName(name string) bool {
	return strings.HasPrefix(name, "backup-") && strings.HasSuffix(name, ".zip")
}

// Run creates a full backup of all tables in the given databases as a CSV ZIP file.
// The ZIP is saved to backupDir with a timestamped filename.
// Returns the path to the created backup file.
func Run(backupDir string, databases map[string]*sql.DB) (string, error) {
	path, _, _, err := writeBackup(backupDir, databases)
	return path, err
}

// writeBackup writes the backup ZIP and returns its path with the SHA-256
// and size of the bytes it wrote (hashed while writing, not re-read).
//
// The ZIP is written to a new temp file in backupDir (os.CreateTemp:
// O_CREATE|O_EXCL, mode 0600), synced, closed and then renamed onto the
// final name. The final name is predictable, so it is never opened for
// writing: if something already sits there (a file or a symlink), the
// rename replaces that entry itself and never writes through it.
func writeBackup(backupDir string, databases map[string]*sql.DB) (string, string, int64, error) {
	if err := ensurePrivateDir(backupDir); err != nil {
		return "", "", 0, fmt.Errorf("create backup dir: %w", err)
	}

	timestamp := time.Now().Format("2006-01-02_150405")
	filename := fmt.Sprintf("backup-%s.zip", timestamp)
	zipPath := filepath.Join(backupDir, filename)

	tmp, err := os.CreateTemp(backupDir, ".backup-*.zip.tmp")
	if err != nil {
		return "", "", 0, fmt.Errorf("create backup file: %w", err)
	}
	tmpName := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			tmp.Close()
			os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(backupFileMode); err != nil {
		return "", "", 0, fmt.Errorf("set backup file mode: %w", err)
	}

	h := sha256.New()
	cw := &countingWriter{w: io.MultiWriter(tmp, h)}
	zw := zip.NewWriter(cw)

	totalTables := 0
	totalRows := 0

	for dbName, db := range databases {
		tables, err := listTables(db)
		if err != nil {
			log.Printf("Backup: failed to list tables for %s: %v", dbName, err)
			continue
		}

		for _, table := range tables {
			rows, err := exportTable(zw, db, dbName, table)
			if err != nil {
				log.Printf("Backup: failed to export %s.%s: %v", dbName, table, err)
				continue
			}
			totalTables++
			totalRows += rows
		}
	}

	if err := zw.Close(); err != nil {
		return "", "", 0, fmt.Errorf("finish backup zip: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return "", "", 0, fmt.Errorf("sync backup file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", "", 0, fmt.Errorf("close backup file: %w", err)
	}
	if err := os.Rename(tmpName, zipPath); err != nil {
		return "", "", 0, fmt.Errorf("place backup file: %w", err)
	}
	committed = true

	log.Printf("Backup: %s (%d tables, %d rows)", filename, totalTables, totalRows)
	return zipPath, hex.EncodeToString(h.Sum(nil)), cw.n, nil
}

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// RunOnShutdown creates a backup tagged as a shutdown backup.
func RunOnShutdown(backupDir string, databases map[string]*sql.DB) {
	log.Println("Backup: creating shutdown backup...")
	path, err := Run(backupDir, databases)
	if err != nil {
		log.Printf("Backup: shutdown backup failed: %v", err)
		return
	}
	log.Printf("Backup: shutdown backup saved to %s", path)
}

// listTables returns all user table names in the database.
func listTables(db *sql.DB) ([]string, error) {
	rows, err := db.Query("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			continue
		}
		tables = append(tables, name)
	}
	return tables, rows.Err()
}

// exportTable writes a single table as a CSV entry in the ZIP.
// Returns the number of rows written.
func exportTable(zw *zip.Writer, db *sql.DB, dbName, tableName string) (int, error) {
	// Query all rows
	rows, err := db.Query("SELECT * FROM " + quoteName(tableName))
	if err != nil {
		return 0, fmt.Errorf("query %s: %w", tableName, err)
	}
	defer rows.Close()

	// Get column names
	cols, err := rows.Columns()
	if err != nil {
		return 0, fmt.Errorf("columns %s: %w", tableName, err)
	}

	// Create CSV file in ZIP: dbname/tablename.csv
	csvName := fmt.Sprintf("%s/%s.csv", dbName, tableName)
	w, err := zw.Create(csvName)
	if err != nil {
		return 0, fmt.Errorf("create zip entry: %w", err)
	}

	cw := csv.NewWriter(w)

	// Write header
	if err := cw.Write(cols); err != nil {
		return 0, err
	}

	// Write rows
	count := 0
	values := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range values {
		ptrs[i] = &values[i]
	}

	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			continue
		}
		record := make([]string, len(cols))
		for i, v := range values {
			record[i] = formatValue(v)
		}
		if err := cw.Write(record); err != nil {
			return count, err
		}
		count++
	}

	cw.Flush()
	return count, cw.Error()
}

func formatValue(v any) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case []byte:
		return string(val)
	case string:
		return val
	case int64:
		return fmt.Sprintf("%d", val)
	case float64:
		return fmt.Sprintf("%g", val)
	case bool:
		if val {
			return "1"
		}
		return "0"
	case time.Time:
		return val.Format(time.RFC3339)
	default:
		return fmt.Sprintf("%v", val)
	}
}

// Restore restores tables from the latest backup ZIP file in backupDir,
// whoever wrote it. It does not consult the manifest, so it is not used
// for the automatic startup restore; that is RestoreRecorded.
// It only restores tables that are empty in the target database.
// Returns the backup file used, the number of tables restored, and any error.
func Restore(backupDir string, databases map[string]*sql.DB) (string, int, error) {
	latest, err := findLatestBackup(backupDir)
	if err != nil || latest == "" {
		return "", 0, nil // no backups found — not an error
	}
	restored, err := restoreFrom(latest, databases)
	return latest, restored, err
}

// restoreFrom restores the empty tables of databases from one backup ZIP.
func restoreFrom(path string, databases map[string]*sql.DB) (int, error) {
	f, err := zip.OpenReader(path)
	if err != nil {
		return 0, fmt.Errorf("open backup: %w", err)
	}
	defer f.Close()
	return restoreZip(&f.Reader, databases)
}

// restoreZip restores the empty tables of databases from an opened ZIP.
func restoreZip(f *zip.Reader, databases map[string]*sql.DB) (int, error) {
	restored := 0
	var restoreErr error

	for _, entry := range f.File {
		// Parse "dbname/tablename.csv" from ZIP entry name
		parts := strings.SplitN(entry.Name, "/", 2)
		if len(parts) != 2 || !strings.HasSuffix(parts[1], ".csv") {
			continue
		}
		dbName := parts[0]
		tableName := strings.TrimSuffix(parts[1], ".csv")

		db, ok := databases[dbName]
		if !ok {
			continue
		}

		// Only restore if the table is empty
		var count int
		err := db.QueryRow("SELECT COUNT(*) FROM " + quoteName(tableName)).Scan(&count)
		if err != nil || count > 0 {
			continue // table doesn't exist or already has data
		}

		rc, err := entry.Open()
		if err != nil {
			restoreErr = fmt.Errorf("open %s: %w", entry.Name, err)
			continue
		}

		reader := csv.NewReader(rc)
		records, err := reader.ReadAll()
		rc.Close()
		if err != nil || len(records) < 2 {
			continue // empty or header-only CSV
		}

		cols := records[0]
		placeholders := strings.Repeat("?,", len(cols))
		placeholders = placeholders[:len(placeholders)-1]
		insertSQL := fmt.Sprintf("INSERT OR IGNORE INTO %s (%s) VALUES (%s)",
			quoteName(tableName),
			strings.Join(quoteNames(cols), ","),
			placeholders,
		)

		// A backup writes NULL and '' alike as an empty field. Map an empty
		// field back to NULL only for a nullable column; a NOT NULL or
		// primary-key column (e.g. TEXT NOT NULL DEFAULT '') keeps '', or
		// INSERT OR IGNORE would silently skip the whole row.
		notNull := notNullColumns(db, tableName)

		tx, err := db.Begin()
		if err != nil {
			restoreErr = fmt.Errorf("begin tx for %s.%s: %w", dbName, tableName, err)
			continue
		}

		stmt, err := tx.Prepare(insertSQL)
		if err != nil {
			tx.Rollback()
			continue // column mismatch — schema changed, skip silently
		}

		rowCount := 0
		var rowErr error
		for n, record := range records[1:] {
			args := make([]any, len(record))
			for i, v := range record {
				if v == "" && (i >= len(cols) || !notNull[strings.ToLower(cols[i])]) {
					args[i] = nil
				} else {
					args[i] = v
				}
			}
			if _, err := stmt.Exec(args...); err != nil {
				rowErr = fmt.Errorf("restore %s.%s: row %d: %w (table rolled back)", dbName, tableName, n+1, err)
				break
			}
			rowCount++
		}
		stmt.Close()

		// A row that fails rolls back its whole table: never a silent partial restore.
		if rowErr != nil {
			tx.Rollback()
			restoreErr = rowErr
			continue
		}

		if err := tx.Commit(); err != nil {
			restoreErr = fmt.Errorf("commit %s.%s: %w", dbName, tableName, err)
			continue
		}

		_ = db.QueryRow("SELECT COUNT(*) FROM " + quoteName(tableName)).Scan(&rowCount) // the table was empty: count rows that arrived, not rows tried
		if rowCount > 0 {
			log.Printf("Backup: restored %d rows into %s.%s", rowCount, dbName, tableName)
			restored++
		}
	}

	return restored, restoreErr
}

// notNullColumns returns the lower-cased names of the table's NOT NULL and
// primary-key columns, read from the target schema (PRAGMA table_info; SQLite
// reports a TEXT PRIMARY KEY as nullable, but an empty key is a key). On error it
// returns an empty set, so every empty field maps to NULL as before.
func notNullColumns(db *sql.DB, tableName string) map[string]bool {
	out := map[string]bool{}
	rows, err := db.Query("SELECT name, \"notnull\" OR pk > 0 FROM pragma_table_info(?)", tableName)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		var notNull int
		if err := rows.Scan(&name, &notNull); err == nil && notNull != 0 {
			out[strings.ToLower(name)] = true
		}
	}
	return out
}

// findLatestBackup returns the path to the most recent backup-*.zip file.
func findLatestBackup(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}

	var latest string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if isBackupName(name) {
			path := filepath.Join(dir, name)
			if latest == "" || name > filepath.Base(latest) {
				latest = path
			}
		}
	}
	return latest, nil
}

func quoteNames(names []string) []string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = quoteName(n)
	}
	return quoted
}

// quoteName wraps a table name in double quotes to handle reserved words.
func quoteName(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}
