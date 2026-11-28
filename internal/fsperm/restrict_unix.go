//go:build unix

package fsperm

import (
	"errors"
	"os"
	"syscall"
)

// restrict opens path without following a symlink, checks the open entry
// with fstat and removes the bits in strip through that file descriptor.
// If path is now a symlink (ELOOP), or the open entry is of the wrong type
// or owned by someone else, nothing is changed and Shared is set.
func restrict(path string, wantDir bool, strip os.FileMode) Result {
	flags := os.O_RDONLY | syscall.O_NOFOLLOW | syscall.O_NONBLOCK | syscall.O_CLOEXEC
	if wantDir {
		flags |= syscall.O_DIRECTORY
	}
	f, err := os.OpenFile(path, flags, 0)
	if err != nil {
		// ELOOP: the entry is now a symlink. ENOTDIR: it is no longer a
		// directory. Either way it is left alone.
		if errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.ENOTDIR) {
			return Result{Shared: true}
		}
		return Result{Err: err}
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Result{Err: err}
	}
	if wantDir != info.IsDir() || (!wantDir && !info.Mode().IsRegular()) || !isOwnedByCurrentUser(info) {
		return Result{Shared: true}
	}
	old := info.Mode().Perm()
	res := Result{OldMode: old, NewMode: old}
	if old&strip == 0 {
		return res
	}
	// Keep setuid, setgid and sticky: a group-shared folder's setgid bit
	// is part of the operator's sharing setup.
	special := info.Mode() & (os.ModeSetuid | os.ModeSetgid | os.ModeSticky)
	if err := f.Chmod(special | (old &^ strip)); err != nil {
		res.Err = err
		return res
	}
	res.Changed, res.NewMode = true, old&^strip
	return res
}
