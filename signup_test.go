package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"classgo/internal/auth"
	"classgo/internal/database"
	"classgo/internal/handlers"
	"classgo/internal/models"
	"classgo/internal/users"
)

// setupSignupTest creates a test app with the local users store for signup/login tests.
func setupSignupTest(t *testing.T) (*handlers.App, func()) {
	t.Helper()

	app, baseCleanup := setupTest(t)
	app.Sessions = auth.NewSessionStore()

	// Insert test students with full names for signup tests. Emails are
	// pre-populated because login is now email-keyed; the signup tests
	// that auto-create a student exercise the email-on-create path.
	app.DB.Exec("INSERT OR REPLACE INTO students (id, first_name, last_name, email, active) VALUES ('S010', 'Grace', 'Lee', 'grace@example.com', 1)")
	app.DB.Exec("INSERT OR REPLACE INTO students (id, first_name, last_name, email, active) VALUES ('S011', 'Henry', 'Kim', 'henry@example.com', 1)")
	app.DB.Exec("INSERT OR REPLACE INTO parents (id, first_name, last_name, email) VALUES ('P010', 'Jennifer', 'Lee', 'jennifer@example.com')")

	app.LoginLimiter = handlers.NewLoginLimiter()

	return app, baseCleanup
}

func signupJSON(app *handlers.App, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.HandleLoginAPI(w, req)
	return w
}

// ==================== SIGNUP ====================

func TestSignup_Success(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	w := signupJSON(app, `{"action":"signup","first_name":"Grace","last_name":"Lee","email":"grace@example.com","password":"pass1234"}`)
	resp := mustDecode(t, w)

	if w.Code != 200 {
		t.Fatalf("expected 200, got %d: %v", w.Code, resp)
	}
	if resp["ok"] != true {
		t.Fatalf("signup failed: %v", resp)
	}
	if resp["redirect"] != "/profile" {
		t.Errorf("expected redirect to /profile, got %v", resp["redirect"])
	}
	if resp["role"] != "user" {
		t.Errorf("expected role=user, got %v", resp["role"])
	}

	// Verify session cookie is set
	cookies := w.Result().Cookies()
	found := false
	for _, c := range cookies {
		if c.Name == auth.SessionCookie && c.Value != "" {
			found = true
		}
	}
	if !found {
		t.Error("expected session cookie to be set after signup")
	}
}

func TestSignup_CaseInsensitive(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	w := signupJSON(app, `{"action":"signup","first_name":"grace","last_name":"lee","email":"grace@example.com","password":"pass1234"}`)
	resp := mustDecode(t, w)

	if resp["ok"] != true {
		t.Fatalf("case-insensitive signup should succeed: %v", resp)
	}
}

func TestSignup_ParentCanSignup(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	w := signupJSON(app, `{"action":"signup","first_name":"Jennifer","last_name":"Lee","email":"jennifer@example.com","password":"pass1234"}`)
	resp := mustDecode(t, w)

	if resp["ok"] != true {
		t.Fatalf("parent signup failed: %v", resp)
	}
}

func TestSignup_DuplicateAccount(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	// First signup succeeds
	signupJSON(app, `{"action":"signup","first_name":"Grace","last_name":"Lee","email":"grace@example.com","password":"pass1234"}`)

	// Second signup should fail
	w := signupJSON(app, `{"action":"signup","first_name":"Grace","last_name":"Lee","email":"grace@example.com","password":"pass5678"}`)
	resp := mustDecode(t, w)

	if resp["ok"] == true {
		t.Fatal("duplicate signup should fail")
	}
	errMsg, _ := resp["error"].(string)
	if !strings.Contains(strings.ToLower(errMsg), "already exists") {
		t.Errorf("expected 'already exists' error, got: %s", errMsg)
	}
}

func TestSignup_NewStudentAutoCreated(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	// Signup with a name not in the system — should auto-create a new student
	w := signupJSON(app, `{"action":"signup","first_name":"Nobody","last_name":"Here","email":"nobody@example.com","password":"pass1234"}`)
	resp := mustDecode(t, w)

	if resp["ok"] != true {
		t.Fatalf("signup for new student should succeed: %v", resp)
	}
	if resp["redirect"] != "/profile" {
		t.Errorf("expected redirect to /profile, got %v", resp["redirect"])
	}

	// Verify student record was created in the database
	var id, firstName, lastName string
	err := app.DB.QueryRow("SELECT id, first_name, last_name FROM students WHERE LOWER(first_name) = 'nobody' AND LOWER(last_name) = 'here'").Scan(&id, &firstName, &lastName)
	if err != nil {
		t.Fatal("expected new student record to be created in DB")
	}
	if id == "" {
		t.Error("expected auto-generated student ID")
	}
}

func TestSignup_MissingFields(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	// Missing last name
	w := signupJSON(app, `{"action":"signup","first_name":"Grace","last_name":"","email":"x@example.com","password":"pass1234"}`)
	if w.Code == 200 {
		resp := mustDecode(t, w)
		if resp["ok"] == true {
			t.Error("signup with empty last name should fail")
		}
	}

	// Missing email
	w = signupJSON(app, `{"action":"signup","first_name":"Grace","last_name":"Lee","email":"","password":"pass1234"}`)
	if w.Code == 200 {
		resp := mustDecode(t, w)
		if resp["ok"] == true {
			t.Error("signup with empty email should fail")
		}
	}

	// Missing password
	w = signupJSON(app, `{"action":"signup","first_name":"Grace","last_name":"Lee","email":"grace@example.com","password":""}`)
	if w.Code == 200 {
		resp := mustDecode(t, w)
		if resp["ok"] == true {
			t.Error("signup with empty password should fail")
		}
	}

	// Short password
	w = signupJSON(app, `{"action":"signup","first_name":"Grace","last_name":"Lee","email":"grace@example.com","password":"abc"}`)
	resp := mustDecode(t, w)
	if resp["ok"] == true {
		t.Error("signup with short password should fail")
	}
}

