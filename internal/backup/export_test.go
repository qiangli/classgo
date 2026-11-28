package backup

import "os"

// SetOwnershipCheck replaces the "owned by the current user" test for the
// duration of a test; the returned func restores it.
func SetOwnershipCheck(f func(os.FileInfo) bool) func() {
	old := isOwnedByCurrentUser
	isOwnedByCurrentUser = f
	return func() { isOwnedByCurrentUser = old }
}
