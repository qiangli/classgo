//go:build e2efake

package auth

import (
	"crypto/subtle"
	"errors"
	"os"
	"os/user"
	"strings"
)

// FakeAuth is true only in a binary built with -tags e2efake, which the
// Playwright suite builds as bin/classgo-e2e. Such a binary must never be
// deployed: main logs a warning at startup.
const FakeAuth = true

var errAuthFailed = errors.New("authentication failed")

// Authenticate is the sandbox authenticator for browser tests. It never asks
// the operating system. It accepts exactly one account, the user running the
// process (who is superadmin already), and exactly one password, the value of
// CLASSGO_E2E_FAKE_ADMIN_PASS, which must be at least 16 bytes. Anything else
// fails, including every login when the variable is unset.
func Authenticate(username, password string) error {
	want := os.Getenv(FakeAdminPassEnv)
	if len(want) < 16 {
		return errAuthFailed
	}
	u, err := user.Current()
	if err != nil || !isOwner(username, u.Username) {
		return errAuthFailed
	}
	if subtle.ConstantTimeCompare([]byte(password), []byte(want)) != 1 {
		return errAuthFailed
	}
	return nil
}

// isOwner accepts the process owner's name exactly (case-insensitive), or
// its bare account name when the owner's name is domain-qualified and the
// caller gave no qualifier. A different domain with the same account name is
// refused.
func isOwner(given, owner string) bool {
	given = strings.TrimSpace(given)
	if strings.EqualFold(given, owner) {
		return true
	}
	if strings.ContainsAny(given, `\@`) {
		return false
	}
	bare := owner
	if i := strings.LastIndex(bare, `\`); i >= 0 {
		bare = bare[i+1:]
	}
	return strings.EqualFold(given, bare)
}
