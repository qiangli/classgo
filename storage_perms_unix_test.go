//go:build unix

package main

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"classgo/internal/fsperm"
	"classgo/internal/models"
)

func withUmask022(t *testing.T) {
	t.Helper()
	old := syscall.Umask(0o022)
	t.Cleanup(func() { syscall.Umask(old) })
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &buf
}

func modeOf(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("lstat %s: %v", path, err)
	}
	return info.Mode().Perm()
}

func writeFileMode(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte("x"), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

// TestRestrictStoragePerms_TightensExistingDBAndDirs: other users' access
// is removed from an existing 0644 database with its side files, a 0644
// config.json and 0755 directories, reported on one log line; spreadsheet
// files are left as they are; a second start changes and logs nothing.
func TestRestrictStoragePerms_TightensExistingDBAndDirs(t *testing.T) {
	withUmask022(t)
	home := filepath.Join(t.TempDir(), "home")
	dataDir := filepath.Join(home, "data")
	for _, d := range []string{home, dataDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		os.Chmod(d, 0o755)
	}
	dbPath := filepath.Join(home, "classgo.db")
	cfgPath := filepath.Join(home, "config.json")
	sheet := filepath.Join(dataDir, "students.csv")
	for _, f := range []string{dbPath, dbPath + "-wal", dbPath + "-shm", dbPath + "-journal", cfgPath, sheet} {
		writeFileMode(t, f, 0o644)
	}

	buf := captureLog(t)
	cfg := models.Config{DataDir: dataDir, DBPath: dbPath}
	restrictStoragePerms(cfg, cfgPath, home)

	for _, d := range []string{home, dataDir} {
		if m := modeOf(t, d); m != 0o750 {
			t.Errorf("%s: mode %04o, want 0750", d, m)
		}
	}
	for _, f := range []string{dbPath, dbPath + "-wal", dbPath + "-shm", dbPath + "-journal", cfgPath} {
		if m := modeOf(t, f); m != 0o640 {
			t.Errorf("%s: mode %04o, want 0640", filepath.Base(f), m)
		}
	}
	if m := modeOf(t, sheet); m != 0o644 {
		t.Errorf("spreadsheet mode changed to %04o; want it left at 0644", m)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], "Removed other users' access") ||
		!strings.Contains(lines[0], "classgo.db (0644 -> 0640)") || !strings.Contains(lines[0], dataDir+" (0755 -> 0750)") {
		t.Errorf("want one log line reporting the changes, got:\n%s", buf.String())
	}

	buf.Reset()
	restrictStoragePerms(cfg, cfgPath, home)
	if buf.Len() != 0 {
		t.Errorf("second start should log nothing, got:\n%s", buf.String())
	}
}

// TestRestrictStoragePerms_SharedDirIsLeftAloneWithWarning: a database
// directory that is a symlink, or is not owned by the current user, keeps
// its mode and the files in it, with one warning.
func TestRestrictStoragePerms_SharedDirIsLeftAloneWithWarning(t *testing.T) {
	cases := map[string]bool{"symlink": true, "not-owned": false}
	for name, symlink := range cases {
		t.Run(name, func(t *testing.T) {
			withUmask022(t)
			root := t.TempDir()
			real := filepath.Join(root, "real")
			if err := os.MkdirAll(real, 0o755); err != nil {
				t.Fatal(err)
			}
			os.Chmod(real, 0o755)
			dbDir := real
			if symlink {
				dbDir = filepath.Join(root, "link")
				if err := os.Symlink(real, dbDir); err != nil {
					t.Fatal(err)
				}
			} else {
				t.Cleanup(fsperm.SetOwnershipCheck(func(os.FileInfo) bool { return false }))
			}
			dbPath := filepath.Join(dbDir, "classgo.db")
			writeFileMode(t, dbPath, 0o644)

			buf := captureLog(t)
			restrictStoragePerms(models.Config{DataDir: dbDir, DBPath: dbPath}, "", "")

			if m := modeOf(t, real); m != 0o755 {
				t.Errorf("shared dir mode changed to %04o", m)
			}
			if m := modeOf(t, filepath.Join(real, "classgo.db")); m != 0o644 {
				t.Errorf("file in shared dir changed to %04o", m)
			}
			out := strings.TrimSpace(buf.String())
			if strings.Count(out, "\n") != 0 || !strings.Contains(out, "WARN") || !strings.Contains(out, "treated as shared") {
				t.Errorf("want exactly one shared-dir warning, got:\n%s", out)
			}
		})
	}
}