// ==================== LOGIN ====================

func TestLogin_Success(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	// Signup first
	signupJSON(app, `{"action":"signup","first_name":"Henry","last_name":"Kim","email":"henry@example.com","password":"mypassword"}`)

	// Login
	w := signupJSON(app, `{"action":"login","email":"henry@example.com","password":"mypassword"}`)
	resp := mustDecode(t, w)

	if w.Code != 200 {
		t.Fatalf("expected 200, got %d: %v", w.Code, resp)
	}
	if resp["ok"] != true {
		t.Fatalf("login failed: %v", resp)
	}
	if resp["redirect"] != "/home" {
		t.Errorf("expected redirect to /home, got %v", resp["redirect"])
	}
}

func TestLogin_EmailIsCaseInsensitive(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	signupJSON(app, `{"action":"signup","first_name":"Henry","last_name":"Kim","email":"henry@example.com","password":"mypassword"}`)

	// Mixed-case + leading/trailing whitespace should still resolve.
	w := signupJSON(app, `{"action":"login","email":"  Henry@Example.COM  ","password":"mypassword"}`)
	resp := mustDecode(t, w)
	if resp["ok"] != true {
		t.Fatalf("case-insensitive email login should succeed: %v", resp)
	}
}

func TestLogin_WrongPassword(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	signupJSON(app, `{"action":"signup","first_name":"Henry","last_name":"Kim","email":"henry@example.com","password":"mypassword"}`)

	w := signupJSON(app, `{"action":"login","email":"henry@example.com","password":"wrongpass"}`)
	resp := mustDecode(t, w)

	if resp["ok"] == true {
		t.Fatal("login with wrong password should fail")
	}
}

func TestLogin_NoAccount(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	// S010 has an email row but no Memos account yet — login must fail.
	w := signupJSON(app, `{"action":"login","email":"grace@example.com","password":"anything"}`)
	resp := mustDecode(t, w)

	if resp["ok"] == true {
		t.Fatal("login without account should fail")
	}
}

func TestLogin_UnknownEmail(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	w := signupJSON(app, `{"action":"login","email":"nobody@nowhere.test","password":"anything"}`)
	resp := mustDecode(t, w)

	if resp["ok"] == true {
		t.Fatal("login with unknown email should fail")
	}
}

func TestLogin_CheckHasPassword(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	// Before signup: no password
	w := signupJSON(app, `{"action":"check","email":"grace@example.com"}`)
	resp := mustDecode(t, w)
	if resp["has_password"] != false {
		t.Error("expected has_password=false before signup")
	}

	// After signup: has password
	signupJSON(app, `{"action":"signup","first_name":"Grace","last_name":"Lee","email":"grace@example.com","password":"pass1234"}`)

	w = signupJSON(app, `{"action":"check","email":"grace@example.com"}`)
	resp = mustDecode(t, w)
	if resp["has_password"] != true {
		t.Error("expected has_password=true after signup")
	}
}

func TestSetup_UnknownEmailIsGenericAndCountsAsFailure(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	// Unknown email on the setup path: must not say "User not found"
	// (which would let an attacker enumerate registered emails by
	// probing setup) and must count toward the per-email lockout.
	w := signupJSON(app, `{"action":"setup","email":"nobody-setup@nowhere.test","password":"anything"}`)
	resp := mustDecode(t, w)
	if resp["ok"] == true {
		t.Fatalf("setup with unknown email should fail: %v", resp)
	}
	errMsg, _ := resp["error"].(string)
	if strings.Contains(strings.ToLower(errMsg), "not found") {
		t.Errorf("setup error must not say 'not found' (enumeration leak): %q", errMsg)
	}
	if !strings.Contains(strings.ToLower(errMsg), "not available") {
		t.Errorf("setup error should be the generic 'not available' message, got %q", errMsg)
	}

	// Five total failures (we already burned 1) → 4 more → 6th attempt
	// must be 429 because setup failures share the limiter with login.
	for i := 0; i < 4; i++ {
		signupJSON(app, `{"action":"setup","email":"nobody-setup@nowhere.test","password":"anything"}`)
	}
	w = signupJSON(app, `{"action":"setup","email":"nobody-setup@nowhere.test","password":"anything"}`)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 lockout after 5 setup failures, got %d", w.Code)
	}
}

func TestLogin_RateLimitLocksOutAfterFailures(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	signupJSON(app, `{"action":"signup","first_name":"Henry","last_name":"Kim","email":"henry@example.com","password":"mypassword"}`)

	// Drive the (email, IP) counter past PerEmailMax. The default is 5.
	for i := 0; i < 5; i++ {
		w := signupJSON(app, `{"action":"login","email":"henry@example.com","password":"wrongpass"}`)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, w.Code)
		}
	}

	// Sixth attempt — even with the correct password — must be locked out.
	w := signupJSON(app, `{"action":"login","email":"henry@example.com","password":"mypassword"}`)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 lockout after 5 failures, got %d", w.Code)
	}
	if w.Header().Get("Retry-After") == "" {
		t.Error("expected Retry-After header on lockout response")
	}
}

