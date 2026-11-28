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

// FakeAdminPassEnv names the variable that holds the sandbox admin password.
// The e2e global setup generates a fresh random value for every run.
const FakeAdminPassEnv = "CLASSGO_E2E_FAKE_ADMIN_PASS"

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
	if err != nil || bareName(username) != bareName(u.Username) {
		return errAuthFailed
	}
	if subtle.ConstantTimeCompare([]byte(password), []byte(want)) != 1 {
		return errAuthFailed
	}
	return nil
}

func bareName(name string) string {
	if i := strings.LastIndex(name, `\`); i >= 0 {
		name = name[i+1:]
	}
	return strings.ToLower(strings.TrimSpace(name))
}