// TestRestrictStoragePerms_HomeAndCwdConfig: with --db and --data-dir
// elsewhere, the classgo home holding config.json is still narrowed to
// 0700; a config.json in the working directory is set to 0600 but the
// working directory itself is left alone.
func TestRestrictStoragePerms_HomeAndCwdConfig(t *testing.T) {
	withUmask022(t)
	captureLog(t)
	root := t.TempDir()
	home, cwd, other := filepath.Join(root, ".classgo"), filepath.Join(root, "cwd"), filepath.Join(root, "other")
	for _, d := range []string{home, cwd, other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		os.Chmod(d, 0o755)
	}
	cfg := models.Config{DataDir: filepath.Join(other, "data"), DBPath: filepath.Join(other, "classgo.db")}

	homeCfg := filepath.Join(home, "config.json")
	writeFileMode(t, homeCfg, 0o644)
	restrictStoragePerms(cfg, homeCfg, home)
	if m := modeOf(t, home); m != 0o750 {
		t.Errorf("home dir mode %04o, want 0750", m)
	}
	if m := modeOf(t, homeCfg); m != 0o640 {
		t.Errorf("home config.json mode %04o, want 0640", m)
	}

	cwdCfg := filepath.Join(cwd, "config.json")
	writeFileMode(t, cwdCfg, 0o644)
	restrictStoragePerms(cfg, cwdCfg, home)
	if m := modeOf(t, cwd); m != 0o755 {
		t.Errorf("working directory mode changed to %04o", m)
	}
	if m := modeOf(t, cwdCfg); m != 0o640 {
		t.Errorf("cwd config.json mode %04o, want 0640", m)
	}
}

// TestRestrictStoragePerms_KeepsGroupAccess: existing directories and
// files shared with a group keep the group bits; only other (world)
// access is removed, and entries with no other access are not changed.
func TestRestrictStoragePerms_KeepsGroupAccess(t *testing.T) {
	withUmask022(t)
	buf := captureLog(t)
	root := t.TempDir()
	dataDir, dbDir := filepath.Join(root, "data"), filepath.Join(root, "db")
	for d, m := range map[string]os.FileMode{dataDir: 0o775 | os.ModeSetgid, dbDir: 0o770} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(d, m); err != nil {
			t.Fatal(err)
		}
	}
	dbPath := filepath.Join(dbDir, "classgo.db")
	cfgPath := filepath.Join(dataDir, "config.json")
	writeFileMode(t, dbPath, 0o660)
	writeFileMode(t, cfgPath, 0o664)

	restrictStoragePerms(models.Config{DataDir: dataDir, DBPath: dbPath}, cfgPath, "")

	info, _ := os.Lstat(dataDir)
	if m := info.Mode() & (os.ModePerm | os.ModeSetgid); m != 0o770|os.ModeSetgid {
		t.Errorf("group-shared data dir: mode %v, want setgid 0770", m)
	}
	if m := modeOf(t, dbDir); m != 0o770 {
		t.Errorf("group-shared db dir: mode %04o, want 0770 unchanged", m)
	}
	if m := modeOf(t, dbPath); m != 0o660 {
		t.Errorf("group-shared db: mode %04o, want 0660 unchanged", m)
	}
	if m := modeOf(t, cfgPath); m != 0o660 {
		t.Errorf("config.json: mode %04o, want 0660", m)
	}
	if out := buf.String(); strings.Count(strings.TrimSpace(out), "\n") != 0 || !strings.Contains(out, dataDir+" (0775 -> 0770)") {
		t.Errorf("want one line reporting the data dir change, got:\n%s", out)
	}
}

