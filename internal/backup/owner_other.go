//go:build !unix

package backup

import "os"

// permsApply: on Windows (and other non-Unix targets) os.Chmod only toggles
// the read-only flag, so directory and file tightening is skipped; access
// there is governed by the folder's ACLs.
const permsApply = false

// ownedByCurrentUser has no uid to compare on these platforms.
func ownedByCurrentUser(os.FileInfo) bool { return true }
