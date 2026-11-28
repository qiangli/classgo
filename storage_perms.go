package main

import (
	"fmt"
	"log"
	"path/filepath"
	"strings"

	"classgo/internal/fsperm"
	"classgo/internal/models"
)

// restrictStoragePerms keeps classgo's private files owner-only before the
// database is opened. The database holds the users table, and config.json
// may hold the outpost SSO secret, so:
//   - the data directory, the database's directory and the classgo home
//     directory (when the loaded config.json lives there) are narrowed to
//     0700 when they are real directories owned by the current user;
//   - an existing database and its -wal, -shm and -journal files, and the
//     loaded config.json, are set to 0600 when they are regular files owned
//     by the current user.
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
	dirs := []string{cfg.DataDir, filepath.Dir(cfg.DBPath)}
	if configPath != "" && homeDir != "" && absClean(filepath.Dir(configPath)) == absClean(homeDir) {
		// Only classgo's own home; a config.json in the working directory
		// does not make that directory private.
		dirs = append(dirs, homeDir)
	}
	var changed []string
	shared := map[string]bool{}
	seen := map[string]bool{}
	for _, dir := range dirs {
		dir = absClean(dir)
		if seen[dir] {
			continue
		}
		seen[dir] = true
		res, err := fsperm.PrivateDir(dir)
		switch {
		case err != nil:
			log.Printf("WARN: could not check permissions of %s: %v", dir, err)
		case res.Shared:
			shared[dir] = true
			log.Printf("WARN: %s is a symlink or is not owned by this user; it is treated as shared and its permissions "+
				"and the files in it are left unchanged. New database files are still created %04o.", dir, fsperm.FileMode)
		case res.ChmodErr != nil:
			log.Printf("WARN: could not restrict %s to owner-only (mode %04o): %v", dir, res.OldMode, res.ChmodErr)
		case res.Tightened:
			changed = append(changed, fmt.Sprintf("%s (%04o -> %04o)", dir, res.OldMode, fsperm.DirMode))
		}
	}

	files := []string{cfg.DBPath, cfg.DBPath + "-wal", cfg.DBPath + "-shm", cfg.DBPath + "-journal"}
	if configPath != "" {
		files = append(files, configPath)
	}
	for _, f := range files {
		if shared[absClean(filepath.Dir(f))] {
			continue
		}
		if ok, old := fsperm.TightenFile(f); ok {
			changed = append(changed, fmt.Sprintf("%s (%04o -> %04o)", f, old, fsperm.FileMode))
		}
	}
	if len(changed) > 0 {
		log.Printf("Restricted to owner-only: %s", strings.Join(changed, ", "))
	}
}

func absClean(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return filepath.Clean(p)
}
