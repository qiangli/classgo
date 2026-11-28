package handlers

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"classgo/internal/auth"
	"classgo/internal/models"
)

// TestGetAdminRole_WindowsNames covers the Windows quirk where os/user reports
// the process owner as "COMPUTER\John": a user must be able to authenticate as
// the bare name, the qualified name, or with different casing and still be
// resolved to their configured role.
func TestGetAdminRole_WindowsNames(t *testing.T) {
	app := &App{
		principalOS: "windows",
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
		{"process owner other domain", `OTHER\John`, ""},
		{"admin exact", `OFFICE\Pat`, "admin"},
		{"admin bare", "Pat", "admin"},
		{"admin other domain", `OTHER\Pat`, ""},
		{"admin unconfigured upn", "pat@office.example", ""},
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
		principalOS: "linux",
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

// TestResolveAdminByEmail: the SSO path matches administrators by their
// configured email only (case-insensitive), never by username, so an email
// whose local part equals an administrator's username or the process owner's
// name resolves to no administrator. The LAN login (resolveAdmin) is
// unchanged.
func TestResolveAdminByEmail(t *testing.T) {
	app := &App{
		ProcessUser: "lern",
		Administrators: []models.Administrator{
			{Username: "alice", Email: "alice@example.org", Role: "admin"},
			{Username: "pat", Email: "Pat.Admin@Example.org", Role: "superadmin"},
			{Username: "noemail", Role: "admin"},
		},
	}
	tests := []struct {
		name     string
		email    string
		wantUser string
		wantRole string
	}{
		{"configured email", "alice@example.org", "alice", "admin"},
		{"configured email any case", "ALICE@Example.ORG", "alice", "admin"},
		{"configured superadmin email", "pat.admin@example.org", "pat", "superadmin"},
		{"local part equals an admin username", "pat@example.net", "", ""},
		{"local part equals a username-only admin", "noemail@example.net", "", ""},
		{"local part equals the process owner", "lern@example.net", "", ""},
		{"bare username", "alice", "", ""},
		{"unknown email", "nobody@example.org", "", ""},
		{"empty", "", "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotUser, gotRole := app.resolveAdminByEmail(tc.email)
			if gotUser != tc.wantUser || gotRole != tc.wantRole {
				t.Errorf("resolveAdminByEmail(%q) = (%q,%q), want (%q,%q)",
					tc.email, gotUser, gotRole, tc.wantUser, tc.wantRole)
			}
		})
	}
	// The LAN login still resolves usernames.
	if u, r := app.resolveAdmin("pat"); u != "pat" || r != "superadmin" {
		t.Errorf("resolveAdmin(pat) = (%q,%q), want (pat,superadmin)", u, r)
	}
}

// TestAdminLockoutKeySharedAcrossForms: the admin lockout is keyed on the
// matched process-owner or administrators record, never on the typed form, so
// every Windows form of a username and the email alias share one budget, in
// /admin/api/login and in the switcher's admin add alike. The OS
// authentication input is the name as resolved before (the typed username, or
// the entry's username for an email alias).
func TestAdminLockoutKeySharedAcrossForms(t *testing.T) {
	app := &App{
		principalOS: "linux",
		ProcessUser: `DESKTOP-ABC\John`,
		Administrators: []models.Administrator{
			{Username: `OFFICE\Pat`, Email: "pat.admin@example.org", Role: "admin"},
			{Username: "john", Email: "john.owner@example.org", Role: "admin"},
			{Username: "alice", Role: "admin"},
		},
		Sessions:     auth.NewSessionStore(),
		LoginLimiter: NewLoginLimiter(),
	}

	groups := map[string][]string{
		"pat":   {`OFFICE\Pat`, "Pat", "PAT", `OTHER\pat`, "pat@office.example", "pat.admin@example.org", "PAT.ADMIN@Example.ORG"},
		"owner": {`DESKTOP-ABC\John`, "John", "john", "john.owner@example.org"},
		"alice": {"alice", "ALICE"},
	}
	seen := map[string]string{}
	for name, forms := range groups {
		_, _, want := app.resolveAdminAccount(forms[0])
		if want == "" {
			t.Fatalf("%s: no key for %q", name, forms[0])
		}
		for _, f := range forms {
			if _, _, got := app.resolveAdminAccount(f); got != want {
				t.Errorf("%s: key for %q = %q, want %q", name, f, got, want)
			}
		}
		if other, ok := seen[want]; ok {
			t.Errorf("%s and %s share the key %q", name, other, want)
		}
		seen[want] = name
	}
	if u, _, _ := app.resolveAdminAccount(`OTHER\pat`); u != `OTHER\pat` {
		t.Errorf("OS authentication input for OTHER\\pat = %q, want the typed name", u)
	}
	if u, _, _ := app.resolveAdminAccount("pat.admin@example.org"); u != `OFFICE\Pat` {
		t.Errorf("OS authentication input for the alias = %q, want the entry's username", u)
	}
	if _, r, k := app.resolveAdminAccount("mallory"); r != "" || k != "" {
		t.Errorf("non-administrator: role %q key %q, want none", r, k)
	}

	// Lock Pat through one form; every other form is refused with 429 before
	// any password check, at the admin login and at the switcher's admin add.
	_, _, key := app.resolveAdminAccount(`OFFICE\Pat`)
	for i := 0; i < 5; i++ {
		app.LoginLimiter.RecordFailure(key, "192.0.2.1")
	}
	post := func(h http.HandlerFunc, path, body, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: token})
		}
		w := httptest.NewRecorder()
		h(w, req)
		return w
	}
	token := app.Sessions.Create("s001", "user", "student", "S001")
	for _, f := range []string{"PAT", `OTHER\pat`, "pat.admin@example.org"} {
		body := `{"username":` + strconv.Quote(f) + `,"password":"x"}`
		if w := post(app.HandleAdminLoginAPI, "/admin/api/login", body, ""); w.Code != http.StatusTooManyRequests {
			t.Errorf("admin login as %q while locked: status %d, want 429", f, w.Code)
		}
		addBody := `{"type":"admin","username":` + strconv.Quote(f) + `,"password":"x"}`
		if w := post(app.HandleAccountAdd, "/api/account/add", addBody, token); w.Code != http.StatusTooManyRequests {
			t.Errorf("admin add as %q while locked: status %d, want 429", f, w.Code)
		}
	}
}