// TestAccountAdd_RateLimitLocksOutAfterFailures: /api/account/add applies the
// same lockout as /api/login and /admin/api/login. Five failed user adds for
// one account from one address lock it (429 with Retry-After, even with the
// right password); an admin add is refused with 429 before any password check
// while that administrator is locked, sharing the admin login's budget.
func TestAccountAdd_RateLimitLocksOutAfterFailures(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()
	app.Administrators = []models.Administrator{{Username: "pat", Role: "admin"}}

	signupJSON(app, `{"action":"signup","first_name":"Henry","last_name":"Kim","email":"henry@example.com","password":"mypassword"}`)
	token := app.Sessions.Create("p010", "user", "parent", "P010")
	add := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/account/add", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "classgo_session", Value: token})
		w := httptest.NewRecorder()
		app.HandleAccountAdd(w, req)
		return w
	}

	for i := 0; i < 5; i++ {
		if w := add(`{"type":"user","entity_id":"S011","password":"wrongpass"}`); w.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, w.Code)
		}
	}
	w := add(`{"type":"user","entity_id":"s011","password":"mypassword"}`)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("user add: expected 429 after 5 failures, got %d: %s", w.Code, w.Body.String())
	}
	if w.Header().Get("Retry-After") == "" {
		t.Error("expected Retry-After header on lockout response")
	}

	// Another account from the same address is not locked.
	signupJSON(app, `{"action":"signup","first_name":"Grace","last_name":"Lee","email":"grace@example.com","password":"gracepass"}`)
	if w := add(`{"type":"user","entity_id":"S010","password":"gracepass"}`); w.Code != http.StatusOK {
		t.Fatalf("other account: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	// Lock the admin "pat" for this address (as five failed admin logins
	// would, under the admin's stable lockout key "admin:pat"); the admin
	// add then answers 429 before any password check.
	for i := 0; i < 5; i++ {
		app.LoginLimiter.RecordFailure("admin:pat", "192.0.2.1")
	}
	w = add(`{"type":"admin","username":"pat","password":"anything"}`)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("admin add: expected 429 with Retry-After while locked, got %d: %s", w.Code, w.Body.String())
	}
}

// ==================== SIGNUP THEN CHECKIN/CHECKOUT ====================

func TestSignupThenCheckinCheckout(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	// Signup
	w := signupJSON(app, `{"action":"signup","first_name":"Grace","last_name":"Lee","email":"grace@example.com","password":"pass1234"}`)
	resp := mustDecode(t, w)
	if resp["ok"] != true {
		t.Fatalf("signup failed: %v", resp)
	}

	// Check in (check-in doesn't require auth session, just PIN)
	w = postJSON(app.HandleCheckIn, `{"student_name":"Grace Lee","pin":"1234","device_type":"mobile"}`)
	resp = decodeResp(t, w)
	if resp["ok"] != true {
		t.Fatalf("check-in after signup failed: %v", resp)
	}

	// Verify checked in
	w = getJSON(app.HandleStatus, "/api/status?student_name=Grace+Lee")
	resp = decodeResp(t, w)
	if resp["checked_in"] != true {
		t.Error("expected checked_in=true")
	}

	// Check out
	w = postJSON(app.HandleCheckOut, `{"student_name":"Grace Lee","pin":"1234"}`)
	resp = decodeResp(t, w)
	if resp["ok"] != true {
		t.Fatalf("check-out after signup failed: %v", resp)
	}

	// Verify checked out
	w = getJSON(app.HandleStatus, "/api/status?student_name=Grace+Lee")
	resp = decodeResp(t, w)
	if resp["checked_out"] != true {
		t.Error("expected checked_out=true")
	}
}

// ==================== PROFILE ACCESS AFTER SIGNUP ====================

func TestSignup_ProfileAccessControl(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	// Signup as student
	signupJSON(app, `{"action":"signup","first_name":"Grace","last_name":"Lee","email":"grace@example.com","password":"pass1234"}`)

	// Access own profile via API
	req := reqWithSession(http.MethodGet, "/api/v1/user/profile?student_id=S010", "", app, "user", "student", "S010")
	w := doReq(app.HandleUserProfile, req)
	resp := mustDecode(t, w)

	if resp["ok"] != true {
		t.Fatalf("student should access own profile: %v", resp)
	}
	if resp["is_empty_profile"] != true {
		t.Error("new signup should have empty profile")
	}

	// Student always resolves to own profile regardless of student_id param
	// (resolveStudentID returns sess.EntityID for students, ignoring query param)
	req = reqWithSession(http.MethodGet, "/api/v1/user/profile?student_id=S011", "", app, "user", "student", "S010")
	w = doReq(app.HandleUserProfile, req)
	resp = mustDecode(t, w)

	student, _ := resp["student"].(map[string]any)
	if student != nil && student["id"] != "S010" {
		t.Error("student should always resolve to own profile, not another student's")
	}
}

