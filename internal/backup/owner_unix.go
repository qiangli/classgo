//go:build unix

package backup

import (
	"os"
	"syscall"
)

// permsApply: Unix permission bits are meaningful here.
const permsApply = true

// ownedByCurrentUser compares the file's owner uid with the process uid.
func ownedByCurrentUser(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return true
	}
	return int(st.Uid) == os.Getuid()
}