// TestRestrictStoragePerms_NeverTouchesWorkingDir: a relative --db puts the
// database in the working directory; the working directory's mode is left
// alone (the database file still loses other access). In-memory, "file:"
// and empty database paths are skipped entirely.
func TestRestrictStoragePerms_NeverTouchesWorkingDir(t *testing.T) {
	for _, dbArg := range []string{"classgo.db", ":memory:", "file:classgo.db?mode=rwc", ""} {
		t.Run(dbArg, func(t *testing.T) {
			withUmask022(t)
			captureLog(t)
			root := t.TempDir()
			cwd := filepath.Join(root, "cwd")
			if err := os.MkdirAll(cwd, 0o755); err != nil {
				t.Fatal(err)
			}
			os.Chmod(cwd, 0o755)
			t.Chdir(cwd)
			if dbArg == "classgo.db" {
				writeFileMode(t, "classgo.db", 0o644)
			}
			restrictStoragePerms(models.Config{DataDir: filepath.Join(root, "data"), DBPath: dbArg}, "", "")
			if m := modeOf(t, cwd); m != 0o755 {
				t.Errorf("working directory mode changed to %04o", m)
			}
			if dbArg == "classgo.db" {
				if m := modeOf(t, "classgo.db"); m != 0o640 {
					t.Errorf("relative db mode %04o, want 0640", m)
				}
			}
		})
	}
}

// TestInitHomeDir_WritesOwnerOnly: first-run setup creates the home and
// data directories 0700 and config.json 0600.
func TestInitHomeDir_WritesOwnerOnly(t *testing.T) {
	withUmask022(t)
	captureLog(t)
	saved := loadedConfigPath
	t.Cleanup(func() { loadedConfigPath = saved })

	home := filepath.Join(t.TempDir(), ".classgo")
	cfg := models.Config{AppName: "LERN", Port: 8080}
	initHomeDir(home, &cfg)

	if m := modeOf(t, filepath.Join(home, "config.json")); m != 0o600 {
		t.Errorf("config.json mode %04o, want 0600", m)
	}
	for _, d := range []string{home, filepath.Join(home, "data")} {
		if m := modeOf(t, d); m != 0o700 {
			t.Errorf("%s: mode %04o, want 0700", d, m)
		}
	}
}

// TestRestrictStoragePerms_SkipsAncestorsOfWorkingDir: when the working
// directory is inside the database's directory (cwd /srv/classgo/app, DB
// in /srv/classgo), that directory's mode is left alone, also when the
// two paths reach it through different symlinked parents.
func TestRestrictStoragePerms_SkipsAncestorsOfWorkingDir(t *testing.T) {
	for _, resolveCwd := range []bool{false, true} {
		name := "same-path"
		if resolveCwd {
			name = "cwd-via-resolved-path"
		}
		t.Run(name, func(t *testing.T) {
			withUmask022(t)
			captureLog(t)
			dbDir := filepath.Join(t.TempDir(), "classgo")
			app := filepath.Join(dbDir, "app")
			if err := os.MkdirAll(app, 0o755); err != nil {
				t.Fatal(err)
			}
			os.Chmod(dbDir, 0o755)
			cwd := app
			if resolveCwd {
				r, err := filepath.EvalSymlinks(app)
				if err != nil {
					t.Fatal(err)
				}
				cwd = r
			}
			t.Chdir(cwd)
			dbPath := filepath.Join(dbDir, "classgo.db")
			writeFileMode(t, dbPath, 0o644)

			restrictStoragePerms(models.Config{DataDir: dbDir, DBPath: dbPath}, "", "")
			if m := modeOf(t, dbDir); m != 0o755 {
				t.Errorf("ancestor of the working directory changed to %04o", m)
			}
			if m := modeOf(t, dbPath); m != 0o640 {
				t.Errorf("db mode %04o, want 0640", m)
			}
		})
	}
}
