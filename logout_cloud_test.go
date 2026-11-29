package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"classgo/internal/auth"
	"classgo/internal/models"
)

// signCloudReq stamps a request with the outpost trusted-identity headers and a
// valid HMAC signature, mimicking what the cloudbox → outpost chain sends.
func signCloudReq(r *http.Request, secret, email, prefix string) {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	role := "" // not an admin group; authorization comes from the roster
	r.Header.Set("X-Forwarded-Prefix", prefix)
	r.Header.Set("Remote-User", email)
	r.Header.Set("X-Periscope-User", email)
	r.Header.Set("X-Periscope-Role", role)
	r.Header.Set("X-Outpost-Identity-Ts", ts)
	payload := email + "\n" + role + "\n" + prefix + "\n" + ts
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	r.Header.Set("X-Outpost-Identity-Sig", hex.EncodeToString(mac.Sum(nil)))
}

// hasCookie reports whether the response sets a cookie of the given name to a
// non-empty, non-expired value.
func hasCookie(resp *http.Response, name string) bool {
	for _, c := range resp.Cookies() {
		if c.Name == name && c.Value != "" && c.MaxAge >= 0 {
			return true
		}
	}
	return false
}

func TestLogoutOverCloud(t *testing.T) {
	const secret = "test-sso-secret"
	const email = "alice@example.com"
	const prefix = "/h/test/app/lern"

	app, cleanup := setupTest(t)
	defer cleanup()
	app.Sessions = auth.NewSessionStore()
	app.Outpost = models.OutpostConfig{SSOSecret: secret}

	// Give the existing roster student an email so SSO finds it.
	if _, err := app.DB.Exec("UPDATE students SET email = ? WHERE id = ?", email, "S001"); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	if err := app.RegisterRoutes(mux, staticFS); err != nil {
		t.Fatal(err)
	}
	handler := app.OutpostSSO(mux)

	// 1. Baseline: a signed cloud request to a protected page mints a session.
	{
		req := httptest.NewRequest(http.MethodGet, "/home", nil)
		signCloudReq(req, secret, email, prefix)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if !hasCookie(w.Result(), auth.SessionCookie) {
			t.Fatalf("baseline: expected SSO to mint a session cookie, got none (status %d)", w.Code)
		}
	}

	// 2. Logout: should clear the session AND set the suppression marker.
	var logoutCookie *http.Cookie
	{
		req := httptest.NewRequest(http.MethodGet, "/logout", nil)
		signCloudReq(req, secret, email, prefix)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if !hasCookie(w.Result(), auth.LogoutCookie) {
			t.Fatalf("logout: expected %s suppression cookie to be set", auth.LogoutCookie)
		}
		for _, c := range w.Result().Cookies() {
			if c.Name == auth.LogoutCookie {
				logoutCookie = c
			}
		}
	}

	// 3. The post-logout request carries the marker: SSO must NOT re-mint,
	//    so the user actually stays logged out instead of bouncing back in.
	{
		req := httptest.NewRequest(http.MethodGet, "/home", nil)
		signCloudReq(req, secret, email, prefix)
		req.AddCookie(logoutCookie)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if hasCookie(w.Result(), auth.SessionCookie) {
			t.Fatalf("post-logout: SSO re-minted a session despite the suppression marker — logout would be undone")
		}
	}

	// 4. Once the marker is gone (it self-expires), SSO logs back in normally.
	{
		req := httptest.NewRequest(http.MethodGet, "/home", nil)
		signCloudReq(req, secret, email, prefix)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if !hasCookie(w.Result(), auth.SessionCookie) {
			t.Fatalf("re-login: expected SSO to mint a fresh session after the marker expired")
		}
	}
}

