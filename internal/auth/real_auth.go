//go:build !e2efake

package auth

// FakeAuth reports whether this binary carries the sandbox e2e authenticator
// (fake_e2e.go). Every normal build, including every release build, uses the
// operating-system authenticator and has FakeAuth false.
const FakeAuth = false
