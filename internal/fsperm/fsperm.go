// Package fsperm keeps classgo's private files owner-only: directories
// 0700 and files 0600, whatever the process umask. It is shared by the
// backup writer and by startup handling of the database, its directory,
// the data directory and config.json.
//
// The rule everywhere: a directory that is a symlink, or is not owned by
// the current user, is treated as shared and left unchanged (callers log
// one warning); inside a private directory, only regular files owned by
// the current user are tightened, and symlinks are never followed. On
// platforms without Unix permission bits (see Apply) nothing is chmodded.
package fsperm

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	DirMode  os.FileMode = 0o700
	FileMode os.FileMode = 0o600
)

// isOwnedByCurrentUser reports whether info belongs to the process user
// (always true where the platform has no uid, e.g. Windows). A variable so
// tests can stand in a foreign owner via SetOwnershipCheck.
var isOwnedByCurrentUser = ownedByCurrentUser

// OwnedByCurrentUser reports whether info belongs to the process user.
func OwnedByCurrentUser(info os.FileInfo) bool { return isOwnedByCurrentUser(info) }

// SetOwnershipCheck replaces the ownership test, for tests only; the
// returned func restores the previous one.
func SetOwnershipCheck(f func(os.FileInfo) bool) func() {
	old := isOwnedByCurrentUser
	isOwnedByCurrentUser = f
	return func() { isOwnedByCurrentUser = old }
}

// DirResult describes what PrivateDir found and did.
type DirResult struct {
	// Shared is set when the directory is a symlink or is not owned by the
	// current user; its permissions were left unchanged.
	Shared bool
	// Tightened is set when the directory was narrowed to DirMode from OldMode.
	Tightened bool
	OldMode   os.FileMode
	// ChmodErr is set when narrowing was attempted and failed.
	ChmodErr error
}

// PrivateDir creates dir as 0700 if it is missing and, when it is a real
// directory owned by the current user, narrows a group- or
// other-accessible mode to 0700. It returns an error only if dir cannot be
// created or examined, or is not a directory.
func PrivateDir(dir string) (DirResult, error) {
	var res DirResult
	if err := os.MkdirAll(dir, DirMode); err != nil {
		return res, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return res, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !isOwnedByCurrentUser(info) {
		res.Shared = true
		return res, nil
	}
	if !info.IsDir() {
		return res, fmt.Errorf("%s is not a directory", dir)
	}
	if !Apply {
		return res, nil
	}
	if old := info.Mode().Perm(); old&0o077 != 0 {
		res.OldMode = old
		if err := os.Chmod(dir, DirMode); err != nil {
			res.ChmodErr = err
		} else {
			res.Tightened = true
		}
	}
	return res, nil
}

// TightenFile sets path to 0600 if it is a regular file owned by the
// current user that grants group or other access. It reports whether the
// mode changed and the previous mode. Missing files, symlinks and files
// owned by someone else are left alone.
func TightenFile(path string) (bool, os.FileMode) {
	if !Apply {
		return false, 0
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || !isOwnedByCurrentUser(info) {
		return false, 0
	}
	old := info.Mode().Perm()
	if old&0o077 == 0 {
		return false, old
	}
	if os.Chmod(path, FileMode) != nil {
		return false, old
	}
	return true, old
}

// CreatePrivateFile creates path as an empty 0600 file if it does not
// exist yet. An existing file (or symlink) is left untouched.
func CreatePrivateFile(path string) error {
	f, err := os.OpenFile(filepath.Clean(path), os.O_WRONLY|os.O_CREATE|os.O_EXCL, FileMode)
	if err != nil {
		if os.IsExist(err) {
			return nil
		}
		return err
	}
	return f.Close()
}
