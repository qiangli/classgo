package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"classgo/internal/auth"
	"classgo/internal/models"
)

// TestLANOnlyRoutesBlockedOverCloud proves that RequireLAN-wrapped routes are
// 404'd for cloud-tunnel callers (X-Forwarded-Prefix set) but reachable for
// LAN-direct callers — classgo, not outpost's lan_only_paths list, is now the
// authoritative enforcer of LAN-only access. signCloudReq is shared with
// logout_cloud_test.go.
func TestLANOnlyRoutesBlockedOverCloud(t *testing.T) {
	const secret = "test-sso-secret"
	const email = "alice@example.com"
	const prefix = "/h/test/app/lern"

	app, cleanup := setupTest(t)
	defer cleanup()
	app.Sessions = auth.NewSessionStore()
	app.Outpost = models.OutpostConfig{SSOSecret: secret}

	// Give a roster student the SSO email so OutpostSSO mints a session and
	// passes through to the mux (a non-roster email is rejected at the SSO gate
	// with 403, which would mask the RequireLAN 404 we're testing).
	if _, err := app.DB.Exec("UPDATE students SET email = ? WHERE id = ?", email, "S001"); err != nil {
		t.Fatal(err)
	}

	// Mirror main.go's wiring: the LAN-only physical-presence surfaces are
	// wrapped in RequireLAN; the cloud-reachable surfaces are not. The whole
	// mux sits behind OutpostSSO exactly as in main.go.
	mux := http.NewServeMux()
	mux.HandleFunc("/kiosk", app.RequireLAN(app.HandleKiosk))
	mux.HandleFunc("/api/checkin", app.RequireLAN(app.HandleCheckIn))
	mux.HandleFunc("/api/checkout", app.RequireLAN(app.HandleCheckOut))
	mux.HandleFunc("/api/status", app.RequireLAN(app.HandleStatus))
	mux.HandleFunc("/api/teacher/checkin", app.RequireLAN(app.HandleTeacherCheckIn))
	mux.HandleFunc("/api/teacher/checkout", app.RequireLAN(app.HandleTeacherCheckOut))
	mux.HandleFunc("/api/teacher/status", app.RequireLAN(app.HandleTeacherStatus))
	mux.HandleFunc("/api/pin/check", app.RequireLAN(app.HandlePINCheck))
	mux.HandleFunc("/api/student/pin/setup", app.RequireLAN(app.HandleStudentPINSetup))
	// Cloud-reachable — must NOT be blocked.
	mux.HandleFunc("/home", app.HandleHome)
	mux.HandleFunc("/api/version", app.HandleVersion)
	handler := app.OutpostSSO(mux)

	lanOnly := []string{
		"/kiosk",
		"/api/checkin",
		"/api/checkout",
		"/api/status",
		"/api/teacher/checkin",
		"/api/teacher/checkout",
		"/api/teacher/status",
		"/api/pin/check",
		"/api/student/pin/setup",
	}

	// 1. Over the cloud tunnel (signed), every LAN-only route is 404.
	for _, path := range lanOnly {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		signCloudReq(req, secret, email, prefix)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("cloud %s: got status %d, want 404 (RequireLAN should block)", path, w.Code)
		}
	}

	// 2. LAN-direct (no X-Forwarded-Prefix), the same routes are NOT 404 —
	//    they reach their handler (which may 200/400/405, but never 404).
	for _, path := range lanOnly {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code == http.StatusNotFound {
			t.Errorf("LAN %s: got 404, want the handler to run (RequireLAN must allow LAN-direct)", path)
		}
	}

	// 3. Regression guard: cloud-reachable routes must stay reachable over the
	//    tunnel (the wrap list didn't over-reach).
	for _, path := range []string{"/home", "/api/version"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		signCloudReq(req, secret, email, prefix)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code == http.StatusNotFound {
			t.Errorf("cloud %s: got 404, want reachable (must not be treated as LAN-only)", path)
		}
	}
}
