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
//
// Known limits:
//   - An owned entry whose mode prevents a read-only open (e.g. a 0222
//     file) cannot be opened, so it is left unchanged and Err is set. At
//     startup this is logged for directories; for files (and backup files)
//     the entry is skipped without a log line.
//   - On Linux, when an unprivileged owner who is not in the entry's group
//     changes its mode, the kernel may clear the setgid bit.
//   - A device node or FIFO swapped into a database or backup path after
//     the Lstat check is opened (with O_NONBLOCK, so the open does not
//     wait) before its type is checked through fstat; it is then left
//     unchanged, but the open itself has already happened.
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