// TestLogoutMarkerChecksRemoteUser: the SSO middleware checks that a present
// Remote-User is exactly the signed identity before it honours the logout
// marker. With the marker and a consistent request it falls through
// unauthenticated (logout holds); with the marker and a differing, empty or
// repeated Remote-User it refuses with 403 like any other inconsistent
// request.
func TestLogoutMarkerChecksRemoteUser(t *testing.T) {
	const secret = "test-sso-secret"
	const email = "alice@example.com"
	const prefix = "/h/test/app/lern"

	app, cleanup := setupTest(t)
	defer cleanup()
	app.Sessions = auth.NewSessionStore()
	app.Outpost = models.OutpostConfig{SSOSecret: secret}
	if _, err := app.DB.Exec("UPDATE students SET email = ? WHERE id = ?", email, "S001"); err != nil {
		t.Fatal(err)
	}
	reached := false
	handler := app.OutpostSSO(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		w.WriteHeader(http.StatusOK)
	}))
	marker := &http.Cookie{Name: auth.LogoutCookie, Value: "1"}

	run := func(remote []string) (int, bool, bool) {
		reached = false
		req := httptest.NewRequest(http.MethodGet, "/home", nil)
		signCloudReq(req, secret, email, prefix)
		if remote != nil {
			req.Header["Remote-User"] = remote
		}
		req.AddCookie(marker)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w.Code, reached, hasCookie(w.Result(), auth.SessionCookie)
	}

	if code, ok, minted := run(nil); code != http.StatusOK || !ok || minted {
		t.Errorf("logout marker, consistent request: status %d reached %v minted %v, want 200, reached, no session", code, ok, minted)
	}
	for name, remote := range map[string][]string{
		"differing": {"mallory@example.com"},
		"empty":     {""},
		"repeated":  {email, email},
	} {
		if code, ok, minted := run(remote); code != http.StatusForbidden || ok || minted {
			t.Errorf("logout marker, %s Remote-User: status %d reached %v minted %v, want 403, not reached, no session", name, code, ok, minted)
		}
	}
}

// TestSignedAnonymousRequestCarriesNoSession: a verified cloud request that
// continues as anonymous (the logout marker is present, or the signed
// principal is empty) reaches the routes with no session at all, even when it
// carries an unrelated session cookie such as a LAN admin's. Logout and the
// login form keep working on both branches.
func TestSignedAnonymousRequestCarriesNoSession(t *testing.T) {
	const secret = "test-sso-secret"
	const email = "alice@example.com"
	const prefix = "/h/test/app/lern"

	app, cleanup := setupTest(t)
	defer cleanup()
	app.Sessions = auth.NewSessionStore()
	app.Outpost = models.OutpostConfig{SSOSecret: secret}
	if _, err := app.DB.Exec("UPDATE students SET email = ? WHERE id = ?", email, "S001"); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := app.RegisterRoutes(mux, staticFS); err != nil {
		t.Fatal(err)
	}
	handler := app.OutpostSSO(mux)
	adminTok := app.Sessions.CreateWithDisplayName("lanadmin", "admin", "", "", "LAN Admin")
	marker := &http.Cookie{Name: auth.LogoutCookie, Value: "1"}

	branches := map[string]func(*http.Request){
		"logout marker": func(r *http.Request) {
			signCloudReq(r, secret, email, prefix)
			r.AddCookie(marker)
		},
		"empty principal": func(r *http.Request) {
			signCloudReq(r, secret, "", prefix)
			r.Header.Del("Remote-User")
		},
	}
	for name, sign := range branches {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/attendees", nil)
			sign(req)
			req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: adminTok})
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != http.StatusUnauthorized {
				t.Errorf("admin API with a LAN admin cookie: status %d, want 401 (anonymous)", w.Code)
			}

			req = httptest.NewRequest(http.MethodGet, "/", nil)
			sign(req)
			req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: adminTok})
			w = httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != http.StatusOK || hasCookie(w.Result(), auth.SessionCookie) {
				t.Errorf("login form: status %d, minted %v, want 200 and no session", w.Code, hasCookie(w.Result(), auth.SessionCookie))
			}

			req = httptest.NewRequest(http.MethodGet, "/logout", nil)
			sign(req)
			w = httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != http.StatusFound || !hasCookie(w.Result(), auth.LogoutCookie) {
				t.Errorf("logout: status %d, marker %v, want 302 with the marker", w.Code, hasCookie(w.Result(), auth.LogoutCookie))
			}
		})
	}
	if _, ok := app.Sessions.Get(adminTok); !ok {
		t.Error("the LAN admin session itself must stay valid on the LAN")
	}
}
