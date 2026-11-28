package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"classgo/internal/database"
	"classgo/internal/fsperm"
	"classgo/internal/models"
)

// restrictStoragePerms removes other (world) access from classgo's private
// files before the database is opened. The database holds the users table,
// and config.json may hold the outpost SSO secret. Existing entries keep
// their group access, so a folder or database shared with a group on
// purpose stays shared; only what classgo creates is owner-only (a new
// database file 0600, new directories 0700).
//
// Directories considered: the data directory, the database's directory
// and the classgo home (when the loaded config.json lives there), but never
// the process working directory or any directory that contains it
// (compared as absolute paths with symlinks resolved), e.g. a database in
// /srv/classgo while running from /srv/classgo/app. Files: an existing database and its -wal,
// -shm and -journal files, and the loaded config.json. "", ":memory:" and
// "file:" database paths are skipped, as in database.OpenDB.
//
// Everything that changed is reported on one log line. A directory that is
// a symlink or is not owned by the current user is treated as shared: it
// and the files in it are left unchanged, with one warning. Spreadsheet
// files are never touched. Permission problems are logged, never fatal.
// On Windows nothing is changed; see fsperm.Apply.
func restrictStoragePerms(cfg models.Config, configPath, homeDir string) {
	if !fsperm.Apply {
		return
	}
	cwd := ""
	if wd, err := os.Getwd(); err == nil {
		cwd = resolved(wd)
	}
	fileDB := database.IsFileDB(cfg.DBPath)

	dirs := []string{cfg.DataDir}
	if fileDB {
		dirs = append(dirs, filepath.Dir(cfg.DBPath))
	}
	if configPath != "" && homeDir != "" && absClean(filepath.Dir(configPath)) == absClean(homeDir) {
		dirs = append(dirs, homeDir)
	}

	var changed []string
	shared := map[string]bool{}
	seen := map[string]bool{}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		dir = absClean(dir)
		if seen[dir] || containsDir(resolved(dir), cwd) {
			continue
		}
		seen[dir] = true
		res, err := fsperm.PrivateDir(dir, fsperm.Other)
		switch {
		case err != nil:
			log.Printf("WARN: could not check permissions of %s: %v", dir, err)
		case res.Shared:
			shared[dir] = true
			log.Printf("WARN: %s is a symlink or is not owned by this user; it is treated as shared and its permissions "+
				"and the files in it are left unchanged. New database files are still created %04o.", dir, fsperm.FileMode)
		case res.Err != nil:
			log.Printf("WARN: could not remove other users' access to %s (mode %04o): %v", dir, res.OldMode, res.Err)
		case res.Changed:
			changed = append(changed, fmt.Sprintf("%s (%04o -> %04o)", dir, res.OldMode, res.NewMode))
		}
	}

	var files []string
	if fileDB {
		files = append(files, cfg.DBPath, cfg.DBPath+"-wal", cfg.DBPath+"-shm", cfg.DBPath+"-journal")
	}
	if configPath != "" {
		files = append(files, configPath)
	}
	for _, f := range files {
		if shared[absClean(filepath.Dir(f))] {
			continue
		}
		if res := fsperm.TightenFile(f, fsperm.Other); res.Changed {
			changed = append(changed, fmt.Sprintf("%s (%04o -> %04o)", f, res.OldMode, res.NewMode))
		}
	}
	if len(changed) > 0 {
		log.Printf("Removed other users' access: %s", strings.Join(changed, ", "))
	}
}

// resolved returns p as an absolute path with symlinks resolved, or just
// absolute and cleaned if it cannot be resolved.
func resolved(p string) string {
	abs := absClean(p)
	if r, err := filepath.EvalSymlinks(abs); err == nil {
		return r
	}
	return abs
}

// containsDir reports whether dir is target or one of its ancestors.
func containsDir(dir, target string) bool {
	if dir == "" || target == "" {
		return false
	}
	if dir == target {
		return true
	}
	prefix := dir
	if !strings.HasSuffix(prefix, string(filepath.Separator)) {
		prefix += string(filepath.Separator)
	}
	return strings.HasPrefix(target, prefix)
}

func absClean(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return filepath.Clean(p)
}
