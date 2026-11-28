//go:build !e2efake

package auth

import "testing"

// TestNormalBuildUsesOSAuthenticator: without the e2efake tag (every make
// target and the release workflow), the sandbox authenticator is not linked.
func TestNormalBuildUsesOSAuthenticator(t *testing.T) {
	if FakeAuth {
		t.Fatal("FakeAuth is true in a build without -tags e2efake")
	}
}