func TestSignup_ParentAccessChildProfile(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	// Link student to parent
	app.DB.Exec("UPDATE students SET parent_id = 'P010' WHERE id = 'S010'")

	// Signup as parent
	signupJSON(app, `{"action":"signup","first_name":"Jennifer","last_name":"Lee","password":"pass1234"}`)

	// Access child's profile
	req := reqWithSession(http.MethodGet, "/api/v1/user/profile?student_id=S010", "", app, "user", "parent", "P010")
	w := doReq(app.HandleUserProfile, req)
	resp := mustDecode(t, w)

	if resp["ok"] != true {
		t.Fatalf("parent should access child's profile: %v", resp)
	}

	// Cannot access non-child's profile
	req = reqWithSession(http.MethodGet, "/api/v1/user/profile?student_id=S011", "", app, "user", "parent", "P010")
	w = doReq(app.HandleUserProfile, req)
	resp = mustDecode(t, w)

	if resp["ok"] == true {
		t.Error("parent should NOT access non-child's profile")
	}
}

// ==================== PROFILE SAVE + DRAFT STATUS ====================

func TestProfileSave_DraftStatus(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	// Save profile as student → should set draft status
	body := `{"student":{"id":"S010","first_name":"Grace","last_name":"Lee","grade":"10","school":"Lincoln High","dob":"2010-05-15"},"parent":{},"tracker_values":{}}`
	req := reqWithSession(http.MethodPost, "/api/v1/user/profile", body, app, "user", "student", "S010")
	w := doReq(app.HandleUserProfile, req)
	resp := mustDecode(t, w)

	if resp["ok"] != true {
		t.Fatalf("profile save failed: %v", resp)
	}

	// Verify draft status
	var status string
	app.DB.QueryRow("SELECT profile_status FROM students WHERE id = 'S010'").Scan(&status)
	if status != "draft" {
		t.Errorf("expected profile_status='draft', got %q", status)
	}

	// Verify fields saved
	var dob, school string
	app.DB.QueryRow("SELECT dob, school FROM students WHERE id = 'S010'").Scan(&dob, &school)
	if dob != "2010-05-15" {
		t.Errorf("expected dob='2010-05-15', got %q", dob)
	}
	if school != "Lincoln High" {
		t.Errorf("expected school='Lincoln High', got %q", school)
	}
}

func TestProfileFinalize_AdminOnly(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	// Set draft status
	app.DB.Exec("UPDATE students SET profile_status = 'draft' WHERE id = 'S010'")

	// Admin finalizes
	body := `{"student":{"id":"S010","first_name":"Grace","last_name":"Lee"},"parent":{},"finalize":true}`
	req := reqWithSession(http.MethodPost, "/api/v1/student/profile", body, app, "admin", "", "")
	w := doReq(app.HandleStudentProfile, req)
	resp := mustDecode(t, w)

	if resp["ok"] != true {
		t.Fatalf("finalize failed: %v", resp)
	}

	var status string
	app.DB.QueryRow("SELECT profile_status FROM students WHERE id = 'S010'").Scan(&status)
	if status != "final" {
		t.Errorf("expected profile_status='final', got %q", status)
	}
}

// ==================== AUTO-ASSIGN TASKS FROM PROFILE GAPS ====================

func TestAutoAssignProfileTasks(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	// Seed tracker items
	database.SeedSampleData(app.DB)

	// Save profile with grade 10, no tracker values → should auto-assign tasks
	body := `{"student":{"id":"S010","first_name":"Grace","last_name":"Lee","grade":"10","school":"Lincoln High"},"parent":{},"tracker_values":{}}`
	req := reqWithSession(http.MethodPost, "/api/v1/user/profile", body, app, "user", "student", "S010")
	w := doReq(app.HandleUserProfile, req)
	resp := mustDecode(t, w)

	if resp["ok"] != true {
		t.Fatalf("profile save failed: %v", resp)
	}

	// Check auto-assigned items
	var count int
	app.DB.QueryRow("SELECT COUNT(*) FROM task_items WHERE scope = 3 AND student_id = 'S010' AND created_by = 'system'").Scan(&count)
	if count == 0 {
		t.Fatal("expected auto-assigned tracker items for profile gaps")
	}

	// Verify grade-aware filtering: PSAT 8/9 should NOT be assigned (grade 10)
	var psat89Count int
	app.DB.QueryRow("SELECT COUNT(*) FROM task_items WHERE scope = 3 AND student_id = 'S010' AND name LIKE '%PSAT 8/9%'").Scan(&psat89Count)
	if psat89Count > 0 {
		t.Error("PSAT 8/9 should not be assigned to grade 10 student")
	}

	// PSAT 10 SHOULD be assigned
	var psat10Count int
	app.DB.QueryRow("SELECT COUNT(*) FROM task_items WHERE scope = 3 AND student_id = 'S010' AND name LIKE '%PSAT 10%'").Scan(&psat10Count)
	if psat10Count == 0 {
		t.Error("PSAT 10 should be assigned to grade 10 student")
	}

	// PSAT 11 should NOT be assigned (grade 10 < 11)
	var psat11Count int
	app.DB.QueryRow("SELECT COUNT(*) FROM task_items WHERE scope = 3 AND student_id = 'S010' AND name LIKE '%PSAT 11%'").Scan(&psat11Count)
	if psat11Count > 0 {
		t.Error("PSAT 11 should not be assigned to grade 10 student")
	}

	// GPA items SHOULD be assigned
	var gpaCount int
	app.DB.QueryRow("SELECT COUNT(*) FROM task_items WHERE scope = 3 AND student_id = 'S010' AND category = 'GPA'").Scan(&gpaCount)
	if gpaCount != 2 {
		t.Errorf("expected 2 GPA items assigned, got %d", gpaCount)
	}
}

