package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"classgo/internal/auth"
	"classgo/internal/database"
	"classgo/internal/handlers"
	"classgo/internal/models"
	"classgo/internal/scheduler"

	"github.com/go-co-op/gocron/v2"
	"github.com/gorilla/websocket"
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

	mux := http.NewServeMux()
	if err := app.RegisterRoutes(mux, staticFS); err != nil {
		t.Fatal(err)
	}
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
		"/api/tracker/due",
		"/api/tracker/respond",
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

// TestSuperadminIsLANOnly proves superadmin access is LAN-only on every path:
// the admin login page and API are LAN-only, the switcher refuses to add an
// admin identity over the cloud tunnel, and RequireSuperAdminAPI answers 404
// to a cloud-tunnel request even with a superadmin session made on the LAN.
func TestSuperadminIsLANOnly(t *testing.T) {
	const prefix = "/h/test/app/lern"

	app, cleanup := setupTest(t)
	defer cleanup()
	app.Sessions = auth.NewSessionStore()

	mux := http.NewServeMux()
	if err := app.RegisterRoutes(mux, staticFS); err != nil {
		t.Fatal(err)
	}
	handler := app.OutpostSSO(mux)

	token := app.Sessions.Create("owner", "admin", "", "")
	app.Sessions.SetSuperAdmin(token)
	cookie := &http.Cookie{Name: "classgo_session", Value: token}

	do := func(method, path, body string, cloud bool) *httptest.ResponseRecorder {
		var req *http.Request
		if body != "" {
			req = httptest.NewRequest(method, path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
		} else {
			req = httptest.NewRequest(method, path, nil)
		}
		req.AddCookie(cookie)
		if cloud {
			req.Header.Set("X-Forwarded-Prefix", prefix)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}

	// The admin login page and its API are LAN-only.
	for _, path := range []string{"/admin/login", "/admin/api/login"} {
		if w := do(http.MethodGet, path, "", true); w.Code != http.StatusNotFound {
			t.Errorf("cloud %s: status %d, want 404", path, w.Code)
		}
		if w := do(http.MethodGet, path, "", false); w.Code == http.StatusNotFound {
			t.Errorf("LAN %s: status 404, want the handler to run", path)
		}
	}
	if w := do(http.MethodPost, "/admin/api/login", `{"username":"owner","password":"x"}`, true); w.Code != http.StatusNotFound {
		t.Errorf("cloud POST /admin/api/login: status %d, want 404", w.Code)
	}

	// The switcher adds an admin identity on the LAN only.
	w := do(http.MethodPost, "/api/account/add", `{"type":"admin","username":"owner","password":"x"}`, true)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "local network only") {
		t.Errorf("cloud account add admin: status %d body %s, want 403 local network only", w.Code, w.Body.String())
	}

	// Superadmin routes answer the LAN superadmin session on the LAN only.
	for _, path := range []string{"/api/v1/purge/preview?type=students", "/api/v1/restore"} {
		if w := do(http.MethodGet, path, "", true); w.Code != http.StatusNotFound {
			t.Errorf("cloud %s with a superadmin session: status %d, want 404", path, w.Code)
		}
		if w := do(http.MethodGet, path, "", false); w.Code == http.StatusNotFound || w.Code == http.StatusForbidden || w.Code == http.StatusUnauthorized {
			t.Errorf("LAN %s with a superadmin session: status %d, want the handler to run", path, w.Code)
		}
	}
}

// TestUserSearchRequiresAdmin: the people search across students, parents and
// teachers answers an admin session only: 401 without a session, 403 for a
// user session, results for an admin.
func TestUserSearchRequiresAdmin(t *testing.T) {
	app, cleanup := setupTest(t)
	defer cleanup()
	app.Sessions = auth.NewSessionStore()
	mux := http.NewServeMux()
	if err := app.RegisterRoutes(mux, staticFS); err != nil {
		t.Fatal(err)
	}
	get := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/users/search?q=alice", nil)
		if token != "" {
			req.AddCookie(&http.Cookie{Name: "classgo_session", Value: token})
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}
	if w := get(""); w.Code != http.StatusUnauthorized {
		t.Errorf("anonymous: status %d, want 401", w.Code)
	}
	if w := get(app.Sessions.Create("s001", "user", "student", "S001")); w.Code != http.StatusForbidden {
		t.Errorf("student: status %d, want 403", w.Code)
	}
	w := get(app.Sessions.Create("pat", "admin", "", ""))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"S001"`) {
		t.Errorf("admin: status %d body %s, want 200 with S001", w.Code, w.Body.String())
	}
}

// TestSchedulerWebSocketSameOrigin: the scheduler monitor's WebSocket
// upgrades a superadmin's handshake only from a page of this server (exactly
// one valid http(s) Origin whose scheme, host and effective port equal the
// request's; the scheme is https over TLS or by the X-Forwarded-Proto of a
// loopback peer) or from a client that sends no Origin; any other origin, and
// a present but empty, malformed or repeated Origin, is refused before the
// upgrade.
func TestSchedulerWebSocketSameOrigin(t *testing.T) {
	app, cleanup := setupTest(t)
	defer cleanup()
	app.Sessions = auth.NewSessionStore()
	sched, err := gocron.NewScheduler()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sched.Shutdown() })
	monitor := scheduler.NewHandler(sched)
	t.Cleanup(monitor.Shutdown)
	mux := http.NewServeMux()
	app.RegisterSchedulerRoutes(mux, monitor)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	token := app.Sessions.Create("owner", "admin", "", "")
	app.Sessions.SetSuperAdmin(token)
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/scheduler/ws"
	host := strings.TrimPrefix(srv.URL, "http://")

	_, port, _ := strings.Cut(host, ":")
	for _, tc := range []struct {
		name    string
		origins []string // nil: no Origin header
		host    string   // the request's Host, when not the server's
		proto   string   // X-Forwarded-Proto, sent by the loopback peer
		want    int
	}{
		{"same origin", []string{"http://" + host}, "", "", http.StatusSwitchingProtocols},
		{"same origin, other letter case", []string{"HTTP://" + strings.ToUpper(host)}, "", "", http.StatusSwitchingProtocols},
		{"no origin", nil, "", "", http.StatusSwitchingProtocols},
		{"other origin", []string{"http://other.example"}, "", "", http.StatusForbidden},
		{"same host name, other port", []string{"http://127.0.0.1:1"}, "", "", http.StatusForbidden},
		{"null origin", []string{"null"}, "", "", http.StatusForbidden},
		{"scheme mismatch", []string{"https://" + host}, "", "", http.StatusForbidden},
		{"scheme from the trusted forwarded proto", []string{"https://" + host}, "", "https", http.StatusSwitchingProtocols},
		{"forwarded proto https, http origin", []string{"http://" + host}, "", "https", http.StatusForbidden},
		{"default port written out", []string{"http://classgo.test:80"}, "classgo.test", "", http.StatusSwitchingProtocols},
		{"default port of the other scheme", []string{"http://classgo.test:443"}, "classgo.test", "", http.StatusForbidden},
		{"port mismatch", []string{"http://127.0.0.1:" + port + "0"}, "", "", http.StatusForbidden},
		{"present but empty", []string{""}, "", "", http.StatusForbidden},
		{"repeated", []string{"http://" + host, "http://" + host}, "", "", http.StatusForbidden},
		{"two origins in one value", []string{"http://" + host + ", http://" + host}, "", "", http.StatusForbidden},
		{"malformed: not http", []string{"ftp://" + host}, "", "", http.StatusForbidden},
		{"malformed: path", []string{"http://" + host + "/admin"}, "", "", http.StatusForbidden},
		{"malformed: user info", []string{"http://u@" + host}, "", "", http.StatusForbidden},
		{"malformed: empty port", []string{"http://127.0.0.1:"}, "", "", http.StatusForbidden},
		{"malformed: bad port", []string{"http://127.0.0.1:99999"}, "", "", http.StatusForbidden},
		{"IPv6 literal in brackets", []string{"http://[::1]:8080"}, "[::1]:8080", "", http.StatusSwitchingProtocols},
		{"IPv6 literal, default port", []string{"http://[2001:db8::1]"}, "[2001:db8::1]", "", http.StatusSwitchingProtocols},
		{"brackets around a name", []string{"http://[classgo.test]"}, "[classgo.test]", "", http.StatusForbidden},
		{"brackets around a name, with port", []string{"http://[classgo.test]:8080"}, "[classgo.test]:8080", "", http.StatusForbidden},
		{"brackets around IPv4", []string{"http://[127.0.0.1]:" + port}, "[127.0.0.1]:" + port, "", http.StatusForbidden},
		{"IPv4-mapped IPv6 literal in brackets", []string{"http://[::ffff:127.0.0.1]"}, "[::ffff:127.0.0.1]", "", http.StatusSwitchingProtocols},
		{"zoned IPv6 literal", []string{"http://[fe80::1%25eth0]"}, "[fe80::1%25eth0]", "", http.StatusForbidden},
		{"unclosed bracket", []string{"http://[::1"}, "[::1", "", http.StatusForbidden},
		{"empty brackets", []string{"http://[]:8080"}, "[]:8080", "", http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := http.Header{}
			h.Set("Cookie", "classgo_session="+token)
			if tc.origins != nil {
				h["Origin"] = tc.origins
			}
			if tc.host != "" {
				h.Set("Host", tc.host)
			}
			if tc.proto != "" {
				h.Set("X-Forwarded-Proto", tc.proto)
			}
			conn, resp, err := websocket.DefaultDialer.Dial(wsURL, h)
			if conn != nil {
				conn.Close()
			}
			if resp == nil {
				t.Fatalf("no response: %v", err)
			}
			if resp.StatusCode != tc.want {
				t.Errorf("status %d, want %d (err %v)", resp.StatusCode, tc.want, err)
			}
		})
	}
}

// superadminHandler registers the routes behind the SSO middleware and returns
// a request helper that sends the given session cookie, from the LAN or (cloud)
// through the tunnel.
func superadminHandler(t *testing.T, app *handlers.App) func(method, path, body, token string, cloud bool) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	if err := app.RegisterRoutes(mux, staticFS); err != nil {
		t.Fatal(err)
	}
	handler := app.OutpostSSO(mux)
	return func(method, path, body, token string, cloud bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "classgo_session", Value: token})
		if cloud {
			req.Header.Set("X-Forwarded-Prefix", "/h/test/app/lern")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
}

// TestImportPreviewExecuteControl: the admin page's import preview offers
// the Execute control only to a superadmin on the LAN; every other admin (a
// plain admin anywhere, the superadmin's session over the cloud tunnel) sees
// a note that executing an import is a superadmin action on the local
// network instead.
func TestImportPreviewExecuteControl(t *testing.T) {
	app, cleanup := setupTest(t)
	defer cleanup()
	app.Sessions = auth.NewSessionStore()
	do := superadminHandler(t, app)

	super := app.Sessions.Create("owner", "admin", "", "")
	app.Sessions.SetSuperAdmin(super)
	admin := app.Sessions.Create("pat", "admin", "", "")
	for _, tc := range []struct {
		name    string
		token   string
		cloud   bool
		control bool
	}{
		{"LAN superadmin", super, false, true},
		{"cloud superadmin session", super, true, false},
		{"LAN admin", admin, false, false},
		{"cloud admin", admin, true, false},
	} {
		w := do(http.MethodGet, "/admin", "", tc.token, tc.cloud)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: GET /admin status %d", tc.name, w.Code)
		}
		body := w.Body.String()
		if !strings.Contains(body, `id="import-execute-area"`) {
			t.Fatalf("%s: the page has no import execute area", tc.name)
		}
		hasControl := strings.Contains(body, `id="import-execute-btn"`)
		hasNote := strings.Contains(body, `id="import-execute-note"`) && strings.Contains(body, "Executing an import is a superadmin action on the local network.")
		if hasControl != tc.control || hasNote == tc.control {
			t.Errorf("%s: Execute control %v, note %v; want control %v", tc.name, hasControl, hasNote, tc.control)
		}
	}
}

// TestDataDeleteIsLANOnly: the delete action of /api/v1/data is a superadmin
// action and so LAN-only: a cloud-tunnel request gets 404 whatever its session
// and deletes nothing; on the LAN a superadmin deletes and a plain admin gets
// 403. Saving stays open to a plain admin, through the cloud tunnel too.
func TestDataDeleteIsLANOnly(t *testing.T) {
	app, cleanup := setupTest(t)
	defer cleanup()
	app.Sessions = auth.NewSessionStore()
	do := superadminHandler(t, app)

	super := app.Sessions.Create("owner", "admin", "", "")
	app.Sessions.SetSuperAdmin(super)
	admin := app.Sessions.Create("pat", "admin", "", "")

	deleted := func(id string) bool {
		var d int
		if err := app.DB.QueryRow("SELECT COALESCE(deleted,0) FROM students WHERE id = ?", id).Scan(&d); err != nil {
			t.Fatal(err)
		}
		return d == 1
	}
	del := `{"action":"delete","type":"students","id":"S001"}`

	if w := do(http.MethodPost, "/api/v1/data", del, super, true); w.Code != http.StatusNotFound {
		t.Errorf("cloud delete with a superadmin session: status %d, want 404", w.Code)
	}
	if deleted("S001") {
		t.Fatal("cloud delete with a superadmin session deleted S001")
	}
	if w := do(http.MethodPost, "/api/v1/data", del, admin, false); w.Code != http.StatusForbidden {
		t.Errorf("LAN delete with a plain admin session: status %d, want 403", w.Code)
	}
	if w := do(http.MethodPost, "/api/v1/data", del, super, false); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"ok":true`) {
		t.Errorf("LAN delete with a superadmin session: status %d body %s, want 200 ok", w.Code, w.Body.String())
	}
	if !deleted("S001") {
		t.Error("LAN delete with a superadmin session left S001 active")
	}

	save := `{"action":"save","type":"students","original_id":"","data":{"id":"S777","first_name":"Cloud","last_name":"Saved"}}`
	if w := do(http.MethodPost, "/api/v1/data", save, admin, true); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"ok":true`) {
		t.Errorf("cloud save with a plain admin session: status %d body %s, want 200 ok", w.Code, w.Body.String())
	}
}

// TestTrackerItemDeleteIsLANOnly: deleting a global tracker item is a
// superadmin action registered behind RequireSuperAdminAPI: over the cloud
// tunnel 404 whatever the session (the item stays); on the LAN a plain admin
// gets 403 and the superadmin deletes it. The admin page offers its
// superadmin controls on the LAN only.
func TestTrackerItemDeleteIsLANOnly(t *testing.T) {
	app, cleanup := setupTest(t)
	defer cleanup()
	app.Sessions = auth.NewSessionStore()
	do := superadminHandler(t, app)

	super := app.Sessions.Create("owner", "admin", "", "")
	app.Sessions.SetSuperAdmin(super)
	admin := app.Sessions.Create("pat", "admin", "", "")

	id, err := database.SaveTrackerItem(app.DB, models.TrackerItem{
		Name: "LAN Only Task", Priority: "medium", Recurrence: "daily", Type: models.TaskTypeTodo, Active: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"id":%d}`, id)
	active := func() int {
		items, err := database.ListTrackerItems(app.DB, false)
		if err != nil {
			t.Fatal(err)
		}
		return len(items)
	}

	for _, tok := range []string{super, admin} {
		if w := do(http.MethodPost, "/api/v1/tracker/items/delete", body, tok, true); w.Code != http.StatusNotFound {
			t.Errorf("cloud tracker item delete: status %d, want 404", w.Code)
		}
	}
	if active() != 1 {
		t.Fatal("a cloud tracker item delete removed the item")
	}
	if w := do(http.MethodPost, "/api/v1/tracker/items/delete", body, admin, false); w.Code != http.StatusForbidden {
		t.Errorf("LAN tracker item delete by a plain admin: status %d, want 403", w.Code)
	}
	if w := do(http.MethodPost, "/api/v1/tracker/items/delete", body, super, false); w.Code != http.StatusOK {
		t.Errorf("LAN tracker item delete by the superadmin: status %d body %s, want 200", w.Code, w.Body.String())
	}
	if active() != 0 {
		t.Error("LAN tracker item delete by the superadmin left the item active")
	}

	if w := do(http.MethodGet, "/admin", "", super, false); !strings.Contains(w.Body.String(), "const IS_SUPER_ADMIN = true") {
		t.Errorf("LAN admin page for the superadmin: status %d, want the superadmin controls", w.Code)
	}
	if w := do(http.MethodGet, "/admin", "", super, true); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "const IS_SUPER_ADMIN = false") {
		t.Errorf("cloud admin page for a superadmin session: status %d, want 200 without the superadmin controls", w.Code)
	}
}