// TestAdminWindowsPrincipal: on Windows the admin login authorizes and
// authenticates one canonical principal. A qualified name matches only the
// same configured DOMAIN\user (any letter case); the bare shorthand resolves
// to the configured principal, which is what the OS is asked to check; a
// same-named account of another domain, or an unconfigured UPN, is no
// administrator and is refused with 403 before any password check. The
// forms of one principal share one lockout key. On macOS and Linux the
// rules are unchanged.
func TestAdminWindowsPrincipal(t *testing.T) {
	app := &App{
		principalOS: "windows",
		ProcessUser: `DESKTOP-ABC\John`,
		Administrators: []models.Administrator{
			{Username: `OFFICE\Pat`, Email: "pat.admin@example.org", Role: "admin"},
			{Username: "alice", Role: "admin"},
		},
		Sessions:     auth.NewSessionStore(),
		LoginLimiter: NewLoginLimiter(),
	}
	cases := []struct{ typed, wantUser, wantRole string }{
		{`OFFICE\Pat`, `OFFICE\Pat`, "admin"},
		{`office\PAT`, `OFFICE\Pat`, "admin"},
		{"Pat", `OFFICE\Pat`, "admin"},
		{"PAT", `OFFICE\Pat`, "admin"},
		{"pat.admin@example.org", `OFFICE\Pat`, "admin"},
		{`OTHER\Pat`, "", ""},
		{"pat@office.example", "", ""},
		{`.\Pat`, "", ""},
		{"John", `DESKTOP-ABC\John`, "superadmin"},
		{`desktop-abc\JOHN`, `DESKTOP-ABC\John`, "superadmin"},
		{`OTHER\John`, "", ""},
		{"alice", "alice", "admin"},
		{`EVIL\alice`, "", ""},
		{"", "", ""},
	}
	for _, c := range cases {
		u, r, k := app.resolveAdminAccount(c.typed)
		if u != c.wantUser || r != c.wantRole {
			t.Errorf("resolveAdminAccount(%q) = (%q, %q), want (%q, %q)", c.typed, u, r, c.wantUser, c.wantRole)
		}
		if (k == "") != (c.wantRole == "") {
			t.Errorf("resolveAdminAccount(%q) key %q with role %q", c.typed, k, r)
		}
	}
	_, _, key := app.resolveAdminAccount(`OFFICE\Pat`)
	for _, f := range []string{"pat", `office\pat`, "pat.admin@example.org"} {
		if _, _, k := app.resolveAdminAccount(f); k != key {
			t.Errorf("key for %q = %q, want %q", f, k, key)
		}
	}

	for _, f := range []string{`OTHER\Pat`, `OTHER\John`} {
		body := `{"username":` + strconv.Quote(f) + `,"password":"x"}`
		req := httptest.NewRequest(http.MethodPost, "/admin/api/login", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		app.HandleAdminLoginAPI(w, req)
		if w.Code != http.StatusForbidden {
			t.Errorf("admin login as %q: status %d, want 403 before any password check", f, w.Code)
		}
	}

	unix := &App{principalOS: "darwin", ProcessUser: "john", Administrators: []models.Administrator{{Username: "pat", Role: "admin"}}}
	for typed, want := range map[string]string{"PAT": "PAT", "pat": "pat", "John": "John"} {
		if u, _, _ := unix.resolveAdminAccount(typed); u != want {
			t.Errorf("macOS: OS input for %q = %q, want the typed name %q", typed, u, want)
		}
	}
}

// TestAdminLockoutKeyWindowsPrincipal: on Windows the admin lockout key is the
// canonical full principal, DOMAIN\user. Its bare, qualified (any letter
// case) and email forms share one budget, and two principals with the same
// account part in different domains never share one.
func TestAdminLockoutKeyWindowsPrincipal(t *testing.T) {
	app := &App{
		principalOS: "windows",
		ProcessUser: `DESKTOP-ABC\John`,
		Administrators: []models.Administrator{
			{Username: `OFFICE\Pat`, Email: "pat.admin@example.org", Role: "admin"},
			{Username: `HOME\Pat`, Email: "pat.home@example.org", Role: "admin"},
			{Username: `OFFICE\John`, Role: "admin"},
			{Username: `desktop-abc\john`, Email: "john.owner@example.org", Role: "admin"},
		},
		LoginLimiter: NewLoginLimiter(),
	}
	groups := map[string][]string{
		`OFFICE\Pat`:  {`OFFICE\Pat`, `office\PAT`, "Pat", "pat.admin@example.org", "PAT.Admin@Example.org"},
		`HOME\Pat`:    {`HOME\Pat`, `home\pat`, "pat.home@example.org"},
		"owner":       {`DESKTOP-ABC\John`, `desktop-abc\JOHN`, "John", "john.owner@example.org"},
		`OFFICE\John`: {`OFFICE\John`, `office\john`},
	}
	seen := map[string]string{}
	for name, forms := range groups {
		_, _, want := app.resolveAdminAccount(forms[0])
		if want == "" {
			t.Fatalf("%s: no key for %q", name, forms[0])
		}
		for _, f := range forms {
			if _, _, got := app.resolveAdminAccount(f); got != want {
				t.Errorf("%s: key for %q = %q, want %q", name, f, got, want)
			}
		}
		if other, ok := seen[want]; ok {
			t.Errorf("%s and %s share the key %q", name, other, want)
		}
		seen[want] = name
	}

	// Locking one Pat leaves the other Pat open, from the same address.
	_, _, home := app.resolveAdminAccount("pat.home@example.org")
	_, _, office := app.resolveAdminAccount("Pat")
	for i := 0; i < 5; i++ {
		app.LoginLimiter.RecordFailure(home, "192.0.2.1")
	}
	if app.LoginLimiter.Check(home, "192.0.2.1") <= 0 {
		t.Errorf("HOME\\Pat not locked after five failures")
	}
	if app.LoginLimiter.Check(office, "192.0.2.1") > 0 {
		t.Errorf("OFFICE\\Pat locked by HOME\\Pat's failures")
	}
}

// TestAdminLockoutKeyWindowsLocalAliases: on Windows a bare "user", ".\user"
// and "COMPUTER\user" (this machine's name) are one local account to the OS,
// so administrators records that name it in those forms share one lockout
// key, and failures through one form lock the others. Another domain's
// same-named principal and a UPN keep keys of their own.
func TestAdminLockoutKeyWindowsLocalAliases(t *testing.T) {
	app := &App{
		principalOS:   "windows",
		principalHost: "DESKTOP-ABC",
		ProcessUser:   `DESKTOP-ABC\John`,
		Administrators: []models.Administrator{
			{Username: "Sam", Role: "admin"},
			{Username: `.\sam`, Email: "sam.dot@example.org", Role: "admin"},
			{Username: `desktop-abc\SAM`, Email: "sam.local@example.org", Role: "admin"},
			{Username: `OFFICE\Sam`, Email: "sam.office@example.org", Role: "admin"},
			{Username: `.\john`, Email: "john.dot@example.org", Role: "admin"},
			{Username: "sam@corp.example.org", Role: "admin"},
		},
		LoginLimiter: NewLoginLimiter(),
	}
	key := func(id string) string {
		_, _, k := app.resolveAdminAccount(id)
		if k == "" {
			t.Fatalf("no key for %q", id)
		}
		return k
	}
	local := key("Sam")
	for _, f := range []string{`.\sam`, "sam.dot@example.org", `DESKTOP-ABC\Sam`, "sam.local@example.org"} {
		if got := key(f); got != local {
			t.Errorf("key for %q = %q, want %q (the local Sam)", f, got, local)
		}
	}
	if got := key(`DESKTOP-ABC\John`); got != key("john.dot@example.org") {
		t.Errorf("owner key %q, its .\\john record %q: want one key", got, key("john.dot@example.org"))
	}
	for _, f := range []string{"sam.office@example.org", `OFFICE\Sam`, "sam@corp.example.org"} {
		if key(f) == local {
			t.Errorf("%q shares the local Sam's key %q", f, local)
		}
	}
	for i := 0; i < 5; i++ {
		app.LoginLimiter.RecordFailure(key("sam.dot@example.org"), "192.0.2.1")
	}
	if app.LoginLimiter.Check(key("sam.local@example.org"), "192.0.2.1") <= 0 {
		t.Error(`DESKTOP-ABC\SAM not locked by five failures through .\sam`)
	}
	if app.LoginLimiter.Check(key(`OFFICE\Sam`), "192.0.2.1") > 0 {
		t.Error(`OFFICE\Sam locked by the local Sam's failures`)
	}
}