func TestAutoAssign_SkipsExistingValues(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	database.SeedSampleData(app.DB)

	// Get the GPA tracker item ID
	var gpaItemID int
	app.DB.QueryRow("SELECT id FROM task_items WHERE scope = 1 AND name = 'Weighted GPA Update' AND deleted = 0").Scan(&gpaItemID)
	if gpaItemID == 0 {
		t.Fatal("GPA tracker item not found")
	}

	// Save profile WITH a GPA value
	body := `{"student":{"id":"S010","first_name":"Grace","last_name":"Lee","grade":"10","school":"Lincoln High"},"parent":{},"tracker_values":{"` +
		jsonInt(gpaItemID) + `":"3.85"}}`
	req := reqWithSession(http.MethodPost, "/api/v1/user/profile", body, app, "user", "student", "S010")
	w := doReq(app.HandleUserProfile, req)
	resp := mustDecode(t, w)

	if resp["ok"] != true {
		t.Fatalf("profile save failed: %v", resp)
	}

	// Weighted GPA should NOT be auto-assigned (has value)
	var wgpaCount int
	app.DB.QueryRow("SELECT COUNT(*) FROM task_items WHERE scope = 3 AND student_id = 'S010' AND name = 'Weighted GPA Update' AND created_by = 'system'").Scan(&wgpaCount)
	if wgpaCount > 0 {
		t.Error("Weighted GPA should not be auto-assigned when value was provided")
	}

	// Unweighted GPA SHOULD be auto-assigned (no value)
	var uwgpaCount int
	app.DB.QueryRow("SELECT COUNT(*) FROM task_items WHERE scope = 3 AND student_id = 'S010' AND name = 'Unweighted GPA Update' AND created_by = 'system'").Scan(&uwgpaCount)
	if uwgpaCount == 0 {
		t.Error("Unweighted GPA should be auto-assigned when no value provided")
	}
}

// ==================== TRACKER VALUES SAVE/LOAD ====================

func TestProfileTrackerValues_SaveAndLoad(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	database.SeedSampleData(app.DB)

	// Get tracker item IDs
	var gpaID, satID int
	app.DB.QueryRow("SELECT id FROM task_items WHERE scope = 1 AND name = 'Weighted GPA Update' AND deleted = 0").Scan(&gpaID)
	app.DB.QueryRow("SELECT id FROM task_items WHERE scope = 1 AND name = 'SAT Score (1st Attempt)' AND deleted = 0").Scan(&satID)

	// Save tracker values via profile
	trackerJSON := `"` + jsonInt(gpaID) + `":"3.95","` + jsonInt(satID) + `":"E:750 M:780 T:1530"`
	body := `{"student":{"id":"S010","first_name":"Grace","last_name":"Lee","grade":"11"},"parent":{},"tracker_values":{` + trackerJSON + `}}`
	req := reqWithSession(http.MethodPost, "/api/v1/user/profile", body, app, "user", "student", "S010")
	w := doReq(app.HandleUserProfile, req)
	resp := mustDecode(t, w)
	if resp["ok"] != true {
		t.Fatalf("save failed: %v", resp)
	}

	// Load and verify tracker values come back
	req = reqWithSession(http.MethodGet, "/api/v1/user/profile?student_id=S010", "", app, "user", "student", "S010")
	w = doReq(app.HandleUserProfile, req)
	resp = mustDecode(t, w)

	if resp["ok"] != true {
		t.Fatalf("load failed: %v", resp)
	}

	values, ok := resp["tracker_values"].(map[string]any)
	if !ok {
		t.Fatal("tracker_values should be a map")
	}

	gpaVal, _ := values[jsonInt(gpaID)].(string)
	if gpaVal != "3.95" {
		t.Errorf("expected GPA value '3.95', got %q", gpaVal)
	}

	satVal, _ := values[jsonInt(satID)].(string)
	if satVal != "E:750 M:780 T:1530" {
		t.Errorf("expected SAT value, got %q", satVal)
	}
}

