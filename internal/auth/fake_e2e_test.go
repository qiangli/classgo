//go:build e2efake

package auth

import (
	"os/user"
	"testing"
)

func TestFakeAuthenticate(t *testing.T) {
	u, err := user.Current()
	if err != nil {
		t.Skipf("no current user: %v", err)
	}
	const pass = "0123456789abcdef-sandbox"

	t.Setenv(FakeAdminPassEnv, "")
	if Authenticate(u.Username, pass) == nil {
		t.Fatal("unset password variable: login accepted")
	}
	t.Setenv(FakeAdminPassEnv, "short")
	if Authenticate(u.Username, "short") == nil {
		t.Fatal("password under 16 bytes: login accepted")
	}

	t.Setenv(FakeAdminPassEnv, pass)
	if err := Authenticate(u.Username, pass); err != nil {
		t.Fatalf("process owner with the sandbox password: %v", err)
	}
	if Authenticate(u.Username, pass+"x") == nil {
		t.Error("wrong password accepted")
	}
	if Authenticate("someone-else", pass) == nil {
		t.Error("another account accepted")
	}
	if Authenticate(`OTHERDOMAIN\`+u.Username, pass) == nil {
		t.Error("another domain with the owner's account name accepted")
	}
	if !FakeAuth {
		t.Error("FakeAuth is false in an e2efake build")
	}
}
