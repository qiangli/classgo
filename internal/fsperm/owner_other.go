//go:build !unix

package fsperm

import "os"

// Apply: on Windows (and other non-Unix targets) os.Chmod only toggles the
// read-only flag, so directory and file tightening is skipped; access there
// is governed by the folder's ACLs. Known limit: classgo does not inspect or
// tighten Windows ACLs; set the ACLs of the folders holding the database,
// config.json and backups so only the account classgo runs as (the service
// account) can read them.
const Apply = false

// ownedByCurrentUser has no uid to compare on these platforms.
func ownedByCurrentUser(os.FileInfo) bool { return true }
