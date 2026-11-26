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

	// The full middleware-wrapped surface, just like main.go wires it.
	mux := http.NewServeMux()
	mux.HandleFunc("/logout", app.HandleLogout)
	mux.HandleFunc("/home", app.HandleHome)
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
