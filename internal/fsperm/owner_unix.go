//go:build unix

package fsperm

import (
	"os"
	"syscall"
)

// Apply: Unix permission bits are meaningful here.
const Apply = true

// ownedByCurrentUser compares the file's owner uid with the process uid.
func ownedByCurrentUser(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return true
	}
	return int(st.Uid) == os.Getuid()
}
