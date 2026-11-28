// Package fsperm keeps classgo's private files and directories from being
// readable by other accounts, whatever the process umask. It is shared by
// the backup writer and by startup handling of the database, its
// directory, the data directory and config.json.
//
// What classgo creates is owner-only (directories DirMode, files
// FileMode). For what already exists, the caller picks which permission
// bits to remove: GroupOther (owner-only, used for files classgo itself
// writes, such as backups and config.json) or Other (world access only,
// keeping any group access an operator set up on purpose).
//
// The rule everywhere: a directory that is a symlink, or is not owned by
// the current user, is treated as shared and left unchanged (callers log
// one warning); only regular files owned by the current user are changed,
// and symlinks are never followed. On Unix the entry is opened with
// O_NOFOLLOW, checked with fstat and changed with fchmod on that open
// file, so the check and the change apply to the same entry. On platforms
// without Unix permission bits (see Apply) nothing is changed.
package fsperm

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	DirMode  os.FileMode = 0o700
	FileMode os.FileMode = 0o600

	// GroupOther removes group and other access (owner-only).
	GroupOther os.FileMode = 0o077
	// Other removes other (world) access and keeps group access.
	Other os.FileMode = 0o007
)

// isOwnedByCurrentUser reports whether info belongs to the process user
// (always true where the platform has no uid, e.g. Windows). A variable so
// tests can stand in a foreign owner via SetOwnershipCheck.
var isOwnedByCurrentUser = ownedByCurrentUser

// testHookAfterLstat, when set, runs between the Lstat check and the
// change, so tests can replace the entry in between.
var testHookAfterLstat func(path string)

// OwnedByCurrentUser reports whether info belongs to the process user.
func OwnedByCurrentUser(info os.FileInfo) bool { return isOwnedByCurrentUser(info) }

// SetOwnershipCheck replaces the ownership test, for tests only; the
// returned func restores the previous one.
func SetOwnershipCheck(f func(os.FileInfo) bool) func() {
	old := isOwnedByCurrentUser
	isOwnedByCurrentUser = f
	return func() { isOwnedByCurrentUser = old }
}

// SetAfterLstatHook installs a hook that runs after the Lstat check and
// before the change, for tests only; the returned func restores it.
func SetAfterLstatHook(f func(path string)) func() {
	old := testHookAfterLstat
	testHookAfterLstat = f
	return func() { testHookAfterLstat = old }
}

// Result describes what PrivateDir or TightenFile found and did.
type Result struct {
	// Shared is set when the entry is a symlink, is not owned by the
	// current user, or changed type during the check; it was left
	// unchanged.
	Shared bool
	// Created is set when PrivateDir created the directory.
	Created bool
	// Changed is set when the mode went from OldMode to NewMode.
	Changed bool
	OldMode os.FileMode
	NewMode os.FileMode
	// Err is set when a change was attempted and failed.
	Err error
}

// PrivateDir creates dir as DirMode if it is missing. When dir is a real
// directory owned by the current user, the permission bits in strip are
// removed from its mode. It returns an error only if dir cannot be
// created or examined, or is not a directory.
func PrivateDir(dir string, strip os.FileMode) (Result, error) {
	var res Result
	dir = filepath.Clean(dir)
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(dir, DirMode); err != nil {
			return res, err
		}
		res.Created = true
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
		return res, errors.New(dir + " is not a directory")
	}
	if !Apply || info.Mode().Perm()&strip == 0 {
		return res, nil
	}
	if testHookAfterLstat != nil {
		testHookAfterLstat(dir)
	}
	r := restrict(dir, true, strip)
	r.Created = res.Created
	return r, nil
}

// TightenFile removes the permission bits in strip from path when it is a
// regular file owned by the current user. Missing files, symlinks, other
// file types and files owned by someone else are left alone.
func TightenFile(path string, strip os.FileMode) Result {
	if !Apply {
		return Result{}
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || !isOwnedByCurrentUser(info) || info.Mode().Perm()&strip == 0 {
		return Result{}
	}
	if testHookAfterLstat != nil {
		testHookAfterLstat(path)
	}
	return restrict(path, false, strip)
}

// CreatePrivateFile creates path as an empty FileMode file if it does not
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