func jsonInt(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// TestUserLockoutSharedAcrossLoginAndAccountAdd: /api/login and the
// switcher's user add spend one lockout budget per account, keyed on the
// account's entity id: failures by email at /api/login lock the account for
// an add by id (in any case), and failures by id lock /api/login by email. A
// caller whose email or id resolves to no account has a separate budget and
// never locks a known account.
func TestUserLockoutSharedAcrossLoginAndAccountAdd(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	signupJSON(app, `{"action":"signup","first_name":"Henry","last_name":"Kim","email":"henry@example.com","password":"mypassword"}`)
	signupJSON(app, `{"action":"signup","first_name":"Grace","last_name":"Lee","email":"grace@example.com","password":"gracepass"}`)
	token := app.Sessions.Create("p010", "user", "parent", "P010")
	add := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/account/add", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "classgo_session", Value: token})
		w := httptest.NewRecorder()
		app.HandleAccountAdd(w, req)
		return w
	}

	// Henry (S011): five failed logins by email lock the add by id.
	for i := 0; i < 5; i++ {
		if w := signupJSON(app, `{"action":"login","email":"Henry@Example.com","password":"wrongpass"}`); w.Code != http.StatusUnauthorized {
			t.Fatalf("login attempt %d: expected 401, got %d", i+1, w.Code)
		}
	}
	if w := add(`{"type":"user","entity_id":"s011","password":"mypassword"}`); w.Code != http.StatusTooManyRequests {
		t.Fatalf("add by id after 5 login failures: expected 429, got %d: %s", w.Code, w.Body.String())
	}

	// Grace (S010): five failed adds by id lock the login by email.
	for i := 0; i < 5; i++ {
		if w := add(`{"type":"user","entity_id":"S010","password":"wrongpass"}`); w.Code != http.StatusUnauthorized {
			t.Fatalf("add attempt %d: expected 401, got %d", i+1, w.Code)
		}
	}
	if w := signupJSON(app, `{"action":"login","email":"grace@example.com","password":"gracepass"}`); w.Code != http.StatusTooManyRequests {
		t.Fatalf("login after 5 add failures: expected 429, got %d", w.Code)
	}

	// Unresolved emails and ids have their own budget.
	for i := 0; i < 6; i++ {
		signupJSON(app, `{"action":"login","email":"nobody@nowhere.test","password":"x"}`)
		add(`{"type":"user","entity_id":"S999","password":"x"}`)
	}
	if w := signupJSON(app, `{"action":"login","email":"nobody@nowhere.test","password":"x"}`); w.Code != http.StatusTooManyRequests {
		t.Errorf("unknown email after 6 failures: expected 429, got %d", w.Code)
	}
	signupJSON(app, `{"action":"signup","first_name":"Ivy","last_name":"Park","email":"ivy@example.com","password":"ivypass1"}`)
	if w := signupJSON(app, `{"action":"login","email":"ivy@example.com","password":"ivypass1"}`); w.Code != http.StatusOK {
		t.Errorf("a known account untouched by the unresolved failures: expected 200, got %d", w.Code)
	}
}

// TestSetup_ExistingPasswordIsNotAuthentication: setup gives a first password
// only. For an account that already has one, setup is refused like a wrong
// password (401, no session, password unchanged), whatever password is sent,
// and the refusal counts toward the lockout without clearing earlier
// failures.
func TestSetup_ExistingPasswordIsNotAuthentication(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()

	if w := signupJSON(app, `{"action":"setup","email":"henry@example.com","password":"first-pass"}`); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"ok":true`) {
		t.Fatalf("first setup: status %d body %s", w.Code, w.Body.String())
	}
	for _, pw := range []string{"attacker-pass", "first-pass"} {
		w := signupJSON(app, `{"action":"setup","email":"henry@example.com","password":"`+pw+`"}`)
		if w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "Invalid credentials") {
			t.Errorf("setup of an account with a password (%s): status %d body %s, want 401 Invalid credentials", pw, w.Code, w.Body.String())
		}
		if c := w.Header().Get("Set-Cookie"); strings.Contains(c, "classgo_session=") && !strings.Contains(c, "Max-Age=0") {
			t.Errorf("setup of an account with a password set a session cookie: %s", c)
		}
	}
	if w := signupJSON(app, `{"action":"login","email":"henry@example.com","password":"first-pass"}`); w.Code != http.StatusOK {
		t.Fatalf("login with the first password: status %d (password changed?)", w.Code)
	}
	if w := signupJSON(app, `{"action":"login","email":"henry@example.com","password":"attacker-pass"}`); w.Code != http.StatusUnauthorized {
		t.Fatalf("login with the setup-sent password: status %d, want 401", w.Code)
	}

	// Lockout: three wrong logins, then two setups make five failures.
	for i := 0; i < 3; i++ {
		signupJSON(app, `{"action":"login","email":"henry@example.com","password":"wrong"}`)
	}
	for i := 0; i < 2; i++ {
		signupJSON(app, `{"action":"setup","email":"henry@example.com","password":"first-pass"}`)
	}
	if w := signupJSON(app, `{"action":"login","email":"henry@example.com","password":"first-pass"}`); w.Code != http.StatusTooManyRequests {
		t.Errorf("after 3 failed logins and 2 refused setups: status %d, want 429", w.Code)
	}
}

// TestSetInitialPassword_CreateOnly: the first call creates the row; a row
// without a password gets one; a row with a password is never changed.
func TestSetInitialPassword_CreateOnly(t *testing.T) {
	app, cleanup := setupTest(t)
	defer cleanup()
	db := app.DB
	ok, err := users.SetInitialPassword(db, "S001", "Alice", "a@example.test", "first")
	if err != nil || !ok {
		t.Fatalf("create: ok=%v err=%v", ok, err)
	}
	ok, err = users.SetInitialPassword(db, "s001", "Mallory", "m@example.test", "second")
	if err != nil || ok {
		t.Fatalf("second call: ok=%v err=%v, want false", ok, err)
	}
	u, err := users.Get(db, "s001")
	if err != nil {
		t.Fatal(err)
	}
	if users.VerifyPassword(u, "first") != nil || u.Nickname != "Alice" {
		t.Errorf("row changed by the second call: nickname %q", u.Nickname)
	}
	if _, err := db.Exec(`INSERT INTO users (username, password_hash) VALUES ('t001', '')`); err != nil {
		t.Fatal(err)
	}
	ok, err = users.SetInitialPassword(db, "t001", "Tess", "t@example.test", "pw")
	if err != nil || !ok {
		t.Fatalf("row without a password: ok=%v err=%v", ok, err)
	}
	u, _ = users.Get(db, "t001")
	if users.VerifyPassword(u, "pw") != nil {
		t.Error("password not set on a row that had none")
	}
}

// TestLoginLockoutHoldsUnderConcurrency: the lockout check and the recording
// of a failure are one step per (account, address). A burst of concurrent
// wrong-password attempts on one account from one address, through the user
// login and the switcher's user add together, gets exactly five credential
// checks (401); every other attempt is refused with 429, and afterwards the
// right password is locked out too.
func TestLoginLockoutHoldsUnderConcurrency(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()
	signupJSON(app, `{"action":"signup","first_name":"Henry","last_name":"Kim","email":"henry@example.com","password":"mypassword"}`)
	token := app.Sessions.Create("p010", "user", "parent", "P010")

	const n = 24
	codes := make(chan int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			var req *http.Request
			if i%2 == 0 {
				req = httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"action":"login","email":"henry@example.com","password":"wrongpass"}`))
			} else {
				req = httptest.NewRequest(http.MethodPost, "/api/account/add", strings.NewReader(`{"type":"user","entity_id":"S011","password":"wrongpass"}`))
				req.AddCookie(&http.Cookie{Name: "classgo_session", Value: token})
			}
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			if i%2 == 0 {
				app.HandleLoginAPI(w, req)
			} else {
				app.HandleAccountAdd(w, req)
			}
			codes <- w.Code
		}(i)
	}
	wg.Wait()
	close(codes)
	got := map[int]int{}
	for c := range codes {
		got[c]++
	}
	if got[http.StatusUnauthorized] != 5 || got[http.StatusTooManyRequests] != n-5 {
		t.Errorf("concurrent wrong passwords: %v, want 5 × 401 and %d × 429", got, n-5)
	}
	if w := signupJSON(app, `{"action":"login","email":"henry@example.com","password":"mypassword"}`); w.Code != http.StatusTooManyRequests {
		t.Errorf("right password after the burst: status %d, want 429", w.Code)
	}
}