// TestDataSaveKeepsDeletionState: an ordinary save through /api/v1/data owns
// the record's fields, never its deletion state. Saving a deleted record of
// any of the five types, with or without "deleted":false in the data, keeps
// it deleted with its deleted_at and deleted_by; "deleted":true on a live
// record does not delete it. Deletion state changes only through the
// superadmin delete action and restore.
func TestDataSaveKeepsDeletionState(t *testing.T) {
	app, cleanup := setupTest(t)
	defer cleanup()
	app.Sessions = auth.NewSessionStore()
	do := superadminHandler(t, app)
	admin := app.Sessions.Create("pat", "admin", "", "")

	seed := []string{
		`INSERT OR IGNORE INTO parents (id, first_name, last_name) VALUES ('P900', 'Pa', 'Rent')`,
		`INSERT OR IGNORE INTO teachers (id, first_name, last_name) VALUES ('T900', 'Te', 'Acher')`,
		`INSERT OR IGNORE INTO rooms (id, name) VALUES ('R900', 'Room')`,
		`INSERT OR IGNORE INTO schedules (id, day_of_week, start_time, end_time) VALUES ('SC900', 'Monday', '10:00', '11:00')`,
		`INSERT OR IGNORE INTO students (id, first_name, last_name) VALUES ('S900', 'Live', 'One')`,
	}
	for _, q := range seed {
		if _, err := app.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct{ table, id, data string }{
		{"students", "S001", `"first_name":"Alice","last_name":"Edited"`},
		{"parents", "P900", `"first_name":"Pa","last_name":"Edited"`},
		{"teachers", "T900", `"first_name":"Te","last_name":"Edited"`},
		{"rooms", "R900", `"name":"Edited Room"`},
		{"schedules", "SC900", `"day_of_week":"Tuesday","start_time":"10:00","end_time":"11:00"`},
	}
	state := func(table, id string) (int, string, string) {
		var d int
		var at, by string
		if err := app.DB.QueryRow("SELECT deleted, COALESCE(deleted_at,''), COALESCE(deleted_by,'') FROM "+table+" WHERE id = ?", id).Scan(&d, &at, &by); err != nil {
			t.Fatal(err)
		}
		return d, at, by
	}
	for _, c := range cases {
		if _, err := app.DB.Exec("UPDATE "+c.table+" SET deleted = 1, deleted_at = '2026-01-02 03:04:05', deleted_by = 'owner' WHERE id = ?", c.id); err != nil {
			t.Fatal(err)
		}
		for _, extra := range []string{"", `,"deleted":false`} {
			body := fmt.Sprintf(`{"action":"save","type":%q,"original_id":%q,"data":{"id":%q,%s%s}}`, c.table, c.id, c.id, c.data, extra)
			if w := do(http.MethodPost, "/api/v1/data", body, admin, false); w.Code != http.StatusOK {
				t.Fatalf("%s save: status %d body %s", c.table, w.Code, w.Body.String())
			}
			if d, at, by := state(c.table, c.id); d != 1 || at != "2026-01-02 03:04:05" || by != "owner" {
				t.Errorf("%s save%s of a deleted record: deleted=%d at=%q by=%q, want 1, the original time and owner", c.table, extra, d, at, by)
			}
		}
	}

	body := `{"action":"save","type":"students","original_id":"S900","data":{"id":"S900","first_name":"Live","last_name":"One","deleted":true}}`
	if w := do(http.MethodPost, "/api/v1/data", body, admin, true); w.Code != http.StatusOK {
		t.Fatalf("cloud save: status %d body %s", w.Code, w.Body.String())
	}
	if d, at, by := state("students", "S900"); d != 0 || at != "" || by != "" {
		t.Errorf("save with deleted:true deleted a live record: deleted=%d at=%q by=%q", d, at, by)
	}
	var last string
	app.DB.QueryRow("SELECT last_name FROM students WHERE id = 'S001'").Scan(&last)
	if last != "Edited" {
		t.Errorf("save did not update the record's fields: last_name=%q", last)
	}
}

// TestTrackerDeleteScope: deleting a personal tracker item needs a login and
// writes only the caller's own scope; library assignment reads and retires
// only an unassigned personal template; a center-scoped item is never
// deleted, copied or retired outside the superadmin route.
func TestTrackerDeleteScope(t *testing.T) {
	app, cleanup := setupTest(t)
	defer cleanup()
	app.Sessions = auth.NewSessionStore()
	do := superadminHandler(t, app)

	student := app.Sessions.Create("s001", "user", "student", "S001")
	teacher := app.Sessions.Create("t001", "user", "teacher", "T001")
	other := app.Sessions.Create("t002", "user", "teacher", "T002")
	admin := app.Sessions.Create("pat", "admin", "", "")

	center, err := database.SaveTrackerItem(app.DB, models.TrackerItem{
		Name: "Center Task", Priority: "medium", Recurrence: "daily", Type: models.TaskTypeTodo, Active: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	personal := func(studentID, createdBy string) int64 {
		id, err := database.SaveStudentTrackerItem(app.DB, models.StudentTrackerItem{
			StudentID: studentID, Name: "Item", Priority: "low", Recurrence: "none",
			CreatedBy: createdBy, OwnerType: "teacher", Type: models.TaskTypeTask, Active: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	isDeleted := func(id int64) bool {
		var d int
		if err := app.DB.QueryRow("SELECT deleted FROM task_items WHERE id = ?", id).Scan(&d); err != nil {
			t.Fatal(err)
		}
		return d == 1
	}
	del := func(id int64, tok string) int {
		return do(http.MethodPost, "/api/tracker/student-items/delete", fmt.Sprintf(`{"id":%d}`, id), tok, false).Code
	}

	mine := personal("S001", "T001")
	if c := del(mine, ""); c != http.StatusUnauthorized || isDeleted(mine) {
		t.Errorf("anonymous personal delete: status %d deleted %v, want 401 and kept", c, isDeleted(mine))
	}
	if c := del(mine, student); c != http.StatusForbidden || isDeleted(mine) {
		t.Errorf("student deleting a teacher's item: status %d, want 403 and kept", c)
	}
	if c := del(mine, other); c != http.StatusForbidden || isDeleted(mine) {
		t.Errorf("another teacher deleting the item: status %d, want 403 and kept", c)
	}
	for _, tok := range []string{"", student, teacher, admin} {
		if c := del(center, tok); c == http.StatusOK || isDeleted(center) {
			t.Errorf("center item through the personal delete route: status %d deleted %v", c, isDeleted(center))
		}
	}
	if c := del(mine, teacher); c != http.StatusOK || !isDeleted(mine) {
		t.Errorf("owner delete: status %d, want 200 and deleted", c)
	}
	own := personal("S001", "S001")
	if c := del(own, student); c != http.StatusOK || !isDeleted(own) {
		t.Errorf("student deleting their own item: status %d, want 200 and deleted", c)
	}
	anyItem := personal("S002", "T002")
	if c := del(anyItem, admin); c != http.StatusOK || !isDeleted(anyItem) {
		t.Errorf("admin deleting a personal item: status %d, want 200 and deleted", c)
	}

	assign := func(id int64, tok string) int {
		return do(http.MethodPost, "/api/dashboard/assign-library-item", fmt.Sprintf(`{"item_id":%d,"student_ids":["S002"]}`, id), tok, false).Code
	}
	count := func() int {
		var n int
		app.DB.QueryRow("SELECT COUNT(*) FROM task_items WHERE student_id = 'S002' AND name = 'Center Task' AND deleted = 0").Scan(&n)
		return n
	}
	for _, tok := range []string{teacher, admin} {
		if c := assign(center, tok); c != http.StatusNotFound || isDeleted(center) || count() != 0 {
			t.Errorf("assigning a center item as a library item: status %d deleted %v copies %d, want 404, kept, none", c, isDeleted(center), count())
		}
	}
	lib := personal("", "T001")
	if c := assign(lib, other); c != http.StatusForbidden || isDeleted(lib) {
		t.Errorf("another teacher assigning the template: status %d, want 403 and kept", c)
	}
	if c := assign(lib, teacher); c != http.StatusOK || !isDeleted(lib) {
		t.Errorf("owner assigning the template: status %d deleted %v, want 200 and retired", c, isDeleted(lib))
	}
	assigned := personal("S001", "T001")
	if c := assign(assigned, teacher); c != http.StatusOK || isDeleted(assigned) {
		t.Errorf("copying an assigned item: status %d deleted %v, want 200 and kept", c, isDeleted(assigned))
	}
	if !isDeleted(mine) || isDeleted(center) {
		t.Error("final state: the center item must stay live")
	}
}

// TestImportExecuteIsSuperAdminOnly: executing a staged import is a
// superadmin action through the shared check: 404 over the cloud tunnel
// whatever the session, 401 without a session, 403 for a plain admin on the
// LAN. Uploading and previewing stays open to every admin, cloud included.
func TestImportExecuteIsSuperAdminOnly(t *testing.T) {
	app, cleanup := setupTest(t)
	defer cleanup()
	app.Sessions = auth.NewSessionStore()
	do := superadminHandler(t, app)

	super := app.Sessions.Create("owner", "admin", "", "")
	app.Sessions.SetSuperAdmin(super)
	admin := app.Sessions.Create("pat", "admin", "", "")
	body := `{"upload_id":"missing"}`

	for _, tok := range []string{super, admin, ""} {
		if w := do(http.MethodPost, "/api/v1/import/execute", body, tok, true); w.Code != http.StatusNotFound {
			t.Errorf("cloud execute: status %d, want 404", w.Code)
		}
	}
	if w := do(http.MethodPost, "/api/v1/import/execute", body, "", false); w.Code != http.StatusUnauthorized {
		t.Errorf("LAN execute without a session: status %d, want 401", w.Code)
	}
	if w := do(http.MethodPost, "/api/v1/import/execute", body, admin, false); w.Code != http.StatusForbidden {
		t.Errorf("LAN execute by a plain admin: status %d, want 403", w.Code)
	}
	// The superadmin reaches the handler, which reports the unknown upload.
	if w := do(http.MethodPost, "/api/v1/import/execute", body, super, false); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "upload the file again") {
		t.Errorf("LAN execute by the superadmin: status %d body %s, want 400 from the handler", w.Code, w.Body.String())
	}
	// Upload stays an admin route on the LAN and over the cloud: a plain
	// admin reaches the handler (400 for a request without a file).
	for _, cloud := range []bool{false, true} {
		if w := do(http.MethodPost, "/api/v1/import/upload", "", admin, cloud); w.Code != http.StatusBadRequest {
			t.Errorf("upload by a plain admin (cloud %v): status %d body %s, want 400 from the handler", cloud, w.Code, w.Body.String())
		}
	}
}
