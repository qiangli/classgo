package backup

import "os"

// SetOwnershipCheck replaces the "owned by the current user" test for the
// duration of a test; the returned func restores it.
func SetOwnershipCheck(f func(os.FileInfo) bool) func() {
	old := isOwnedByCurrentUser
	isOwnedByCurrentUser = f
	return func() { isOwnedByCurrentUser = old }
}

// SetHooks installs the after-write and after-verify hooks for a test.
func SetHooks(afterWrite, afterVerify func(path string)) func() {
	ow, ov := testHookAfterWrite, testHookAfterVerify
	testHookAfterWrite, testHookAfterVerify = afterWrite, afterVerify
	return func() { testHookAfterWrite, testHookAfterVerify = ow, ov }
}

// SetBeforeManifestUpdateHook installs the manifest-update hook for a test.
func SetBeforeManifestUpdateHook(f func()) func() {
	old := testHookBeforeManifestUpdate
	testHookBeforeManifestUpdate = f
	return func() { testHookBeforeManifestUpdate = old }
}