// TestSignupGoesThroughLockout: signup gives a first password, so it takes the
// same account/address lockout reservation as setup and login before it
// changes the roster or issues a session. A locked account (by entity, named
// by its name or its email) and a locked unknown email are refused with 429,
// no account row and no student are created and no cookie is set; refused
// signups count as failures, and a good signup records its success on the
// reservation.
func TestSignupGoesThroughLockout(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()
	hasCookie := func(w *httptest.ResponseRecorder) bool {
		for _, c := range w.Result().Cookies() {
			if c.Name == auth.SessionCookie && c.Value != "" {
				return true
			}
		}
		return false
	}
	countRows := func(q string, args ...any) int {
		var n int
		app.DB.QueryRow(q, args...).Scan(&n)
		return n
	}

	// Grace (S010) has no password yet. Five wrong logins lock her account.
	for i := 0; i < 5; i++ {
		signupJSON(app, `{"action":"login","email":"grace@example.com","password":"wrong"}`)
	}
	w := signupJSON(app, `{"action":"signup","first_name":"Grace","last_name":"Lee","email":"grace@example.com","password":"pass1234"}`)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" || hasCookie(w) {
		t.Errorf("signup of a locked account: status=%d cookie=%v, want 429 with Retry-After and no cookie", w.Code, hasCookie(w))
	}
	if n := countRows(`SELECT COUNT(*) FROM users WHERE username = 's010'`); n != 0 {
		t.Errorf("locked signup created %d account row(s), want 0", n)
	}

	// An unknown email locked by failed logins: signup under a new name with
	// it creates no student.
	for i := 0; i < 5; i++ {
		signupJSON(app, `{"action":"login","email":"newbie@example.com","password":"wrong"}`)
	}
	w = signupJSON(app, `{"action":"signup","first_name":"New","last_name":"Person","email":"newbie@example.com","password":"pass1234"}`)
	if w.Code != http.StatusTooManyRequests || hasCookie(w) {
		t.Errorf("signup with a locked unknown email: status=%d cookie=%v, want 429 and no cookie", w.Code, hasCookie(w))
	}
	if n := countRows(`SELECT COUNT(*) FROM students WHERE LOWER(email) = 'newbie@example.com'`); n != 0 {
		t.Errorf("locked signup created %d student(s), want 0", n)
	}

	// Henry signs up; repeated signups for his account are refused and
	// count as failures, so the sixth attempt is locked out, and so is his
	// right password at the login.
	if w := signupJSON(app, `{"action":"signup","first_name":"Henry","last_name":"Kim","email":"henry@example.com","password":"mypassword"}`); w.Code != http.StatusOK || !hasCookie(w) {
		t.Fatalf("first signup: status=%d cookie=%v, want 200 with a session", w.Code, hasCookie(w))
	}
	for i := 0; i < 5; i++ {
		signupJSON(app, `{"action":"signup","first_name":"Henry","last_name":"Kim","email":"henry@example.com","password":"other"}`)
	}
	if w := signupJSON(app, `{"action":"login","email":"henry@example.com","password":"mypassword"}`); w.Code != http.StatusTooManyRequests {
		t.Errorf("login after five refused signups: status %d, want 429", w.Code)
	}

	// A good signup clears the failures recorded for its account.
	for i := 0; i < 4; i++ {
		signupJSON(app, `{"action":"login","email":"jennifer@example.com","password":"wrong"}`)
	}
	if w := signupJSON(app, `{"action":"signup","first_name":"Jennifer","last_name":"Lee","email":"jennifer@example.com","password":"pass1234"}`); w.Code != http.StatusOK {
		t.Fatalf("signup after four failures: status %d, want 200", w.Code)
	}
	for i := 0; i < 4; i++ {
		signupJSON(app, `{"action":"login","email":"jennifer@example.com","password":"wrong"}`)
	}
	if w := signupJSON(app, `{"action":"login","email":"jennifer@example.com","password":"pass1234"}`); w.Code != http.StatusOK {
		t.Errorf("login after signup cleared the count and four more failures: status %d, want 200", w.Code)
	}
}

