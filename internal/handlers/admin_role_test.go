package handlers

import (
	"testing"

	"classgo/internal/models"
)

// TestGetAdminRole_WindowsNames covers the Windows quirk where os/user reports
// the process owner as "COMPUTER\John": a user must be able to authenticate as
// the bare name, the qualified name, or with different casing and still be
// resolved to their configured role.
func TestGetAdminRole_WindowsNames(t *testing.T) {
	app := &App{
		ProcessUser: `DESKTOP-ABC\John`,
		Administrators: []models.Administrator{
			{Username: `OFFICE\Pat`, Role: "admin"},
		},
	}

	tests := []struct {
		name     string
		username string
		want     string
	}{
		{"process owner exact", `DESKTOP-ABC\John`, "superadmin"},
		{"process owner bare", "John", "superadmin"},
		{"process owner wrong case", "john", "superadmin"},
		{"process owner other domain", `OTHER\John`, "superadmin"},
		{"admin exact", `OFFICE\Pat`, "admin"},
		{"admin bare", "Pat", "admin"},
		{"admin upn", "pat@office.example", "admin"},
		{"unknown user", "Mallory", ""},
		{"empty", "", ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := app.getAdminRole(tc.username); got != tc.want {
				t.Errorf("getAdminRole(%q) = %q, want %q", tc.username, got, tc.want)
			}
		})
	}
}

// TestResolveAdmin covers the email-alias resolver: a login identifier may be
// an OS username OR an admin's configured email, and resolveAdmin maps it to the
// canonical OS username + role used by the (unchanged) login flow.
func TestResolveAdmin(t *testing.T) {
	app := &App{
		ProcessUser: `2IVY\Lern`,
		Administrators: []models.Administrator{
			{Username: "alice", Email: "alice@example.org", Role: "admin"},
			{Username: `OFFICE\Pat`, Email: "PAT@example.org", Role: "superadmin"},
			{Username: "noemail", Role: "admin"},
		},
	}

	tests := []struct {
		name     string
		input    string
		wantUser string
		wantRole string
	}{
		{"email -> admin username", "alice@example.org", "alice", "admin"},
		{"email case-insensitive", "ALICE@EXAMPLE.ORG", "alice", "admin"},
		{"email -> superadmin entry", "pat@example.org", `OFFICE\Pat`, "superadmin"},
		{"username still works", "alice", "alice", "admin"},
		{"process owner bare", "Lern", "Lern", "superadmin"},
		{"process owner qualified", `2IVY\Lern`, `2IVY\Lern`, "superadmin"},
		{"username-only admin", "noemail", "noemail", "admin"},
		{"unknown email", "nobody@example.org", "", ""},
		{"unknown username", "mallory", "", ""},
		{"empty", "", "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotUser, gotRole := app.resolveAdmin(tc.input)
			if gotUser != tc.wantUser || gotRole != tc.wantRole {
				t.Errorf("resolveAdmin(%q) = (%q,%q), want (%q,%q)",
					tc.input, gotUser, gotRole, tc.wantUser, tc.wantRole)
			}
		})
	}
}

func TestBareUser(t *testing.T) {
	cases := map[string]string{
		`DOMAIN\User`:   "user",
		`User`:          "user",
		"User@domain":   "user",
		`A\B\C`:         "c",
		"":              "",
		"MixedCaseName": "mixedcasename",
	}
	for in, want := range cases {
		if got := bareUser(in); got != want {
			t.Errorf("bareUser(%q) = %q, want %q", in, got, want)
		}
	}
}