// TestLoginAddressBoundHoldsUnderConcurrency: the per-address bound is
// reserved together with the per-account one. Attempts on many different
// accounts from one address that are all in flight at once (none has
// recorded its outcome yet) never exceed PerIPMax: the rest wait, and once
// the admitted ones fail the address is locked and the waiting ones get a
// lockout. Then the login answers 429 for another account from that address
// and not for another address.
func TestLoginAddressBoundHoldsUnderConcurrency(t *testing.T) {
	app, cleanup := setupSignupTest(t)
	defer cleanup()
	l := app.LoginLimiter
	l.PerIPMax = 10

	const n = 60
	var admitted, locked atomic.Int32
	release := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			att, retry := l.Begin("unresolved:nobody"+strconv.Itoa(i)+"@example.com", "192.0.2.10")
			if retry > 0 {
				locked.Add(1)
				return
			}
			admitted.Add(1)
			<-release
			att.Fail()
			att.End()
		}(i)
	}
	// Give every goroutine time to reach Begin while none has recorded.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && admitted.Load()+locked.Load() < n && admitted.Load() < 10 {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	if got := admitted.Load(); got != 10 {
		t.Errorf("attempts in flight at once from one address: %d, want PerIPMax = 10", got)
	}
	close(release)
	wg.Wait()
	if admitted.Load() != 10 || locked.Load() != n-10 {
		t.Errorf("after the burst: %d admitted, %d locked, want 10 and %d", admitted.Load(), locked.Load(), n-10)
	}

	for remote, want := range map[string]int{"192.0.2.10:4001": http.StatusTooManyRequests, "192.0.2.11:4000": http.StatusUnauthorized} {
		req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"action":"login","email":"grace@example.com","password":"wrong"}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = remote
		w := httptest.NewRecorder()
		app.HandleLoginAPI(w, req)
		if w.Code != want {
			t.Errorf("after the burst, from %s: status %d, want %d", remote, w.Code, want)
		}
	}
}

// TestSignupBindsAnEmailOnce: concurrent signups that name one email bind it
// to one roster entity only. New names (which share the email's reservation)
// and existing entities without an email (each on its own account
// reservation) race for it; exactly one signup succeeds, one live entity
// carries the email, and the others are refused with no account or session.
func TestSignupBindsAnEmailOnce(t *testing.T) {
	for round := 0; round < 5; round++ {
		app, cleanup := setupSignupTest(t)
		app.LoginLimiter = handlers.NewLoginLimiter()
		// One connection: statements interleave between requests but never
		// fail with SQLITE_BUSY, so the race under test is the binding's.
		app.DB.SetMaxOpenConns(1)
		app.DB.Exec("INSERT INTO students (id, first_name, last_name, active) VALUES ('S020', 'Pat', 'One', 1)")
		app.DB.Exec("INSERT INTO students (id, first_name, last_name, active) VALUES ('S021', 'Pat', 'Two', 1)")
		app.DB.Exec("INSERT INTO parents (id, first_name, last_name) VALUES ('P020', 'Pat', 'Three')")
		names := [][2]string{{"Pat", "One"}, {"Pat", "Two"}, {"Pat", "Three"}, {"New", "Aaa"}, {"New", "Bbb"}, {"New", "Ccc"}, {"New", "Ddd"}}
		var wg sync.WaitGroup
		var okCount atomic.Int32
		start := make(chan struct{})
		for i, n := range names {
			wg.Add(1)
			go func(i int, first, last string) {
				defer wg.Done()
				<-start
				req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(
					`{"action":"signup","first_name":"`+first+`","last_name":"`+last+`","email":"shared@example.com","password":"pass1234"}`))
				req.Header.Set("Content-Type", "application/json")
				req.RemoteAddr = "192.0.2." + strconv.Itoa(10+i) + ":1234"
				w := httptest.NewRecorder()
				app.HandleLoginAPI(w, req)
				var resp map[string]any
				json.Unmarshal(w.Body.Bytes(), &resp)
				if resp["ok"] == true {
					okCount.Add(1)
				}
			}(i, n[0], n[1])
		}
		close(start)
		wg.Wait()
		var bound int
		for _, tbl := range []string{"students", "parents", "teachers"} {
			var n int
			app.DB.QueryRow("SELECT COUNT(*) FROM " + tbl + " WHERE deleted = 0 AND LOWER(email) = 'shared@example.com'").Scan(&n)
			bound += n
		}
		var accounts int
		app.DB.QueryRow("SELECT COUNT(*) FROM users WHERE LOWER(email) = 'shared@example.com'").Scan(&accounts)
		cleanup()
		if okCount.Load() != 1 || bound != 1 || accounts != 1 {
			t.Fatalf("round %d: %d signups succeeded, %d entities and %d accounts carry the email; want 1, 1, 1", round, okCount.Load(), bound, accounts)
		}
	}
}
