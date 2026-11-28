package main

// S1c characterization tests (sprint 733, story #9).
//
// These pin CURRENT behavior of the in-process links between the planned
// feature apps from docs/sprint-733-master-execution-plan.md:
//
//   1. B Check-in -> D Tasks: /api/tracker/respond commits responses and
//      checkout atomically (success path plus every error branch).
//   2. F People -> D Tasks: user profile save auto-assigns tracker items;
//      the admin profile path does not.
//   3. B Check-in (staff features): /api/teacher/{checkin,checkout,status}
//      need no PIN and have no sign-off gate.
//   4. C Attendance records: /api/v1/attendance/edit records the editor for
//      both student and teacher rows; non-admin is refused.
//   5. E Classes & Schedule: enroll/unenroll, teacher schedule save/delete,
//      rooms, time-off list/save/delete and my-timeoff.
//
// Test-only: no production code changes. Anything that looks like a bug is
// pinned as-is and listed in the story submission; nothing is fixed here.

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"classgo/internal/auth"
	"classgo/internal/database"
	"classgo/internal/handlers"
)

// setupS1CTest reuses setupTest (root package) plus the session store and the
// roster fixtures the cross-app links need: two teachers, rooms, and a
// schedule that already has students enrolled.
func setupS1CTest(t *testing.T) (*handlers.App, func()) {
	t.Helper()
	app, cleanup := setupTest(t)
	app.Sessions = auth.NewSessionStore()

	for _, stmt := range []string{
		`INSERT OR IGNORE INTO teachers (id, first_name, last_name, active, deleted) VALUES ('T001', 'Carol', 'Doe', 1, 0)`,
		`INSERT OR IGNORE INTO teachers (id, first_name, last_name, active, deleted) VALUES ('T002', 'Dan', 'Roe', 1, 0)`,
		`INSERT OR IGNORE INTO rooms (id, name, capacity) VALUES ('R1', 'Room One', 3)`,
		`INSERT OR IGNORE INTO rooms (id, name, capacity) VALUES ('R2', 'Room Two', 0)`,
		`INSERT OR IGNORE INTO schedules (id, teacher_id, student_ids, room_id, day_of_week, start_time, end_time, type, deleted)
			VALUES ('SCH900', 'T001', 'S001;S002', 'R1', 'Monday', '09:00', '10:00', 'class', 0)`,
	} {
		if _, err := app.DB.Exec(stmt); err != nil {
			cleanup()
			t.Fatalf("seed: %v (stmt: %s)", err, stmt)
		}
	}
	return app, cleanup
}

// createSignoffItem inserts a personal (scope=3) item that requires signoff
// (type=todo) and returns its id, matching how the mobile checkout flow seeds
// tasks in the other test suites.
func createSignoffItem(t *testing.T, app *handlers.App, studentID, name string) int {
	t.Helper()
	res, err := app.DB.Exec(
		`INSERT INTO task_items (scope, student_id, type, name, priority, recurrence, category, created_by, owner_type, active)
		 VALUES (3, ?, 'todo', ?, 'high', 'none', 'Test', 'T001', 'teacher', 1)`,
		studentID, name,
	)
	if err != nil {
		t.Fatalf("seed signoff item: %v", err)
	}
	id, _ := res.LastInsertId()
	return int(id)
}

// respondBody builds the JSON POST body for /api/tracker/respond.
func respondBody(studentName, studentID, pin string, responses string) string {
	return fmt.Sprintf(`{"student_name":%q,"student_id":%q,"pin":%q,"responses":%s}`,
		studentName, studentID, pin, responses)
}

// normTime normalizes a timestamp read back through the SQLite driver, which
// returns stored local times as RFC3339 with a "T" and a misleading "Z"
// (see models.ParseTimestamp).
func normTime(s string) string {
	s = strings.ReplaceAll(s, "T", " ")
	return strings.TrimSuffix(s, "Z")
}

func mustCount(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("count %q: %v", query, err)
	}
	return n
}

// ==================== 1. B Check-in -> D Tasks: atomic respond ====================

// TestS1C_TrackerRespond_ChecksOutAndRecordsResponses pins the success path:
// one POST both records the tracker responses and closes today's attendance
// row, and the two writes are committed together.
func TestS1C_TrackerRespond_ChecksOutAndRecordsResponses(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	app.PinMode = "off"
	app.SetRequirePIN(false)

	itemID := createSignoffItem(t, app, "S001", "Finish Worksheet")

	// Check in first.
	w := postJSON(app.HandleCheckIn, `{"student_name":"Alice","device_type":"mobile"}`)
	if resp := decodeResp(t, w); resp["ok"] != true {
		t.Fatalf("check-in failed: %v", resp)
	}

	body := respondBody("Alice", "S001", "", fmt.Sprintf(
		`[{"item_type":"personal","item_id":%d,"item_name":"Finish Worksheet","status":"done","notes":"finished early"}]`, itemID))
	w = postJSON(app.HandleTrackerRespond, body)
	resp := decodeResp(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("respond failed: code=%d resp=%v body=%s", w.Code, resp, w.Body.String())
	}
	if msg, _ := resp["message"].(string); msg != "Goodbye, Alice!" {
		t.Errorf("message = %q, want %q", msg, "Goodbye, Alice!")
	}

	// Attendance row is closed.
	var checkOut sql.NullString
	if err := app.DB.QueryRow(
		`SELECT check_out_time FROM attendance WHERE student_id = 'S001' AND date(check_in_time) = date('now','localtime')`,
	).Scan(&checkOut); err != nil {
		t.Fatalf("attendance row missing: %v", err)
	}
	if !checkOut.Valid || checkOut.String == "" {
		t.Errorf("expected check_out_time set by /api/tracker/respond, got %v", checkOut)
	}

	// Responses recorded in the same commit, linked to the attendance row.
	var n int
	var itemType, itemName, status, notes string
	var attendanceID sql.NullInt64
	if err := app.DB.QueryRow(
		`SELECT COUNT(*), MAX(item_type), MAX(item_name), MAX(status), COALESCE(MAX(notes),''), COALESCE(MAX(attendance_id),0)
		 FROM tracker_responses WHERE student_id = 'S001' AND item_id = ?`, itemID,
	).Scan(&n, &itemType, &itemName, &status, &notes, &attendanceID); err != nil {
		t.Fatalf("responses row missing: %v", err)
	}
	if n != 1 {
		t.Errorf("expected exactly 1 response row, got %d", n)
	}
	if itemType != "personal" || itemName != "Finish Worksheet" || status != "done" || notes != "finished early" {
		t.Errorf("response row = type %q name %q status %q notes %q", itemType, itemName, status, notes)
	}
	if !attendanceID.Valid || attendanceID.Int64 == 0 {
		t.Errorf("expected attendance_id linked to the response, got %v", attendanceID)
	}
	// The linked attendance row must be the checked-out one.
	var linkedOut sql.NullString
	if err := app.DB.QueryRow("SELECT check_out_time FROM attendance WHERE id = ?", attendanceID.Int64).Scan(&linkedOut); err != nil {
		t.Fatalf("linked attendance row missing: %v", err)
	}
	if !linkedOut.Valid {
		t.Error("linked attendance row should be the checked-out row")
	}

	// Status endpoint now reports checked_out.
	w = getJSON(app.HandleStatus, "/api/status?student_name=Alice")
	if resp := decodeResp(t, w); resp["checked_out"] != true {
		t.Errorf("expected checked_out=true after respond, got %v", resp)
	}
}

// TestS1C_TrackerRespond_PinModes pins the PIN branches in front of the atomic
// commit. Center mode requires a PIN and rejects a wrong one; "off" needs none.
func TestS1C_TrackerRespond_PinModes(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()

	itemID := createSignoffItem(t, app, "S001", "Finish Worksheet")
	// Check in once so there IS an active row to close.
	if resp := decodeResp(t, postJSON(app.HandleCheckIn, `{"student_name":"Alice","pin":"1234","device_type":"mobile"}`)); resp["ok"] != true {
		t.Fatalf("check-in failed: %v", resp)
	}

	// Center mode: missing PIN -> 200 with needs_pin=true, nothing committed.
	app.PinMode = "center"
	w := postJSON(app.HandleTrackerRespond, respondBody("Alice", "S001", "", `[]`))
	resp := decodeResp(t, w)
	if w.Code != http.StatusOK || resp["ok"] != false || resp["needs_pin"] != true {
		t.Errorf("center-mode missing PIN: code=%d resp=%v", w.Code, resp)
	}
	if errStr, _ := resp["error"].(string); !strings.Contains(errStr, "required") {
		t.Errorf("missing PIN error = %q, want it to mention required", errStr)
	}
	// Still open: no checkout, no responses.
	if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM tracker_responses WHERE student_id = 'S001'`); n != 0 {
		t.Errorf("expected 0 tracker_responses rows, got %d", n)
	}

	// Center mode: wrong PIN -> 401, nothing committed.
	w = postJSON(app.HandleTrackerRespond, respondBody("Alice", "S001", "9999", `[]`))
	resp = decodeResp(t, w)
	if w.Code != http.StatusUnauthorized || resp["ok"] != false {
		t.Errorf("center-mode wrong PIN: code=%d resp=%v", w.Code, resp)
	}
	if errStr, _ := resp["error"].(string); errStr != "Invalid PIN" {
		t.Errorf("wrong PIN error = %q, want %q", errStr, "Invalid PIN")
	}
	var checkOut sql.NullString
	if err := app.DB.QueryRow(
		`SELECT check_out_time FROM attendance WHERE student_id = 'S001' AND date(check_in_time) = date('now','localtime')`,
	).Scan(&checkOut); err != nil || checkOut.Valid {
		t.Errorf("attendance should still be open, got %v err=%v", checkOut, err)
	}

	// Correct PIN with the pending sign-off answered: proceeds. (An empty list
	// is refused while a sign-off task is pending; see
	// TestTrackerRespond_RequiresEveryPendingSignoff.)
	w = postJSON(app.HandleTrackerRespond, respondBody("Alice", "S001", "1234", fmt.Sprintf(
		`[{"item_type":"personal","item_id":%d,"item_name":"Finish Worksheet","status":"done"}]`, itemID)))
	resp = decodeResp(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Errorf("center-mode correct PIN: code=%d resp=%v", w.Code, resp)
	}
}

// TestS1C_TrackerRespond_PerStudentPin pins the per-student PIN override on
// this endpoint: a flagged student needs their admin-set personal PIN, and the
// center mode does not matter.
func TestS1C_TrackerRespond_PerStudentPin(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	app.PinMode = "off"
	app.SetRequirePIN(false)

	// Flag S001 for a personal PIN and set a known one (columns live on the
	// students table; pin_generated_date must be today or the PIN is regenerated).
	app.DB.Exec(`UPDATE students SET require_pin = 1, personal_pin = '4321', pin_generated_date = date('now','localtime') WHERE id = 'S001'`)
	defer app.DB.Exec(`UPDATE students SET require_pin = 0, personal_pin = NULL, pin_generated_date = NULL WHERE id = 'S001'`)

	if resp := decodeResp(t, postJSON(app.HandleCheckIn, `{"student_name":"Alice","pin":"4321","device_type":"mobile"}`)); resp["ok"] != true {
		t.Fatalf("check-in failed: %v", resp)
	}

	// Missing PIN -> needs_pin=true.
	w := postJSON(app.HandleTrackerRespond, respondBody("Alice", "S001", "", `[]`))
	resp := decodeResp(t, w)
	if w.Code != http.StatusOK || resp["ok"] != false || resp["needs_pin"] != true {
		t.Errorf("per-student missing PIN: code=%d resp=%v", w.Code, resp)
	}
	// Wrong PIN -> 401.
	w = postJSON(app.HandleTrackerRespond, respondBody("Alice", "S001", "1234", `[]`))
	resp = decodeResp(t, w)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("per-student wrong PIN: code=%d, want 401 (resp=%v)", w.Code, resp)
	}
	// Correct personal PIN commits.
	w = postJSON(app.HandleTrackerRespond, respondBody("Alice", "S001", "4321", `[]`))
	resp = decodeResp(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Errorf("per-student correct PIN: code=%d resp=%v", w.Code, resp)
	}
}

// TestS1C_TrackerRespond_NoActiveCheckIn pins the branch where the student is
// not checked in: HTTP 200, ok=false, error "No active check-in found", and
// NO tracker responses are written.
func TestS1C_TrackerRespond_NoActiveCheckIn(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	app.PinMode = "off"
	app.SetRequirePIN(false)

	itemID := createSignoffItem(t, app, "S001", "Finish Worksheet")

	body := respondBody("Alice", "S001", "", fmt.Sprintf(
		`[{"item_type":"personal","item_id":%d,"item_name":"Finish Worksheet","status":"done"}]`, itemID))
	w := postJSON(app.HandleTrackerRespond, body)
	resp := decodeResp(t, w)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for no active check-in, got %d", w.Code)
	}
	if resp["ok"] != false {
		t.Errorf("expected ok=false, got %v", resp)
	}
	if errStr, _ := resp["error"].(string); errStr != "No active check-in found" {
		t.Errorf("error = %q, want %q", errStr, "No active check-in found")
	}

	// The atomic contract: no checkout, no responses.
	if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM tracker_responses WHERE student_id = 'S001'`); n != 0 {
		t.Errorf("expected 0 tracker_responses rows, got %d", n)
	}
	if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM attendance WHERE student_id = 'S001'`); n != 0 {
		t.Errorf("expected 0 attendance rows, got %d", n)
	}
}

// TestS1C_TrackerRespond_AlreadyCheckedOut pins the same 0-rows-affected path
// when the student already checked out earlier today: the endpoint returns the
// no-active-check-in error and does NOT write duplicate responses.
func TestS1C_TrackerRespond_AlreadyCheckedOut(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	app.PinMode = "off"
	app.SetRequirePIN(false)

	itemID := createSignoffItem(t, app, "S001", "Finish Worksheet")
	first := fmt.Sprintf(
		`[{"item_type":"personal","item_id":%d,"item_name":"Finish Worksheet","status":"done"}]`, itemID)

	if resp := decodeResp(t, postJSON(app.HandleCheckIn, `{"student_name":"Alice","device_type":"mobile"}`)); resp["ok"] != true {
		t.Fatalf("check-in failed: %v", resp)
	}
	// Close the session through the atomic endpoint itself (the plain checkout
	// would be blocked by the pending sign-off).
	if resp := decodeResp(t, postJSON(app.HandleTrackerRespond, respondBody("Alice", "S001", "", first))); resp["ok"] != true {
		t.Fatalf("first respond failed: %v", resp)
	}

	// Second respond: the row is already closed, so the checkout matches 0 rows
	// and the call returns the no-active-check-in error without writing
	// duplicate responses.
	w := postJSON(app.HandleTrackerRespond, respondBody("Alice", "S001", "", first))
	resp := decodeResp(t, w)
	if w.Code != http.StatusOK || resp["ok"] != false {
		t.Fatalf("expected 200 ok=false, got code=%d resp=%v", w.Code, resp)
	}
	if errStr, _ := resp["error"].(string); errStr != "No active check-in found" {
		t.Errorf("error = %q, want %q", errStr, "No active check-in found")
	}
	if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM tracker_responses WHERE student_id = 'S001'`); n != 1 {
		t.Errorf("expected the original 1 tracker_responses row only, got %d", n)
	}
}

// TestS1C_TrackerRespond_EmptyResponses pins what an empty responses array
// does today: with an active check-in (and the PIN passing) the checkout is
// still committed and the call returns the goodbye message; with no active
// check-in it returns the no-active-check-in error.
func TestS1C_TrackerRespond_EmptyResponses(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	app.PinMode = "off"
	app.SetRequirePIN(false)

	// Active check-in + empty responses: checkout still happens.
	if resp := decodeResp(t, postJSON(app.HandleCheckIn, `{"student_name":"Alice","device_type":"mobile"}`)); resp["ok"] != true {
		t.Fatalf("check-in failed: %v", resp)
	}
	w := postJSON(app.HandleTrackerRespond, respondBody("Alice", "S001", "", `[]`))
	resp := decodeResp(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("empty responses with active check-in: code=%d resp=%v body=%s", w.Code, resp, w.Body.String())
	}
	if msg, _ := resp["message"].(string); msg != "Goodbye, Alice!" {
		t.Errorf("message = %q, want %q", msg, "Goodbye, Alice!")
	}
	var checkOut sql.NullString
	if err := app.DB.QueryRow(
		`SELECT check_out_time FROM attendance WHERE student_id = 'S001' AND date(check_in_time) = date('now','localtime')`,
	).Scan(&checkOut); err != nil || !checkOut.Valid {
		t.Errorf("expected check_out_time set, got %v err=%v", checkOut, err)
	}
	if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM tracker_responses WHERE student_id = 'S001'`); n != 0 {
		t.Errorf("expected 0 tracker_responses rows, got %d", n)
	}

	// No active check-in + empty responses: the no-active-check-in error.
	w = postJSON(app.HandleTrackerRespond, respondBody("Bob", "S002", "", `[]`))
	resp = decodeResp(t, w)
	if w.Code != http.StatusOK || resp["ok"] != false {
		t.Fatalf("empty responses without check-in: code=%d resp=%v", w.Code, resp)
	}
	if errStr, _ := resp["error"].(string); errStr != "No active check-in found" {
		t.Errorf("error = %q, want %q", errStr, "No active check-in found")
	}
}

// TestS1C_TrackerRespond_EmptyResponsesOmitted pins the same behavior when the
// responses key is missing entirely (decoded as a nil slice).
func TestS1C_TrackerRespond_EmptyResponsesOmitted(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	app.PinMode = "off"
	app.SetRequirePIN(false)

	if resp := decodeResp(t, postJSON(app.HandleCheckIn, `{"student_name":"Bob","device_type":"mobile"}`)); resp["ok"] != true {
		t.Fatalf("check-in failed: %v", resp)
	}
	w := postJSON(app.HandleTrackerRespond, `{"student_name":"Bob","student_id":"S002"}`)
	resp := decodeResp(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("omitted responses: code=%d resp=%v body=%s", w.Code, resp, w.Body.String())
	}
	var checkOut sql.NullString
	if err := app.DB.QueryRow(
		`SELECT check_out_time FROM attendance WHERE student_id = 'S002' AND date(check_in_time) = date('now','localtime')`,
	).Scan(&checkOut); err != nil || !checkOut.Valid {
		t.Errorf("expected check_out_time set, got %v err=%v", checkOut, err)
	}
}

// TestS1C_TrackerRespond_InvalidStatusAndItemType pins the two response-shape
// validation branches: they fire BEFORE any database write, so nothing is
// committed and the attendance row stays open.
func TestS1C_TrackerRespond_InvalidStatusAndItemType(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	app.PinMode = "off"
	app.SetRequirePIN(false)

	itemID := createSignoffItem(t, app, "S001", "Finish Worksheet")

	if resp := decodeResp(t, postJSON(app.HandleCheckIn, `{"student_name":"Alice","device_type":"mobile"}`)); resp["ok"] != true {
		t.Fatalf("check-in failed: %v", resp)
	}

	cases := []struct {
		name       string
		responses  string
		wantStatus int
		wantErr    string
	}{
		{
			name:       "invalid status",
			responses:  fmt.Sprintf(`[{"item_type":"personal","item_id":%d,"item_name":"Finish Worksheet","status":"maybe"}]`, itemID),
			wantStatus: http.StatusBadRequest,
			wantErr:    "Invalid status: maybe",
		},
		{
			name:       "invalid item type",
			responses:  fmt.Sprintf(`[{"item_type":"class","item_id":%d,"item_name":"Finish Worksheet","status":"done"}]`, itemID),
			wantStatus: http.StatusBadRequest,
			wantErr:    "Invalid item type",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := postJSON(app.HandleTrackerRespond, respondBody("Alice", "S001", "", tc.responses))
			resp := decodeResp(t, w)
			if w.Code != tc.wantStatus {
				t.Errorf("code = %d, want %d (resp=%v)", w.Code, tc.wantStatus, resp)
			}
			if errStr, _ := resp["error"].(string); errStr != tc.wantErr {
				t.Errorf("error = %q, want %q", errStr, tc.wantErr)
			}
			// Nothing committed: attendance stays open, no responses written.
			var checkOut sql.NullString
			if err := app.DB.QueryRow(
				`SELECT check_out_time FROM attendance WHERE student_id = 'S001' AND date(check_in_time) = date('now','localtime')`,
			).Scan(&checkOut); err != nil {
				t.Fatalf("attendance row missing: %v", err)
			}
			if checkOut.Valid {
				t.Error("attendance row should still be open after a validation failure")
			}
			if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM tracker_responses WHERE student_id = 'S001'`); n != 0 {
				t.Errorf("expected 0 tracker_responses rows, got %d", n)
			}
		})
	}
}

// TestS1C_TrackerRespond_NameResolution pins how student_name/student_id are
// resolved and the remaining request-shape branches: an id alone resolves the
// name from the roster; no name at all is a 400; malformed JSON is a 400; a
// GET is a 405.
func TestS1C_TrackerRespond_NameResolution(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	app.PinMode = "off"
	app.SetRequirePIN(false)

	// student_id only: name resolved from the roster, so the attendance
	// lookup happens under the roster name.
	w := postJSON(app.HandleTrackerRespond, `{"student_id":"S001","responses":[]}`)
	resp := decodeResp(t, w)
	if w.Code != http.StatusOK {
		t.Errorf("id-only resolution: code=%d, want 200", w.Code)
	}
	if errStr, _ := resp["error"].(string); errStr != "No active check-in found" {
		t.Errorf("id-only resolution: resp=%v, want the no-active-check-in error", resp)
	}

	// No name and no id: 400 "Name is required".
	w = postJSON(app.HandleTrackerRespond, `{"responses":[]}`)
	resp = decodeResp(t, w)
	if w.Code != http.StatusBadRequest || resp["ok"] != false {
		t.Fatalf("missing name: code=%d resp=%v", w.Code, resp)
	}
	if errStr, _ := resp["error"].(string); errStr != "Name is required" {
		t.Errorf("error = %q, want %q", errStr, "Name is required")
	}

	// Malformed JSON: 400 "Invalid request".
	w = postJSON(app.HandleTrackerRespond, `{not json`)
	resp = decodeResp(t, w)
	if w.Code != http.StatusBadRequest {
		t.Errorf("malformed JSON: code=%d, want 400", w.Code)
	}
	if errStr, _ := resp["error"].(string); errStr != "Invalid request" {
		t.Errorf("error = %q, want %q", errStr, "Invalid request")
	}

	// Non-POST method.
	req := httptest.NewRequest(http.MethodGet, "/api/tracker/respond", nil)
	rw := httptest.NewRecorder()
	app.HandleTrackerRespond(rw, req)
	if rw.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET: code=%d, want 405", rw.Code)
	}
}

// TestS1C_TrackerRespond_UnknownStudentName pins that the sign-off checkout
// refuses a name that is not on the roster before anything is written, with
// the status and message /api/checkin gives for the same name, in PIN mode off
// and center alike (the refusal comes before the PIN check, as at check-in).
// A roster student with no open check-in still gets the no-check-in reply.
func TestS1C_TrackerRespond_UnknownStudentName(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	app.PinMode = "off"
	app.SetRequirePIN(false)

	const notFound = "Student not found. Please check the name and try again."
	itemID := createSignoffItem(t, app, "S001", "Ghost Check")
	ghost := fmt.Sprintf(`[{"item_type":"personal","item_id":%d,"item_name":"Ghost Check","status":"done"}]`, itemID)

	for _, mode := range []string{"off", "center"} {
		app.PinMode = mode
		app.SetRequirePIN(mode == "center")
		for _, responses := range []string{`[]`, ghost} {
			w := postJSON(app.HandleTrackerRespond, respondBody("Ghost Student", "", "", responses))
			resp := decodeResp(t, w)
			if w.Code != http.StatusBadRequest {
				t.Errorf("mode %s, responses %s: code = %d, want 400", mode, responses, w.Code)
			}
			if resp["ok"] != false || resp["error"] != notFound || len(resp) != 2 {
				t.Errorf("mode %s, responses %s: resp=%v, want only ok:false and %q", mode, responses, resp, notFound)
			}
		}
	}
	if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM tracker_responses`); n != 0 {
		t.Errorf("unknown student wrote %d tracker_responses rows, want 0", n)
	}
	if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM attendance`); n != 0 {
		t.Errorf("unknown student wrote %d attendance rows, want 0", n)
	}

	// The same status and message as /api/checkin for the same name.
	app.PinMode = "off"
	app.SetRequirePIN(false)
	w := postJSON(app.HandleCheckIn, `{"student_name":"Ghost Student","device_type":"mobile"}`)
	resp := decodeResp(t, w)
	if w.Code != http.StatusBadRequest || resp["error"] != notFound {
		t.Errorf("checkin unknown student: code=%d resp=%v, want 400 %q", w.Code, resp, notFound)
	}

	// A roster student with nothing pending and no open check-in is not
	// refused as unknown: the checkout step finds no check-in.
	w = postJSON(app.HandleTrackerRespond, respondBody("Bob", "", "", `[]`))
	resp = decodeResp(t, w)
	if w.Code != http.StatusOK || resp["ok"] != false || resp["error"] != "No active check-in found" {
		t.Errorf("known student, no check-in: code=%d resp=%v, want 200 No active check-in found", w.Code, resp)
	}
}

// TestS1C_TrackerRespond_MultipleResponses pins that several responses commit
// together with one checkout, all linked to the same attendance row.
func TestS1C_TrackerRespond_MultipleResponses(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	app.PinMode = "off"
	app.SetRequirePIN(false)

	id1 := createSignoffItem(t, app, "S001", "Worksheet A")
	id2 := createSignoffItem(t, app, "S001", "Worksheet B")

	if resp := decodeResp(t, postJSON(app.HandleCheckIn, `{"student_name":"Alice","device_type":"mobile"}`)); resp["ok"] != true {
		t.Fatalf("check-in failed: %v", resp)
	}

	responses := fmt.Sprintf(
		`[{"item_type":"personal","item_id":%d,"item_name":"Worksheet A","status":"done"},
		  {"item_type":"personal","item_id":%d,"item_name":"Worksheet B","status":"not_done","notes":"ran out of time"}]`,
		id1, id2)
	w := postJSON(app.HandleTrackerRespond, respondBody("Alice", "S001", "", responses))
	resp := decodeResp(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("respond failed: code=%d resp=%v body=%s", w.Code, resp, w.Body.String())
	}

	var attendanceID int64
	var attendanceID2 int64
	if err := app.DB.QueryRow(`SELECT attendance_id FROM tracker_responses WHERE item_id = ?`, id1).Scan(&attendanceID); err != nil {
		t.Fatalf("response for item %d missing: %v", id1, err)
	}
	if err := app.DB.QueryRow(`SELECT attendance_id FROM tracker_responses WHERE item_id = ?`, id2).Scan(&attendanceID2); err != nil {
		t.Fatalf("response for item %d missing: %v", id2, err)
	}
	if attendanceID != attendanceID2 || attendanceID == 0 {
		t.Errorf("responses should share the checkout attendance id: %d vs %d", attendanceID, attendanceID2)
	}
	var status string
	app.DB.QueryRow(`SELECT status FROM tracker_responses WHERE item_id = ?`, id2).Scan(&status)
	if status != "not_done" {
		t.Errorf("status for item %d = %q, want not_done", id2, status)
	}
}

// TestS1C_TrackerRespond_ResponsesNotDuplicatedWithoutCheckIn pins that a
// failed (no-check-in) attempt does not leave response rows behind, so a
// retry after checking in writes exactly one set.
func TestS1C_TrackerRespond_ResponsesNotDuplicatedWithoutCheckIn(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	app.PinMode = "off"
	app.SetRequirePIN(false)

	itemID := createSignoffItem(t, app, "S001", "Finish Worksheet")
	one := fmt.Sprintf(
		`[{"item_type":"personal","item_id":%d,"item_name":"Finish Worksheet","status":"done"}]`, itemID)

	// Two failed attempts (no check-in).
	postJSON(app.HandleTrackerRespond, respondBody("Alice", "S001", "", one))
	postJSON(app.HandleTrackerRespond, respondBody("Alice", "S001", "", one))
	if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM tracker_responses WHERE student_id = 'S001'`); n != 0 {
		t.Fatalf("expected 0 tracker_responses rows before check-in, got %d", n)
	}

	// Now check in and retry once.
	if resp := decodeResp(t, postJSON(app.HandleCheckIn, `{"student_name":"Alice","device_type":"mobile"}`)); resp["ok"] != true {
		t.Fatalf("check-in failed: %v", resp)
	}
	if resp := decodeResp(t, postJSON(app.HandleTrackerRespond, respondBody("Alice", "S001", "", one))); resp["ok"] != true {
		t.Fatalf("respond after check-in failed: %v", resp)
	}
	if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM tracker_responses WHERE student_id = 'S001'`); n != 1 {
		t.Errorf("expected exactly 1 tracker_responses row, got %d", n)
	}
}

// TestS1C_CheckOutBlockedByPendingSignoff pins the other half of the link: the
// plain /api/checkout endpoint refuses to close the row while a sign-off task
// is due, so the only way out is /api/tracker/respond.
func TestS1C_CheckOutBlockedByPendingSignoff(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	app.PinMode = "off"
	app.SetRequirePIN(false)

	createSignoffItem(t, app, "S001", "Finish Worksheet")

	if resp := decodeResp(t, postJSON(app.HandleCheckIn, `{"student_name":"Alice","device_type":"mobile"}`)); resp["ok"] != true {
		t.Fatalf("check-in failed: %v", resp)
	}

	w := postJSON(app.HandleCheckOut, `{"student_name":"Alice"}`)
	resp := decodeResp(t, w)
	if w.Code != http.StatusOK || resp["ok"] != false {
		t.Fatalf("plain checkout should be blocked, got code=%d resp=%v", w.Code, resp)
	}
	if resp["pending_tasks"] != true {
		t.Errorf("expected pending_tasks=true, got %v", resp)
	}
	var checkOut sql.NullString
	app.DB.QueryRow(
		`SELECT check_out_time FROM attendance WHERE student_id = 'S001' AND date(check_in_time) = date('now','localtime')`,
	).Scan(&checkOut)
	if checkOut.Valid {
		t.Error("attendance should still be open while signoff is pending")
	}
}

// ==================== 2. F People -> D Tasks: profile auto-assign ====================

// TestS1C_UserProfileSave_AutoAssignsTasks pins the F -> D link: a student
// saving their own profile through /api/v1/user/profile auto-assigns personal
// (scope=3) task items for center items they have not answered yet.
func TestS1C_UserProfileSave_AutoAssignsTasks(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	database.SeedSampleData(app.DB)

	if n := mustCount(t, app.DB,
		`SELECT COUNT(*) FROM task_items WHERE scope = 3 AND student_id = 'S001' AND created_by = 'system'`); n != 0 {
		t.Fatalf("precondition: expected 0 auto-assigned items, got %d", n)
	}

	body := `{"student":{"id":"S001","first_name":"Alice","grade":"10","school":"North High"},"tracker_values":{}}`
	req := reqWithSession(http.MethodPost, "/api/v1/user/profile", body, app, "user", "student", "S001")
	w := doReq(app.HandleUserProfile, req)
	resp := mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("user profile save failed: code=%d resp=%v body=%s", w.Code, resp, w.Body.String())
	}

	// Auto-assigned personal items exist for this student.
	var assigned int
	app.DB.QueryRow(
		`SELECT COUNT(*) FROM task_items WHERE scope = 3 AND student_id = 'S001' AND created_by = 'system'`).Scan(&assigned)
	if assigned == 0 {
		t.Fatal("expected auto-assigned task items after user profile save")
	}

	// Grade-aware filtering: grade 10 gets PSAT 10, not PSAT 8/9 or PSAT 11.
	var psat89, psat10, psat11 int
	app.DB.QueryRow(`SELECT COUNT(*) FROM task_items WHERE scope = 3 AND student_id = 'S001' AND name LIKE '%PSAT 8/9%'`).Scan(&psat89)
	app.DB.QueryRow(`SELECT COUNT(*) FROM task_items WHERE scope = 3 AND student_id = 'S001' AND name LIKE '%PSAT 10%'`).Scan(&psat10)
	app.DB.QueryRow(`SELECT COUNT(*) FROM task_items WHERE scope = 3 AND student_id = 'S001' AND name LIKE '%PSAT 11%'`).Scan(&psat11)
	if psat89 != 0 {
		t.Errorf("PSAT 8/9 should not be auto-assigned at grade 10, got %d rows", psat89)
	}
	if psat10 == 0 {
		t.Error("PSAT 10 should be auto-assigned at grade 10")
	}
	if psat11 != 0 {
		t.Errorf("PSAT 11 should not be auto-assigned at grade 10, got %d rows", psat11)
	}

	// Idempotent shape: a second save does not duplicate the items.
	req = reqWithSession(http.MethodPost, "/api/v1/user/profile", body, app, "user", "student", "S001")
	doReq(app.HandleUserProfile, req)
	if n := mustCount(t, app.DB,
		`SELECT COUNT(*) FROM task_items WHERE scope = 3 AND student_id = 'S001' AND created_by = 'system'`); n != assigned {
		t.Errorf("second save should not add items: %d then %d", assigned, n)
	}

	// Profile status becomes draft on the user path.
	var status string
	app.DB.QueryRow(`SELECT profile_status FROM students WHERE id = 'S001'`).Scan(&status)
	if status != "draft" {
		t.Errorf("profile_status = %q, want %q", status, "draft")
	}
}

// TestS1C_UserProfileSave_TrackerValuesSuppressAutoAssign pins that supplying
// tracker_values for a center item satisfies the gap, so that item is NOT
// auto-assigned as a personal task.
func TestS1C_UserProfileSave_TrackerValuesSuppressAutoAssign(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	database.SeedSampleData(app.DB)

	// S001 already has a seeded personal item "Algebra Chapter 5 Homework";
	// use a center item name that has no seeded personal duplicate.
	var gpaID int
	if err := app.DB.QueryRow(
		`SELECT id FROM task_items WHERE scope = 1 AND name = 'Weighted GPA Update'`).Scan(&gpaID); err != nil {
		t.Fatalf("seeded center item missing: %v", err)
	}

	body := fmt.Sprintf(
		`{"student":{"id":"S001","first_name":"Alice","grade":"10"},"tracker_values":{"%d":"4.2"}}`, gpaID)
	req := reqWithSession(http.MethodPost, "/api/v1/user/profile", body, app, "user", "student", "S001")
	w := doReq(app.HandleUserProfile, req)
	resp := mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("user profile save failed: code=%d resp=%v", w.Code, resp)
	}

	// The answered item is recorded as a response and is not auto-assigned.
	var answered int
	app.DB.QueryRow(
		`SELECT COUNT(*) FROM tracker_responses WHERE student_id = 'S001' AND item_id = ? AND notes = '4.2'`, gpaID,
	).Scan(&answered)
	if answered != 1 {
		t.Errorf("expected the supplied tracker value recorded once, got %d", answered)
	}
	var assigned int
	app.DB.QueryRow(
		`SELECT COUNT(*) FROM task_items WHERE scope = 3 AND student_id = 'S001' AND created_by = 'system' AND name = 'Weighted GPA Update'`,
	).Scan(&assigned)
	if assigned != 0 {
		t.Errorf("answered center item should not be auto-assigned, got %d rows", assigned)
	}
	// Other gaps still get assigned.
	var other int
	app.DB.QueryRow(
		`SELECT COUNT(*) FROM task_items WHERE scope = 3 AND student_id = 'S001' AND created_by = 'system' AND name != 'Weighted GPA Update'`,
	).Scan(&other)
	if other == 0 {
		t.Error("expected other unanswered center items to still be auto-assigned")
	}
}

// TestS1C_AdminProfileSave_DoesNotAutoAssign pins the other half of the F -> D
// link: the admin profile path (/api/v1/student/profile) saves the student
// fields and does NOT auto-assign tasks, even with the same gaps present.
func TestS1C_AdminProfileSave_DoesNotAutoAssign(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	database.SeedSampleData(app.DB)

	if n := mustCount(t, app.DB,
		`SELECT COUNT(*) FROM task_items WHERE scope = 3 AND student_id = 'S001' AND created_by = 'system'`); n != 0 {
		t.Fatalf("precondition: expected 0 auto-assigned items, got %d", n)
	}

	// Admin path: /api/v1/student/profile (RequireAdminAPI in main.go).
	body := `{"student":{"id":"S001","first_name":"Alice","grade":"10","school":"North High"},"finalize":false}`
	req := reqWithSession(http.MethodPost, "/api/v1/student/profile", body, app, "admin", "", "")
	w := doReq(app.HandleStudentProfile, req)
	resp := mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("admin profile save failed: code=%d resp=%v body=%s", w.Code, resp, w.Body.String())
	}

	if n := mustCount(t, app.DB,
		`SELECT COUNT(*) FROM task_items WHERE scope = 3 AND student_id = 'S001' AND created_by = 'system'`); n != 0 {
		t.Errorf("admin profile save must NOT auto-assign tasks, got %d items", n)
	}
	// But the student fields were saved (grade sticks, status stays draft).
	var grade, status string
	app.DB.QueryRow(`SELECT COALESCE(grade,''), COALESCE(profile_status,'') FROM students WHERE id = 'S001'`).Scan(&grade, &status)
	if grade != "10" {
		t.Errorf("grade = %q, want %q", grade, "10")
	}
	if status != "draft" {
		t.Errorf("profile_status = %q, want %q (admin save without finalize keeps draft)", status, "draft")
	}

	// Admin finalize path: status becomes final, still no auto-assign.
	body = `{"student":{"id":"S001","first_name":"Alice","grade":"10"},"finalize":true}`
	req = reqWithSession(http.MethodPost, "/api/v1/student/profile", body, app, "admin", "", "")
	w = doReq(app.HandleStudentProfile, req)
	resp = mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("admin finalize failed: code=%d resp=%v", w.Code, resp)
	}
	app.DB.QueryRow(`SELECT profile_status FROM students WHERE id = 'S001'`).Scan(&status)
	if status != "final" {
		t.Errorf("profile_status after finalize = %q, want %q", status, "final")
	}
	if n := mustCount(t, app.DB,
		`SELECT COUNT(*) FROM task_items WHERE scope = 3 AND student_id = 'S001' AND created_by = 'system'`); n != 0 {
		t.Errorf("admin finalize must not auto-assign tasks, got %d items", n)
	}
}

// TestS1C_UserProfileSave_TeacherPathNoAutoAssign pins that a teacher (or
// admin user) saving through the user profile endpoint writes the teachers
// table and never reaches the student auto-assign branch.
func TestS1C_UserProfileSave_TeacherPathNoAutoAssign(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	database.SeedSampleData(app.DB)

	body := `{"student":{"id":"T001","first_name":"Carol","email":"carol@example.com"}}`
	req := reqWithSession(http.MethodPost, "/api/v1/user/profile", body, app, "user", "teacher", "T001")
	w := doReq(app.HandleUserProfile, req)
	resp := mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("teacher profile save failed: code=%d resp=%v body=%s", w.Code, resp, w.Body.String())
	}

	var email string
	app.DB.QueryRow(`SELECT COALESCE(email,'') FROM teachers WHERE id = 'T001'`).Scan(&email)
	if email != "carol@example.com" {
		t.Errorf("teacher email = %q, want %q", email, "carol@example.com")
	}
	// Nothing was auto-assigned to any student.
	if n := mustCount(t, app.DB,
		`SELECT COUNT(*) FROM task_items WHERE scope = 3 AND created_by = 'system' AND student_id != 'S001' AND student_id != 'S002' AND student_id != 'S003' AND student_id != 'S004' AND student_id != 'S005' AND student_id != 'S007'`); n != 0 {
		t.Errorf("teacher profile save must not auto-assign, got %d items", n)
	}
	// The seeded S001 student did not gain system items either (no student
	// branch ran for this session).
	var s001 int
	app.DB.QueryRow(`SELECT COUNT(*) FROM task_items WHERE scope = 3 AND student_id = 'S001' AND created_by = 'system'`).Scan(&s001)
	if s001 != 0 {
		t.Errorf("teacher session must not auto-assign for S001, got %d items", s001)
	}
}

// TestS1C_UserProfileSave_AccessControl pins the user-path guards: a student
// cannot save another student's profile; a parent can only save their child's.
func TestS1C_UserProfileSave_AccessControl(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	database.SeedSampleData(app.DB)

	// S002 saves as S001: refused.
	body := `{"student":{"id":"S001","first_name":"Alice"}}`
	req := reqWithSession(http.MethodPost, "/api/v1/user/profile", body, app, "user", "student", "S002")
	w := doReq(app.HandleUserProfile, req)
	resp := mustDecode(t, w)
	if w.Code != http.StatusForbidden {
		t.Errorf("student saving another student: code=%d, want 403 (resp=%v)", w.Code, resp)
	}

	// Parent linked to S001 saves S001: allowed, auto-assign runs for the child.
	app.DB.Exec(`INSERT OR IGNORE INTO parents (id, first_name, last_name, active) VALUES ('P001', 'Parent', 'One', 1)`)
	app.DB.Exec(`UPDATE students SET parent_id = 'P001' WHERE id = 'S001'`)
	body = `{"student":{"id":"S001","first_name":"Alice","grade":"11"}}`
	req = reqWithSession(http.MethodPost, "/api/v1/user/profile", body, app, "user", "parent", "P001")
	w = doReq(app.HandleUserProfile, req)
	resp = mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("parent saving child: code=%d resp=%v", w.Code, resp)
	}
	var assigned int
	app.DB.QueryRow(
		`SELECT COUNT(*) FROM task_items WHERE scope = 3 AND student_id = 'S001' AND created_by = 'system'`).Scan(&assigned)
	if assigned == 0 {
		t.Error("parent saving the child's profile should auto-assign tasks for the child")
	}
}

// ==================== 3. B Check-in: staff (teacher) endpoints ====================

// TestS1C_TeacherCheckIn_NoPinEvenInCenterMode pins that the teacher endpoints
// take no PIN at all: with the app in center-PIN mode (which blocks student
// check-in without a PIN), teacher check-in succeeds with no pin field.
func TestS1C_TeacherCheckIn_NoPinEvenInCenterMode(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	app.PinMode = "center"
	app.SetRequirePIN(true)

	// Student check-in is gated in this mode.
	w := postJSON(app.HandleCheckIn, `{"student_name":"Alice","device_type":"mobile"}`)
	if resp := decodeResp(t, w); resp["ok"] != false || resp["needs_pin"] != true {
		t.Fatalf("student check-in should demand a PIN in center mode, got %v", resp)
	}

	// Teacher check-in is not: no PIN key in the request, 200 ok.
	w = postJSON(app.HandleTeacherCheckIn, `{"teacher_name":"Carol Doe","device_type":"mobile"}`)
	resp := decodeResp(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("teacher check-in needs no PIN: code=%d resp=%v body=%s", w.Code, resp, w.Body.String())
	}
	if msg, _ := resp["message"].(string); msg != "Welcome, Carol Doe!" {
		t.Errorf("message = %q, want %q", msg, "Welcome, Carol Doe!")
	}

	// The teacher row is in teacher_attendance, not the student table.
	if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM teacher_attendance WHERE teacher_id = 'T001'`); n != 1 {
		t.Errorf("expected 1 teacher_attendance row, got %d", n)
	}
	if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM attendance WHERE student_name = 'Carol Doe'`); n != 0 {
		t.Errorf("teacher check-in must not write the student attendance table, got %d rows", n)
	}
}

// TestS1C_TeacherCheckOut_NoSignoffGate pins that teacher checkout has no
// task sign-off gate: it closes the row directly even though a student in the
// same DB has a pending sign-off item (and it is not the teacher's own gate in
// any case). It also takes no PIN.
func TestS1C_TeacherCheckOut_NoSignoffGate(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	app.PinMode = "center"
	app.SetRequirePIN(true)

	// Give the teacher a pending sign-off-shaped personal item, to prove the
	// teacher checkout path never consults the sign-off gate.
	createSignoffItem(t, app, "T001", "Teacher Paperwork")

	if resp := decodeResp(t, postJSON(app.HandleTeacherCheckIn, `{"teacher_name":"Carol Doe","device_type":"mobile"}`)); resp["ok"] != true {
		t.Fatalf("teacher check-in failed: %v", resp)
	}

	w := postJSON(app.HandleTeacherCheckOut, `{"teacher_name":"Carol Doe"}`)
	resp := decodeResp(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("teacher checkout should not be gated: code=%d resp=%v body=%s", w.Code, resp, w.Body.String())
	}
	if msg, _ := resp["message"].(string); msg != "Goodbye, Carol Doe!" {
		t.Errorf("message = %q, want %q", msg, "Goodbye, Carol Doe!")
	}

	var checkOut sql.NullString
	if err := app.DB.QueryRow(
		`SELECT check_out_time FROM teacher_attendance WHERE teacher_id = 'T001'`).Scan(&checkOut); err != nil || !checkOut.Valid {
		t.Errorf("expected check_out_time set, got %v err=%v", checkOut, err)
	}
	// No pending_tasks shape is ever returned by the teacher endpoint.
	if _, has := resp["pending_tasks"]; has {
		t.Errorf("teacher checkout must not return a pending_tasks shape, got %v", resp)
	}
}

// TestS1C_TeacherStatus pins the status endpoint: false before check-in, true
// with checked_out=false while in, and true/checked_out=true after checkout.
func TestS1C_TeacherStatus(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()

	w := getJSON(app.HandleTeacherStatus, "/api/teacher/status?teacher_id=T001")
	resp := decodeResp(t, w)
	if w.Code != http.StatusOK || resp["checked_in"] != false {
		t.Errorf("before check-in: code=%d resp=%v", w.Code, resp)
	}

	if resp := decodeResp(t, postJSON(app.HandleTeacherCheckIn, `{"teacher_id":"T001","device_type":"kiosk"}`)); resp["ok"] != true {
		t.Fatalf("teacher check-in by id failed: %v", resp)
	}

	w = getJSON(app.HandleTeacherStatus, "/api/teacher/status?teacher_name=Carol+Doe")
	resp = decodeResp(t, w)
	if resp["checked_in"] != true {
		t.Errorf("after check-in: %v", resp)
	}
	if resp["checked_out"] != false {
		t.Errorf("checked_out should be false while checked in, got %v", resp)
	}

	if resp := decodeResp(t, postJSON(app.HandleTeacherCheckOut, `{"teacher_id":"T001"}`)); resp["ok"] != true {
		t.Fatalf("teacher checkout by id failed: %v", resp)
	}
	w = getJSON(app.HandleTeacherStatus, "/api/teacher/status?teacher_id=T001")
	resp = decodeResp(t, w)
	if resp["checked_in"] != true || resp["checked_out"] != true {
		t.Errorf("after checkout: %v", resp)
	}
}

// TestS1C_TeacherCheckOut_NoActiveCheckIn pins the teacher checkout error
// branch: 200 with ok=false and the no-active-check-in error.
func TestS1C_TeacherCheckOut_NoActiveCheckIn(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()

	w := postJSON(app.HandleTeacherCheckOut, `{"teacher_name":"Carol Doe"}`)
	resp := decodeResp(t, w)
	if w.Code != http.StatusOK || resp["ok"] != false {
		t.Fatalf("expected 200 ok=false, got code=%d resp=%v", w.Code, resp)
	}
	if errStr, _ := resp["error"].(string); errStr != "No active check-in found" {
		t.Errorf("error = %q, want %q", errStr, "No active check-in found")
	}
}

// TestS1C_TeacherCheckIn_ErrorBranches pins the remaining teacher check-in
// branches: unknown teacher (400 with a specific message), no name (400), and
// invalid JSON (400).
func TestS1C_TeacherCheckIn_ErrorBranches(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()

	// Unknown teacher.
	w := postJSON(app.HandleTeacherCheckIn, `{"teacher_name":"Nobody Here","device_type":"mobile"}`)
	resp := decodeResp(t, w)
	if w.Code != http.StatusBadRequest || resp["ok"] != false {
		t.Errorf("unknown teacher: code=%d resp=%v", w.Code, resp)
	}
	if errStr, _ := resp["error"].(string); !strings.Contains(errStr, "Teacher not found") {
		t.Errorf("unknown teacher error = %q", errStr)
	}

	// No name and no id.
	w = postJSON(app.HandleTeacherCheckIn, `{"device_type":"mobile"}`)
	resp = decodeResp(t, w)
	if w.Code != http.StatusBadRequest || resp["ok"] != false {
		t.Errorf("missing name: code=%d resp=%v", w.Code, resp)
	}
	if errStr, _ := resp["error"].(string); errStr != "Name is required" {
		t.Errorf("missing name error = %q, want %q", errStr, "Name is required")
	}

	// Malformed JSON.
	w = postJSON(app.HandleTeacherCheckIn, `{oops`)
	if w.Code != http.StatusBadRequest {
		t.Errorf("malformed JSON: code=%d, want 400", w.Code)
	}

	// Non-POST method on both endpoints.
	req := httptest.NewRequest(http.MethodGet, "/api/teacher/checkin", nil)
	rw := httptest.NewRecorder()
	app.HandleTeacherCheckIn(rw, req)
	if rw.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET checkin: code=%d, want 405", rw.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/teacher/checkout", nil)
	rw = httptest.NewRecorder()
	app.HandleTeacherCheckOut(rw, req)
	if rw.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET checkout: code=%d, want 405", rw.Code)
	}
}

// TestS1C_TeacherCheckIn_DeviceTypeDefaultAndDuplicate pins two more current
// behaviors: an unknown device_type falls back to "mobile", and a second
// check-in the same day is a no-op returning ok=true with an "already" message.
func TestS1C_TeacherCheckIn_DeviceTypeDefaultAndDuplicate(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()

	if resp := decodeResp(t, postJSON(app.HandleTeacherCheckIn, `{"teacher_name":"Carol Doe","device_type":"television"}`)); resp["ok"] != true {
		t.Fatalf("check-in with odd device_type failed: %v", resp)
	}
	var deviceType string
	app.DB.QueryRow(`SELECT COALESCE(device_type,'') FROM teacher_attendance WHERE teacher_id = 'T001'`).Scan(&deviceType)
	if deviceType != "mobile" {
		t.Errorf("device_type = %q, want fallback %q", deviceType, "mobile")
	}

	w := postJSON(app.HandleTeacherCheckIn, `{"teacher_name":"Carol Doe","device_type":"kiosk"}`)
	resp := decodeResp(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("duplicate check-in: code=%d resp=%v", w.Code, resp)
	}
	if msg, _ := resp["message"].(string); !strings.Contains(strings.ToLower(msg), "already") {
		t.Errorf("duplicate message = %q, want it to say already", msg)
	}
	if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM teacher_attendance WHERE teacher_id = 'T001'`); n != 1 {
		t.Errorf("duplicate check-in must not add a row, got %d", n)
	}
}

// ==================== 4. C Attendance records: /api/v1/attendance/edit ====================

// TestS1C_AttendanceEdit_RecordsEditorStudentRow pins that editing a student
// attendance row persists the correction and writes an attendance_edits audit
// row carrying the editor identity from the session.
func TestS1C_AttendanceEdit_RecordsEditorStudentRow(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()

	res, err := app.DB.Exec(
		`INSERT INTO attendance (student_id, student_name, device_type, check_in_time) VALUES ('S001', 'Alice', 'mobile', '2026-05-31 09:00:00')`)
	if err != nil {
		t.Fatalf("seed attendance: %v", err)
	}
	id, _ := res.LastInsertId()

	// A non-superadmin admin session: edited_by comes from EntityID.
	body := fmt.Sprintf(`{"id":%d,"user_type":"student","check_out_time":"2026-05-31 17:30:00","reason":"forgot to check out"}`, id)
	req := reqWithSession(http.MethodPost, "/api/v1/attendance/edit", body, app, "admin", "", "T009")
	w := doReq(app.HandleAttendanceEdit, req)
	resp := mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("edit failed: code=%d resp=%v body=%s", w.Code, resp, w.Body.String())
	}

	var checkOut sql.NullString
	app.DB.QueryRow(`SELECT check_out_time FROM attendance WHERE id = ?`, id).Scan(&checkOut)
	if !checkOut.Valid || !strings.HasPrefix(normTime(checkOut.String), "2026-05-31 17:30") {
		t.Errorf("check_out_time = %v, want 2026-05-31 17:30:00", checkOut)
	}

	var n int
	var editedBy, reason, newOut, oldOut sql.NullString
	if err := app.DB.QueryRow(
		`SELECT COUNT(*), MAX(edited_by), MAX(reason), MAX(new_check_out_time), MAX(old_check_out_time)
		 FROM attendance_edits WHERE attendance_id = ? AND user_type = 'student'`, id,
	).Scan(&n, &editedBy, &reason, &newOut, &oldOut); err != nil {
		t.Fatalf("audit row missing: %v", err)
	}
	if n != 1 {
		t.Errorf("expected 1 audit row, got %d", n)
	}
	if editedBy.String != "T009" {
		t.Errorf("edited_by = %q, want the session entity id %q", editedBy.String, "T009")
	}
	if reason.String != "forgot to check out" {
		t.Errorf("reason = %q", reason.String)
	}
	if !newOut.Valid || !strings.HasPrefix(normTime(newOut.String), "2026-05-31 17:30") {
		t.Errorf("new_check_out_time = %v", newOut)
	}
	if oldOut.Valid {
		t.Errorf("old_check_out_time should be NULL, got %v", oldOut)
	}
}

// TestS1C_AttendanceEdit_RecordsEditorTeacherRow pins the same for a
// teacher_attendance row, including that the edit is scoped by user_type.
func TestS1C_AttendanceEdit_RecordsEditorTeacherRow(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()

	res, err := app.DB.Exec(
		`INSERT INTO teacher_attendance (teacher_id, teacher_name, device_type, check_in_time) VALUES ('T001', 'Carol Doe', 'mobile', '2026-05-31 08:30:00')`)
	if err != nil {
		t.Fatalf("seed teacher attendance: %v", err)
	}
	id, _ := res.LastInsertId()

	body := fmt.Sprintf(`{"id":%d,"user_type":"teacher","check_out_time":"2026-05-31 16:00:00","reason":"end of day"}`, id)
	req := reqWithSuperAdmin(http.MethodPost, "/api/v1/attendance/edit", body, app)
	w := doReq(app.HandleAttendanceEdit, req)
	resp := mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("teacher edit failed: code=%d resp=%v body=%s", w.Code, resp, w.Body.String())
	}

	var checkOut sql.NullString
	app.DB.QueryRow(`SELECT check_out_time FROM teacher_attendance WHERE id = ?`, id).Scan(&checkOut)
	if !checkOut.Valid || !strings.HasPrefix(normTime(checkOut.String), "2026-05-31 16:00") {
		t.Errorf("teacher check_out_time = %v, want 2026-05-31 16:00:00", checkOut)
	}

	var n int
	var editedBy string
	app.DB.QueryRow(
		`SELECT COUNT(*), COALESCE(MAX(edited_by),'') FROM attendance_edits WHERE attendance_id = ? AND user_type = 'teacher'`, id,
	).Scan(&n, &editedBy)
	if n != 1 {
		t.Errorf("expected 1 teacher audit row, got %d", n)
	}
	if editedBy == "" {
		t.Error("edited_by empty for the teacher edit")
	}
	// The student table audit is not written for a teacher edit.
	var studentEdits int
	app.DB.QueryRow(
		`SELECT COUNT(*) FROM attendance_edits WHERE attendance_id = ? AND user_type = 'student'`, id).Scan(&studentEdits)
	if studentEdits != 0 {
		t.Errorf("teacher edit must not write a student audit row, got %d", studentEdits)
	}
}

// TestS1C_AttendanceEdit_EditorFallsBackToUsername pins that when the admin
// session has no entity id, edited_by falls back to the session username.
func TestS1C_AttendanceEdit_EditorFallsBackToUsername(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()

	res, _ := app.DB.Exec(
		`INSERT INTO attendance (student_id, student_name, device_type, check_in_time) VALUES ('S002', 'Bob', 'mobile', '2026-05-31 09:00:00')`)
	id, _ := res.LastInsertId()

	body := fmt.Sprintf(`{"id":%d,"user_type":"student","check_out_time":"2026-05-31 17:00:00","reason":"fix"}`, id)
	// A session whose entity id is empty and whose username is known: the
	// username is the fallback for edited_by.
	token := app.Sessions.Create("desk.admin", "admin", "", "")
	req := httptest.NewRequest(http.MethodPost, "/api/v1/attendance/edit", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: token})
	w := doReq(app.HandleAttendanceEdit, req)
	resp := mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("edit failed: code=%d resp=%v", w.Code, resp)
	}

	var editedBy string
	app.DB.QueryRow(
		`SELECT COALESCE(MAX(edited_by),'') FROM attendance_edits WHERE attendance_id = ?`, id).Scan(&editedBy)
	if editedBy != "desk.admin" {
		t.Errorf("edited_by = %q, want username fallback %q", editedBy, "desk.admin")
	}
}

// TestS1C_AttendanceEdit_NonAdminRefused pins the access rule: a non-admin
// session (student, teacher, parent) is refused with 403 and writes nothing.
func TestS1C_AttendanceEdit_NonAdminRefused(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()

	res, _ := app.DB.Exec(
		`INSERT INTO attendance (student_id, student_name, device_type, check_in_time) VALUES ('S001', 'Alice', 'mobile', '2026-05-31 09:00:00')`)
	id, _ := res.LastInsertId()

	for _, sess := range []struct {
		role, userType, entityID string
	}{
		{"user", "student", "S001"},
		{"user", "teacher", "T001"},
		{"user", "parent", "P001"},
	} {
		t.Run(sess.userType, func(t *testing.T) {
			body := fmt.Sprintf(`{"id":%d,"user_type":"student","check_out_time":"2026-05-31 17:00:00","reason":"self edit"}`, id)
			req := reqWithSession(http.MethodPost, "/api/v1/attendance/edit", body, app, sess.role, sess.userType, sess.entityID)
			w := doReq(app.HandleAttendanceEdit, req)
			resp := mustDecode(t, w)
			if w.Code != http.StatusForbidden {
				t.Errorf("code = %d, want 403 (resp=%v)", w.Code, resp)
			}
			if errStr, _ := resp["error"].(string); errStr != "Admin access required" {
				t.Errorf("error = %q, want %q", errStr, "Admin access required")
			}
			var checkOut sql.NullString
			app.DB.QueryRow(`SELECT check_out_time FROM attendance WHERE id = ?`, id).Scan(&checkOut)
			if checkOut.Valid {
				t.Error("row must stay unchanged for a non-admin caller")
			}
			if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM attendance_edits WHERE attendance_id = ?`, id); n != 0 {
				t.Errorf("no audit row for a non-admin caller, got %d", n)
			}
		})
	}
}

// TestS1C_AttendanceEdit_UnauthenticatedRefused pins that a request with no
// session is refused with 401 before anything is written.
func TestS1C_AttendanceEdit_UnauthenticatedRefused(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()

	res, _ := app.DB.Exec(
		`INSERT INTO attendance (student_id, student_name, device_type, check_in_time) VALUES ('S001', 'Alice', 'mobile', '2026-05-31 09:00:00')`)
	id, _ := res.LastInsertId()

	body := fmt.Sprintf(`{"id":%d,"user_type":"student","check_out_time":"2026-05-31 17:00:00","reason":"anon"}`, id)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/attendance/edit", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := doReq(app.HandleAttendanceEdit, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("code = %d, want 401", w.Code)
	}
	if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM attendance_edits WHERE attendance_id = ?`, id); n != 0 {
		t.Errorf("no audit row for an anonymous caller, got %d", n)
	}
}

// TestS1C_AttendanceEdit_CheckInAndCheckOutTogether pins a full correction
// where both timestamps move in one request, and the audit row captures the
// old and new values for both columns.
func TestS1C_AttendanceEdit_CheckInAndCheckOutTogether(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()

	res, _ := app.DB.Exec(
		`INSERT INTO attendance (student_id, student_name, device_type, check_in_time, check_out_time)
		 VALUES ('S001', 'Alice', 'kiosk', '2026-05-31 09:15:00', '2026-05-31 11:00:00')`)
	id, _ := res.LastInsertId()

	body := fmt.Sprintf(`{"id":%d,"user_type":"student","check_in_time":"2026-05-31 09:00:00","check_out_time":"2026-05-31 12:00:00","reason":"clock was wrong"}`, id)
	req := reqWithSuperAdmin(http.MethodPost, "/api/v1/attendance/edit", body, app)
	w := doReq(app.HandleAttendanceEdit, req)
	resp := mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("edit failed: code=%d resp=%v body=%s", w.Code, resp, w.Body.String())
	}

	var auditNewIn, auditOldIn, auditNewOut, auditOldOut sql.NullString
	app.DB.QueryRow(
		`SELECT MAX(new_check_in_time), MAX(old_check_in_time), MAX(new_check_out_time), MAX(old_check_out_time)
		 FROM attendance_edits WHERE attendance_id = ?`, id,
	).Scan(&auditNewIn, &auditOldIn, &auditNewOut, &auditOldOut)
	if normTime(auditNewIn.String) != "2026-05-31 09:00:00" || normTime(auditOldIn.String) != "2026-05-31 09:15:00" {
		t.Errorf("audit check_in old/new = %q -> %q", auditOldIn.String, auditNewIn.String)
	}
	if normTime(auditNewOut.String) != "2026-05-31 12:00:00" || normTime(auditOldOut.String) != "2026-05-31 11:00:00" {
		t.Errorf("audit check_out old/new = %q -> %q", auditOldOut.String, auditNewOut.String)
	}

	// Row values.
	var rowIn string
	var rowOut sql.NullString
	app.DB.QueryRow(`SELECT check_in_time FROM attendance WHERE id = ?`, id).Scan(&rowIn)
	app.DB.QueryRow(`SELECT check_out_time FROM attendance WHERE id = ?`, id).Scan(&rowOut)
	if normTime(rowIn) != "2026-05-31 09:00:00" {
		t.Errorf("row check_in_time = %q", rowIn)
	}
	if !rowOut.Valid || normTime(rowOut.String) != "2026-05-31 12:00:00" {
		t.Errorf("row check_out_time = %v", rowOut)
	}
}

// TestS1C_AttendanceEdit_ClearCheckout pins that an explicit empty
// check_out_time clears the checkout and the audit row records NULL as the new
// value.
func TestS1C_AttendanceEdit_ClearCheckout(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()

	res, _ := app.DB.Exec(
		`INSERT INTO attendance (student_id, student_name, device_type, check_in_time, check_out_time)
		 VALUES ('S001', 'Alice', 'mobile', '2026-05-31 09:00:00', '2026-05-31 17:00:00')`)
	id, _ := res.LastInsertId()

	body := fmt.Sprintf(`{"id":%d,"user_type":"student","check_out_time":"","reason":"still here"}`, id)
	req := reqWithSuperAdmin(http.MethodPost, "/api/v1/attendance/edit", body, app)
	w := doReq(app.HandleAttendanceEdit, req)
	resp := mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("clear checkout failed: code=%d resp=%v body=%s", w.Code, resp, w.Body.String())
	}

	var checkOut sql.NullString
	app.DB.QueryRow(`SELECT check_out_time FROM attendance WHERE id = ?`, id).Scan(&checkOut)
	if checkOut.Valid {
		t.Errorf("check_out_time should be NULL, got %v", checkOut)
	}
	var newOut sql.NullString
	app.DB.QueryRow(`SELECT MAX(new_check_out_time) FROM attendance_edits WHERE attendance_id = ?`, id).Scan(&newOut)
	if newOut.Valid {
		t.Errorf("audit new_check_out_time should be NULL, got %v", newOut)
	}
}

// TestS1C_AttendanceEdit_ValidationBranches pins the remaining validation
// branches: bad method, malformed JSON, missing id, bad user_type, no times,
// empty reason, bad time format, no-op edit, missing row.
func TestS1C_AttendanceEdit_ValidationBranches(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()

	res, _ := app.DB.Exec(
		`INSERT INTO attendance (student_id, student_name, device_type, check_in_time) VALUES ('S001', 'Alice', 'mobile', '2026-05-31 09:00:00')`)
	id, _ := res.LastInsertId()

	// Non-POST.
	req := reqWithSuperAdmin(http.MethodGet, "/api/v1/attendance/edit", "", app)
	if w := doReq(app.HandleAttendanceEdit, req); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET: code=%d, want 405", w.Code)
	}

	cases := []struct {
		name       string
		body       string
		wantStatus int
		wantErr    string
	}{
		{"malformed json", `{`, http.StatusBadRequest, "Invalid request"},
		{"missing id", `{"user_type":"student","check_out_time":"2026-05-31 17:00:00","reason":"x"}`, http.StatusBadRequest, "id is required"},
		{"bad user_type", fmt.Sprintf(`{"id":%d,"user_type":"parent","check_out_time":"2026-05-31 17:00:00","reason":"x"}`, id), http.StatusBadRequest, "user_type must be 'student' or 'teacher'"},
		{"no times", fmt.Sprintf(`{"id":%d,"user_type":"student","reason":"x"}`, id), http.StatusBadRequest, "Provide check_in_time and/or check_out_time"},
		{"empty reason", fmt.Sprintf(`{"id":%d,"user_type":"student","check_out_time":"2026-05-31 17:00:00","reason":"  "}`, id), http.StatusBadRequest, "Reason is required"},
		{"bad time format", fmt.Sprintf(`{"id":%d,"user_type":"student","check_out_time":"not-a-time","reason":"x"}`, id), http.StatusBadRequest, "Invalid check_out_time"},
		{"clearing check_in", fmt.Sprintf(`{"id":%d,"user_type":"student","check_in_time":"","reason":"x"}`, id), http.StatusBadRequest, "check_in_time cannot be cleared"},
		{"no-op edit", fmt.Sprintf(`{"id":%d,"user_type":"student","check_in_time":"2026-05-31 09:00:00","reason":"x"}`, id), http.StatusBadRequest, "No changes provided"},
		{"missing row", `{"id":999999,"user_type":"student","check_out_time":"2026-05-31 17:00:00","reason":"x"}`, http.StatusNotFound, "Attendance row not found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := reqWithSuperAdmin(http.MethodPost, "/api/v1/attendance/edit", tc.body, app)
			w := doReq(app.HandleAttendanceEdit, req)
			resp := mustDecode(t, w)
			if w.Code != tc.wantStatus {
				t.Errorf("code = %d, want %d (resp=%v)", w.Code, tc.wantStatus, resp)
			}
			if errStr, _ := resp["error"].(string); !strings.HasPrefix(errStr, tc.wantErr) {
				t.Errorf("error = %q, want prefix %q", errStr, tc.wantErr)
			}
		})
	}

	// Nothing was written by any of the failures.
	if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM attendance_edits WHERE attendance_id = ?`, id); n != 0 {
		t.Errorf("expected 0 audit rows, got %d", n)
	}
	var checkOut sql.NullString
	app.DB.QueryRow(`SELECT check_out_time FROM attendance WHERE id = ?`, id).Scan(&checkOut)
	if checkOut.Valid {
		t.Error("row must be unchanged after validation failures")
	}
}

// ==================== 5. E Classes & Schedule ====================

// scheduleStudents returns the enrolled student ids of a schedule.
func scheduleStudents(t *testing.T, db *sql.DB, scheduleID string) []string {
	t.Helper()
	var raw sql.NullString
	if err := db.QueryRow(`SELECT COALESCE(student_ids,'') FROM schedules WHERE id = ?`, scheduleID).Scan(&raw); err != nil {
		t.Fatalf("schedule %s missing: %v", scheduleID, err)
	}
	s := raw.String
	if s == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(s, ";") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func containsStr(xs []string, v string) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

// TestS1C_EnrollUnenroll pins the enroll and unenroll handlers on the seeded
// schedule SCH900 (teacher T001, room R1 capacity 3, students S001;S002).
func TestS1C_EnrollUnenroll(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()

	// A teacher enrolls S003 (verifyStudentAccess lets teachers act for any
	// student).
	body := `{"schedule_id":"SCH900","student_id":"S003"}`
	req := reqWithSession(http.MethodPost, "/api/dashboard/enroll", body, app, "user", "teacher", "T001")
	w := doReq(app.HandleDashboardEnroll, req)
	resp := mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("teacher enroll: code=%d resp=%v body=%s", w.Code, resp, w.Body.String())
	}
	students := scheduleStudents(t, app.DB, "SCH900")
	if !containsStr(students, "S003") || !containsStr(students, "S001") {
		t.Errorf("S003 should be appended, got %v", students)
	}

	// A student enrolls themselves.
	body = `{"schedule_id":"SCH900","student_id":"S002"}`
	req = reqWithSession(http.MethodPost, "/api/dashboard/enroll", body, app, "user", "student", "S002")
	w = doReq(app.HandleDashboardEnroll, req)
	resp = mustDecode(t, w)
	if w.Code != http.StatusConflict || resp["error"] != "Already enrolled" {
		t.Errorf("duplicate enroll: code=%d resp=%v", w.Code, resp)
	}

	// Unauthenticated is refused.
	body = `{"schedule_id":"SCH900","student_id":"S003"}`
	req = httptest.NewRequest(http.MethodPost, "/api/dashboard/enroll", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w = doReq(app.HandleDashboardEnroll, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("anonymous enroll: code=%d, want 401", w.Code)
	}

	// A student cannot enroll another student.
	body = `{"schedule_id":"SCH900","student_id":"S003"}`
	req = reqWithSession(http.MethodPost, "/api/dashboard/enroll", body, app, "user", "student", "S002")
	w = doReq(app.HandleDashboardEnroll, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("student enrolling another: code=%d, want 403", w.Code)
	}

	// Unknown schedule: 404.
	body = `{"schedule_id":"SCH404","student_id":"S003"}`
	req = reqWithSession(http.MethodPost, "/api/dashboard/enroll", body, app, "user", "teacher", "T001")
	w = doReq(app.HandleDashboardEnroll, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("unknown schedule enroll: code=%d, want 404", w.Code)
	}

	// Missing fields: 400.
	body = `{"schedule_id":"SCH900"}`
	req = reqWithSession(http.MethodPost, "/api/dashboard/enroll", body, app, "user", "teacher", "T001")
	w = doReq(app.HandleDashboardEnroll, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("missing student_id enroll: code=%d, want 400", w.Code)
	}

	// Unenroll S003 as the student themselves.
	body = `{"schedule_id":"SCH900","student_id":"S003"}`
	req = reqWithSession(http.MethodPost, "/api/dashboard/unenroll", body, app, "user", "student", "S003")
	w = doReq(app.HandleDashboardUnenroll, req)
	resp = mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("unenroll: code=%d resp=%v body=%s", w.Code, resp, w.Body.String())
	}
	if students := scheduleStudents(t, app.DB, "SCH900"); containsStr(students, "S003") {
		t.Errorf("S003 should be removed, got %v", students)
	}

	// Unenroll again: 400 "Not enrolled".
	req = reqWithSession(http.MethodPost, "/api/dashboard/unenroll", body, app, "user", "student", "S003")
	w = doReq(app.HandleDashboardUnenroll, req)
	resp = mustDecode(t, w)
	if w.Code != http.StatusBadRequest || resp["error"] != "Not enrolled" {
		t.Errorf("unenroll not-enrolled: code=%d resp=%v", w.Code, resp)
	}

	// Unenroll unknown schedule: 404.
	body = `{"schedule_id":"SCH404","student_id":"S003"}`
	req = reqWithSession(http.MethodPost, "/api/dashboard/unenroll", body, app, "user", "teacher", "T001")
	w = doReq(app.HandleDashboardUnenroll, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("unknown schedule unenroll: code=%d, want 404", w.Code)
	}

	// Unenroll another student as a student: 403.
	body = `{"schedule_id":"SCH900","student_id":"S001"}`
	req = reqWithSession(http.MethodPost, "/api/dashboard/unenroll", body, app, "user", "student", "S002")
	w = doReq(app.HandleDashboardUnenroll, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("student unenrolling another: code=%d, want 403", w.Code)
	}
}

// TestS1C_EnrollCapacity pins the room-capacity branch: when the class is full
// (R1 capacity 3, three students already enrolled), a fourth student is refused
// with 409 "Class is full" and is not appended.
func TestS1C_EnrollCapacity(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	app.DB.Exec(`INSERT OR IGNORE INTO students (id, first_name, last_name, active) VALUES ('S003', 'Carlos', 'Garcia', 1)`)
	app.DB.Exec(`INSERT OR IGNORE INTO students (id, first_name, last_name, active) VALUES ('S004', 'Diana', 'Chen', 1)`)
	// SCH900 already has three students in a room with capacity 3.
	app.DB.Exec(`UPDATE schedules SET student_ids = 'S001;S002;S003' WHERE id = 'SCH900'`)

	body := `{"schedule_id":"SCH900","student_id":"S004"}`
	req := reqWithSession(http.MethodPost, "/api/dashboard/enroll", body, app, "user", "teacher", "T001")
	w := doReq(app.HandleDashboardEnroll, req)
	resp := mustDecode(t, w)
	if w.Code != http.StatusConflict || resp["error"] != "Class is full" {
		t.Fatalf("full class enroll: code=%d resp=%v", w.Code, resp)
	}
	if students := scheduleStudents(t, app.DB, "SCH900"); containsStr(students, "S004") {
		t.Errorf("S004 must not be appended to a full class, got %v", students)
	}
}

// TestS1C_EnrollDeletedSchedule pins that a soft-deleted schedule refuses
// enrollment with "Schedule is deleted".
func TestS1C_EnrollDeletedSchedule(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	app.DB.Exec(`UPDATE schedules SET deleted = 1 WHERE id = 'SCH900'`)

	body := `{"schedule_id":"SCH900","student_id":"S003"}`
	req := reqWithSession(http.MethodPost, "/api/dashboard/enroll", body, app, "user", "teacher", "T001")
	w := doReq(app.HandleDashboardEnroll, req)
	resp := mustDecode(t, w)
	if w.Code != http.StatusBadRequest || resp["error"] != "Schedule is deleted" {
		t.Errorf("deleted schedule enroll: code=%d resp=%v", w.Code, resp)
	}

	// Unenroll on a deleted schedule is a 404 (the lookup filters deleted=0).
	req = reqWithSession(http.MethodPost, "/api/dashboard/unenroll", body, app, "user", "teacher", "T001")
	w = doReq(app.HandleDashboardUnenroll, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("deleted schedule unenroll: code=%d, want 404 (resp=%v)", w.Code, mustDecode(t, w))
	}
}

// TestS1C_TeacherScheduleSaveAndDelete pins the teacher's own schedule
// save/delete endpoints: creation auto-generates an SCHxxx id, an update by the
// owning teacher rewrites the row, another teacher is refused, and delete is a
// soft delete that also hides the row from later saves.
func TestS1C_TeacherScheduleSaveAndDelete(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()

	// Create: teacher T002 saves a new schedule with no id.
	body := `{"day_of_week":"Tuesday","start_time":"14:00","end_time":"15:00","room_id":"R2","subject":"Biology","student_ids":"S001","type":"class"}`
	req := reqWithSession(http.MethodPost, "/api/dashboard/schedule", body, app, "user", "teacher", "T002")
	w := doReq(app.HandleDashboardScheduleSave, req)
	resp := mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("schedule save: code=%d resp=%v body=%s", w.Code, resp, w.Body.String())
	}
	newID, _ := resp["id"].(string)
	if newID == "" || newID == "SCH900" {
		t.Fatalf("expected a generated id, got %q", newID)
	}

	var teacherID, day, start, room, subject, students string
	var deleted int
	if err := app.DB.QueryRow(
		`SELECT COALESCE(teacher_id,''), day_of_week, start_time, COALESCE(room_id,''), COALESCE(subject,''), COALESCE(student_ids,''), deleted FROM schedules WHERE id = ?`,
		newID).Scan(&teacherID, &day, &start, &room, &subject, &students, &deleted); err != nil {
		t.Fatalf("saved schedule missing: %v", err)
	}
	if teacherID != "T002" || day != "Tuesday" || start != "14:00" || room != "R2" || subject != "Biology" || students != "S001" {
		t.Errorf("saved row = teacher %q day %q start %q room %q subject %q students %q", teacherID, day, start, room, subject, students)
	}
	if deleted != 0 {
		t.Errorf("new schedule must not be deleted, got deleted=%d", deleted)
	}

	// Update by the owner: the same id is rewritten, not duplicated.
	body = `{"id":"` + newID + `","day_of_week":"Wednesday","start_time":"16:00","end_time":"17:00","room_id":"R1","subject":"Chemistry"}`
	req = reqWithSession(http.MethodPost, "/api/dashboard/schedule", body, app, "user", "teacher", "T002")
	w = doReq(app.HandleDashboardScheduleSave, req)
	resp = mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("schedule update: code=%d resp=%v", w.Code, resp)
	}
	if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM schedules WHERE id = ?`, newID); n != 1 {
		t.Errorf("update must not duplicate the row, got %d", n)
	}
	app.DB.QueryRow(`SELECT day_of_week, COALESCE(subject,'') FROM schedules WHERE id = ?`, newID).Scan(&day, &subject)
	if day != "Wednesday" || subject != "Chemistry" {
		t.Errorf("updated row = day %q subject %q", day, subject)
	}

	// Another teacher cannot edit it: 403 "Not your schedule".
	body = `{"id":"` + newID + `","day_of_week":"Thursday","start_time":"10:00","end_time":"11:00"}`
	req = reqWithSession(http.MethodPost, "/api/dashboard/schedule", body, app, "user", "teacher", "T001")
	w = doReq(app.HandleDashboardScheduleSave, req)
	resp = mustDecode(t, w)
	if w.Code != http.StatusForbidden || resp["error"] != "Not your schedule" {
		t.Errorf("foreign teacher update: code=%d resp=%v", w.Code, resp)
	}

	// Non-teacher is refused.
	req = reqWithSession(http.MethodPost, "/api/dashboard/schedule", body, app, "user", "student", "S001")
	w = doReq(app.HandleDashboardScheduleSave, req)
	if w.Code != http.StatusForbidden || mustDecode(t, w)["error"] != "Teachers only" {
		t.Errorf("student schedule save: code=%d resp=%v", w.Code, mustDecode(t, w))
	}

	// Missing fields: 400.
	body = `{"subject":"No times"}`
	req = reqWithSession(http.MethodPost, "/api/dashboard/schedule", body, app, "user", "teacher", "T002")
	w = doReq(app.HandleDashboardScheduleSave, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("missing times: code=%d, want 400", w.Code)
	}

	// Unauthenticated: 401.
	body = `{"day_of_week":"Friday","start_time":"09:00","end_time":"10:00"}`
	req = httptest.NewRequest(http.MethodPost, "/api/dashboard/schedule", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w = doReq(app.HandleDashboardScheduleSave, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("anonymous schedule save: code=%d, want 401", w.Code)
	}

	// Update of an unknown id: 404.
	body = `{"id":"SCH404","day_of_week":"Friday","start_time":"09:00","end_time":"10:00"}`
	req = reqWithSession(http.MethodPost, "/api/dashboard/schedule", body, app, "user", "teacher", "T002")
	w = doReq(app.HandleDashboardScheduleSave, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("unknown id update: code=%d, want 404", w.Code)
	}

	// Delete by the owner: soft delete with audit columns.
	body = `{"id":"` + newID + `"}`
	req = reqWithSession(http.MethodPost, "/api/dashboard/schedule/delete", body, app, "user", "teacher", "T002")
	w = doReq(app.HandleDashboardScheduleDelete, req)
	resp = mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("schedule delete: code=%d resp=%v body=%s", w.Code, resp, w.Body.String())
	}
	var delFlag int
	var deletedBy string
	app.DB.QueryRow(`SELECT deleted, COALESCE(deleted_by,'') FROM schedules WHERE id = ?`, newID).Scan(&delFlag, &deletedBy)
	if delFlag != 1 {
		t.Errorf("deleted flag = %d, want 1", delFlag)
	}
	if deletedBy != "T002" {
		t.Errorf("deleted_by = %q, want %q", deletedBy, "T002")
	}

	// Delete by a non-owner: 404 (deleted rows are filtered out of the lookup).
	body = `{"id":"` + newID + `"}`
	req = reqWithSession(http.MethodPost, "/api/dashboard/schedule/delete", body, app, "user", "teacher", "T001")
	w = doReq(app.HandleDashboardScheduleDelete, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("foreign delete: code=%d, want 404 (resp=%v)", w.Code, mustDecode(t, w))
	}

	// Deleting SCH900 as its owner T001 works too.
	body = `{"id":"SCH900"}`
	req = reqWithSession(http.MethodPost, "/api/dashboard/schedule/delete", body, app, "user", "teacher", "T001")
	w = doReq(app.HandleDashboardScheduleDelete, req)
	if w.Code != http.StatusOK {
		t.Errorf("owner delete SCH900: code=%d (resp=%v)", w.Code, mustDecode(t, w))
	}
}

// TestS1C_ScheduleDeleteGuards pins the remaining delete branches: non-teacher
// 403, missing id 400, anonymous 401, unknown id 404.
func TestS1C_ScheduleDeleteGuards(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()

	// Non-teacher.
	req := reqWithSession(http.MethodPost, "/api/dashboard/schedule/delete", `{"id":"SCH900"}`, app, "user", "student", "S001")
	if w := doReq(app.HandleDashboardScheduleDelete, req); w.Code != http.StatusForbidden {
		t.Errorf("student delete: code=%d, want 403", w.Code)
	}

	// Missing id.
	req = reqWithSession(http.MethodPost, "/api/dashboard/schedule/delete", `{}`, app, "user", "teacher", "T001")
	if w := doReq(app.HandleDashboardScheduleDelete, req); w.Code != http.StatusBadRequest {
		t.Errorf("missing id: code=%d, want 400", w.Code)
	}

	// Anonymous.
	req = httptest.NewRequest(http.MethodPost, "/api/dashboard/schedule/delete", strings.NewReader(`{"id":"SCH900"}`))
	req.Header.Set("Content-Type", "application/json")
	if w := doReq(app.HandleDashboardScheduleDelete, req); w.Code != http.StatusUnauthorized {
		t.Errorf("anonymous delete: code=%d, want 401", w.Code)
	}

	// Unknown id.
	req = reqWithSession(http.MethodPost, "/api/dashboard/schedule/delete", `{"id":"SCH404"}`, app, "user", "teacher", "T001")
	if w := doReq(app.HandleDashboardScheduleDelete, req); w.Code != http.StatusNotFound {
		t.Errorf("unknown id delete: code=%d, want 404", w.Code)
	}
}

// TestS1C_Rooms pins /api/dashboard/rooms: any authenticated user gets the
// non-deleted rooms with id/name/capacity; anonymous is refused.
func TestS1C_Rooms(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	app.DB.Exec(`UPDATE rooms SET deleted = 1 WHERE id = 'R2'`)

	req := reqWithSession(http.MethodGet, "/api/dashboard/rooms", "", app, "user", "student", "S001")
	w := doReq(app.HandleDashboardRooms, req)
	if w.Code != http.StatusOK {
		t.Fatalf("rooms: code=%d body=%s", w.Code, w.Body.String())
	}
	var rooms []map[string]any
	if err := json.NewDecoder(w.Body).Decode(&rooms); err != nil {
		t.Fatalf("decode rooms: %v", err)
	}
	if len(rooms) != 1 {
		t.Fatalf("expected 1 room (R2 deleted), got %v", rooms)
	}
	if rooms[0]["id"] != "R1" || rooms[0]["name"] != "Room One" {
		t.Errorf("room row = %v", rooms[0])
	}
	if cap, ok := rooms[0]["capacity"].(float64); !ok || int(cap) != 3 {
		t.Errorf("capacity = %v, want 3", rooms[0]["capacity"])
	}

	// Anonymous: 401.
	req = httptest.NewRequest(http.MethodGet, "/api/dashboard/rooms", nil)
	if w := doReq(app.HandleDashboardRooms, req); w.Code != http.StatusUnauthorized {
		t.Errorf("anonymous rooms: code=%d, want 401", w.Code)
	}

	// Empty result is an empty JSON array, not null.
	app.DB.Exec(`UPDATE rooms SET deleted = 1 WHERE id = 'R1'`)
	req = reqWithSession(http.MethodGet, "/api/dashboard/rooms", "", app, "user", "teacher", "T001")
	w = doReq(app.HandleDashboardRooms, req)
	if strings.TrimSpace(w.Body.String()) != "[]" {
		t.Errorf("empty rooms body = %q, want []", w.Body.String())
	}
}

// ==================== 5b. E: time-off ====================

// TestS1C_TimeOffListSaveDelete pins the admin time-off CRUD handlers: save
// creates (with the session identity recorded as created_by), save with an id
// updates, list filters by user/date range, delete removes, and my-timeoff
// scopes to the caller's own records.
func TestS1C_TimeOffListSaveDelete(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()

	// Create: admin session with entity id T001.
	body := `{"user_id":"T001","user_type":"teacher","date":"2026-06-10","type":"sick","schedule_type":"","hours":4,"notes":"flu"}`
	req := reqWithSession(http.MethodPost, "/api/v1/timeoff/save", body, app, "admin", "", "T009")
	w := doReq(app.HandleTimeOffSave, req)
	resp := mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("timeoff save: code=%d resp=%v body=%s", w.Code, resp, w.Body.String())
	}
	idFloat, _ := resp["id"].(float64)
	id := int64(idFloat)
	if id == 0 {
		t.Fatalf("expected a row id, got %v", resp["id"])
	}

	var userID, userType, typ, scheduleType, notes, createdBy string
	var hours float64
	var date string
	if err := app.DB.QueryRow(
		`SELECT user_id, user_type, date, type, COALESCE(schedule_type,''), hours, COALESCE(notes,''), COALESCE(created_by,'') FROM timeoff WHERE id = ?`,
		id).Scan(&userID, &userType, &date, &typ, &scheduleType, &hours, &notes, &createdBy); err != nil {
		t.Fatalf("timeoff row missing: %v", err)
	}
	if userID != "T001" || userType != "teacher" || date != "2026-06-10" || typ != "sick" || hours != 4 || notes != "flu" {
		t.Errorf("row = user %q type %q date %q typ %q hours %v notes %q", userID, userType, date, typ, hours, notes)
	}
	if createdBy != "T009" {
		t.Errorf("created_by = %q, want the session entity id %q", createdBy, "T009")
	}

	// Create without a session: created_by falls back to "admin".
	body = `{"user_id":"T002","user_type":"teacher","date":"2026-06-12","type":"personal"}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/timeoff/save", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w = doReq(app.HandleTimeOffSave, req)
	resp = mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("anonymous timeoff save: code=%d resp=%v", w.Code, resp)
	}
	var createdBy2 string
	app.DB.QueryRow(`SELECT COALESCE(created_by,'') FROM timeoff WHERE user_id = 'T002'`).Scan(&createdBy2)
	if createdBy2 != "admin" {
		t.Errorf("created_by fallback = %q, want %q", createdBy2, "admin")
	}

	// Update by id: type/hours/notes change, the row count stays the same.
	before := mustCount(t, app.DB, `SELECT COUNT(*) FROM timeoff`)
	body = fmt.Sprintf(`{"id":%d,"user_id":"T001","user_type":"teacher","date":"2026-06-10","type":"personal","hours":2,"notes":"changed"}`, id)
	req = reqWithSession(http.MethodPost, "/api/v1/timeoff/save", body, app, "admin", "", "T009")
	w = doReq(app.HandleTimeOffSave, req)
	resp = mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("timeoff update: code=%d resp=%v", w.Code, resp)
	}
	if after := mustCount(t, app.DB, `SELECT COUNT(*) FROM timeoff`); after != before {
		t.Errorf("update must not add a row: %d -> %d", before, after)
	}
	app.DB.QueryRow(`SELECT type, hours, COALESCE(notes,'') FROM timeoff WHERE id = ?`, id).Scan(&typ, &hours, &notes)
	if typ != "personal" || hours != 2 || notes != "changed" {
		t.Errorf("updated row = typ %q hours %v notes %q", typ, hours, notes)
	}

	// Save validation branches.
	for _, tc := range []struct {
		name string
		body string
		code int
	}{
		{"missing user_id", `{"date":"2026-06-10","type":"sick"}`, http.StatusBadRequest},
		{"missing date", `{"user_id":"T001","type":"sick"}`, http.StatusBadRequest},
		{"missing type", `{"user_id":"T001","date":"2026-06-10"}`, http.StatusBadRequest},
		{"bad type", `{"user_id":"T001","date":"2026-06-10","type":"vacation"}`, http.StatusBadRequest},
		{"malformed", `{`, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := reqWithSession(http.MethodPost, "/api/v1/timeoff/save", tc.body, app, "admin", "", "T009")
			if w := doReq(app.HandleTimeOffSave, req); w.Code != tc.code {
				t.Errorf("code = %d, want %d (body=%s)", w.Code, tc.code, w.Body.String())
			}
		})
	}

	// A date that is not a valid calendar date written YYYY-MM-DD is refused
	// with 400 on a create and on an edit, and nothing is written (owner
	// decision 2026-11-28, shapeware/schedule-timeoff timeoff-date-format).
	before = mustCount(t, app.DB, `SELECT COUNT(*) FROM timeoff`)
	for _, tc := range []struct{ name, body string }{
		{"no 30 February", `{"user_id":"T003","user_type":"teacher","date":"2026-02-30","type":"sick"}`},
		{"unpadded", `{"user_id":"T003","user_type":"teacher","date":"2026-6-1","type":"sick"}`},
		{"with a time", `{"user_id":"T003","user_type":"teacher","date":"2026-06-01T00:00:00","type":"sick"}`},
		{"no 29 February in 2027", `{"user_id":"T003","user_type":"teacher","date":"2027-02-29","type":"sick"}`},
		{"edit to a malformed date", fmt.Sprintf(`{"id":%d,"user_id":"T001","user_type":"teacher","date":"2026-13-01","type":"sick","notes":"bad"}`, id)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := reqWithSession(http.MethodPost, "/api/v1/timeoff/save", tc.body, app, "admin", "", "T009")
			w := doReq(app.HandleTimeOffSave, req)
			resp := mustDecode(t, w)
			if w.Code != http.StatusBadRequest || resp["error"] != "Date must be YYYY-MM-DD" || resp["ok"] != nil {
				t.Errorf("code=%d resp=%v, want 400 Date must be YYYY-MM-DD", w.Code, resp)
			}
		})
	}
	if after := mustCount(t, app.DB, `SELECT COUNT(*) FROM timeoff`); after != before {
		t.Errorf("a refused date must write nothing: %d -> %d rows", before, after)
	}
	app.DB.QueryRow(`SELECT date, type, COALESCE(notes,'') FROM timeoff WHERE id = ?`, id).Scan(&date, &typ, &notes)
	if date != "2026-06-10" || typ != "personal" || notes != "changed" {
		t.Errorf("row after a refused edit = date %q type %q notes %q, want it unchanged", date, typ, notes)
	}

	// Update of a nonexistent id: refused with 404 and an error, nothing
	// written (KI-1 of shapeware/schedule-timeoff, fixed).
	body = `{"id":999999,"user_id":"T001","user_type":"teacher","date":"2026-06-10","type":"sick","reason":"x"}`
	req = reqWithSession(http.MethodPost, "/api/v1/timeoff/save", body, app, "admin", "", "T009")
	w = doReq(app.HandleTimeOffSave, req)
	resp = mustDecode(t, w)
	if errMsg, _ := resp["error"].(string); w.Code != http.StatusNotFound || errMsg == "" || resp["ok"] != nil {
		t.Errorf("update of a nonexistent id: code=%d resp=%v, want 404 with an error", w.Code, resp)
	}
	if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM timeoff WHERE id = 999999`); n != 0 {
		t.Errorf("no row should be created by an update, got %d", n)
	}

	// Save with a session whose entity id is empty: created_by falls back to
	// the session username.
	body = `{"user_id":"T001","user_type":"teacher","date":"2026-06-20","type":"holiday"}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/timeoff/save", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	token := app.Sessions.Create("frontdesk", "admin", "", "")
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: token})
	w = doReq(app.HandleTimeOffSave, req)
	resp = mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("save with username-only session: code=%d resp=%v", w.Code, resp)
	}
	var createdByUser string
	app.DB.QueryRow(`SELECT COALESCE(created_by,'') FROM timeoff WHERE user_id = 'T001' AND date = '2026-06-20'`).Scan(&createdByUser)
	if createdByUser != "frontdesk" {
		t.Errorf("created_by = %q, want username fallback %q", createdByUser, "frontdesk")
	}

	// Duplicate (user_id, user_type, date, schedule_type): refused with 409 and
	// an error; the existing row keeps its id, type, notes and creator (KI-2 of
	// shapeware/schedule-timeoff, fixed).
	var origID int64
	app.DB.QueryRow(`SELECT id FROM timeoff WHERE user_id = 'T002' AND date = '2026-06-12'`).Scan(&origID)
	dupBody := `{"user_id":"T002","user_type":"teacher","date":"2026-06-12","type":"sick","notes":"replaced"}`
	req = reqWithSession(http.MethodPost, "/api/v1/timeoff/save", dupBody, app, "admin", "", "T009")
	w = doReq(app.HandleTimeOffSave, req)
	resp = mustDecode(t, w)
	if errMsg, _ := resp["error"].(string); w.Code != http.StatusConflict || errMsg == "" || resp["ok"] != nil {
		t.Fatalf("duplicate timeoff save: code=%d resp=%v, want 409 with an error", w.Code, resp)
	}
	var dupRows int
	var dupID int64
	var dupType, dupNotes, dupCreatedBy string
	app.DB.QueryRow(
		`SELECT COUNT(*), COALESCE(MAX(id),0), COALESCE(MAX(type),''), COALESCE(MAX(notes),''), COALESCE(MAX(created_by),'') FROM timeoff WHERE user_id = 'T002' AND date = '2026-06-12'`).Scan(&dupRows, &dupID, &dupType, &dupNotes, &dupCreatedBy)
	if dupRows != 1 {
		t.Errorf("expected the existing row only, got %d rows", dupRows)
	}
	if origID == 0 || dupID != origID || dupType != "personal" || dupNotes != "" || dupCreatedBy != "admin" {
		t.Errorf("row after refused duplicate = id %d (was %d) type %q notes %q created_by %q, want it unchanged", dupID, origID, dupType, dupNotes, dupCreatedBy)
	}

	// Edit of the date onto a taken (user_id, user_type, date, schedule_type):
	// the T001 record of 2026-06-20 exists, so moving the first record there is
	// refused with 409 and nothing changes (KI-3 of shapeware/schedule-timeoff,
	// fixed).
	body = fmt.Sprintf(`{"id":%d,"user_id":"T001","user_type":"teacher","date":"2026-06-20","type":"sick","hours":7,"notes":"taken"}`, id)
	req = reqWithSession(http.MethodPost, "/api/v1/timeoff/save", body, app, "admin", "", "T009")
	w = doReq(app.HandleTimeOffSave, req)
	resp = mustDecode(t, w)
	if errMsg, _ := resp["error"].(string); w.Code != http.StatusConflict || errMsg != "Time off already exists for this date and schedule type" || resp["ok"] != nil {
		t.Errorf("edit onto a taken date: code=%d resp=%v, want 409 with the duplicate message", w.Code, resp)
	}
	app.DB.QueryRow(`SELECT date, type, hours, COALESCE(notes,'') FROM timeoff WHERE id = ?`, id).Scan(&date, &typ, &hours, &notes)
	if date != "2026-06-10" || typ != "personal" || hours != 2 || notes != "changed" {
		t.Errorf("row after refused edit = date %q typ %q hours %v notes %q, want it unchanged", date, typ, hours, notes)
	}

	// Edit of the date to a free date: the same record (same id, no row added)
	// moves to the new date with the fields as sent; user and creator stay
	// (KI-3 of shapeware/schedule-timeoff, fixed).
	before = mustCount(t, app.DB, `SELECT COUNT(*) FROM timeoff`)
	body = fmt.Sprintf(`{"id":%d,"user_id":"T001","user_type":"teacher","date":"2026-06-11","type":"personal","hours":2,"notes":"moved"}`, id)
	req = reqWithSession(http.MethodPost, "/api/v1/timeoff/save", body, app, "admin", "", "T042")
	w = doReq(app.HandleTimeOffSave, req)
	resp = mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true || resp["id"] != float64(id) {
		t.Fatalf("edit to a free date: code=%d resp=%v, want 200 ok with id %d", w.Code, resp, id)
	}
	if after := mustCount(t, app.DB, `SELECT COUNT(*) FROM timeoff`); after != before {
		t.Errorf("an edit of the date must not add a row: %d -> %d", before, after)
	}
	app.DB.QueryRow(`SELECT user_id, user_type, date, notes, COALESCE(created_by,'') FROM timeoff WHERE id = ?`, id).Scan(&userID, &userType, &date, &notes, &createdBy)
	if userID != "T001" || userType != "teacher" || date != "2026-06-11" || notes != "moved" || createdBy != "T009" {
		t.Errorf("moved row = user %q type %q date %q notes %q created_by %q, want T001 teacher 2026-06-11 moved T009", userID, userType, date, notes, createdBy)
	}
	if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM timeoff WHERE user_id = 'T001' AND date = '2026-06-10'`); n != 0 {
		t.Errorf("the old date should hold no T001 record after the move, got %d", n)
	}

	// List: all records, then filtered by user and date range.
	req = reqWithSession(http.MethodGet, "/api/v1/timeoff", "", app, "admin", "", "T009")
	w = doReq(app.HandleTimeOffList, req)
	if w.Code != http.StatusOK {
		t.Fatalf("timeoff list: code=%d", w.Code)
	}
	var all []map[string]any
	if err := json.NewDecoder(w.Body).Decode(&all); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("expected 3 timeoff rows (duplicate refused), got %v", all)
	}

	req = reqWithSession(http.MethodGet, "/api/v1/timeoff?user_id=T001&user_type=teacher&from=2026-06-01&to=2026-06-15", "", app, "admin", "", "T009")
	w = doReq(app.HandleTimeOffList, req)
	var filtered []map[string]any
	json.NewDecoder(w.Body).Decode(&filtered)
	if len(filtered) != 1 || filtered[0]["user_id"] != "T001" {
		t.Errorf("filtered list = %v", filtered)
	}

	// A date range that excludes everything.
	req = reqWithSession(http.MethodGet, "/api/v1/timeoff?from=2027-01-01&to=2027-12-31", "", app, "admin", "", "T009")
	w = doReq(app.HandleTimeOffList, req)
	var none []map[string]any
	json.NewDecoder(w.Body).Decode(&none)
	if len(none) != 0 {
		t.Errorf("out-of-range list = %v", none)
	}

	// List method guard.
	req = reqWithSession(http.MethodPost, "/api/v1/timeoff", "", app, "admin", "", "T009")
	if w := doReq(app.HandleTimeOffList, req); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST list: code=%d, want 405", w.Code)
	}

	// Delete: the row is hard-deleted.
	body = fmt.Sprintf(`{"id":%d}`, id)
	req = reqWithSession(http.MethodPost, "/api/v1/timeoff/delete", body, app, "admin", "", "T009")
	w = doReq(app.HandleTimeOffDelete, req)
	resp = mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("timeoff delete: code=%d resp=%v", w.Code, resp)
	}
	if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM timeoff WHERE id = ?`, id); n != 0 {
		t.Errorf("row should be gone, got %d", n)
	}
	// Deleting a nonexistent id is still ok:true (no error path).
	req = reqWithSession(http.MethodPost, "/api/v1/timeoff/delete", `{"id":999999}`, app, "admin", "", "T009")
	w = doReq(app.HandleTimeOffDelete, req)
	if w.Code != http.StatusOK {
		t.Errorf("delete nonexistent: code=%d, want 200", w.Code)
	}
	// Malformed body.
	req = reqWithSession(http.MethodPost, "/api/v1/timeoff/delete", `{`, app, "admin", "", "T009")
	if w := doReq(app.HandleTimeOffDelete, req); w.Code != http.StatusBadRequest {
		t.Errorf("malformed delete: code=%d, want 400", w.Code)
	}
}

// TestS1C_MyTimeOff pins /api/dashboard/my-timeoff: it scopes the list to the
// caller's own entity id and user type, and refuses anonymous callers.
func TestS1C_MyTimeOff(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()

	for _, stmt := range []string{
		`INSERT INTO timeoff (user_id, user_type, date, type, schedule_type, hours, notes, created_by) VALUES ('T001', 'teacher', '2026-06-10', 'sick', '', 4, 'mine', 'admin')`,
		`INSERT INTO timeoff (user_id, user_type, date, type, schedule_type, hours, notes, created_by) VALUES ('T002', 'teacher', '2026-06-11', 'personal', '', 0, 'other', 'admin')`,
		`INSERT INTO timeoff (user_id, user_type, date, type, schedule_type, hours, notes, created_by) VALUES ('T001', 'student', '2026-06-12', 'holiday', '', 0, 'wrong-type', 'admin')`,
	} {
		if _, err := app.DB.Exec(stmt); err != nil {
			t.Fatalf("seed timeoff: %v", err)
		}
	}

	// Teacher T001 sees only their own teacher rows.
	req := reqWithSession(http.MethodGet, "/api/dashboard/my-timeoff", "", app, "user", "teacher", "T001")
	w := doReq(app.HandleDashboardMyTimeOff, req)
	if w.Code != http.StatusOK {
		t.Fatalf("my-timeoff: code=%d body=%s", w.Code, w.Body.String())
	}
	var mine []map[string]any
	if err := json.NewDecoder(w.Body).Decode(&mine); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(mine) != 1 {
		t.Fatalf("expected 1 own record, got %v", mine)
	}
	if mine[0]["user_id"] != "T001" || mine[0]["user_type"] != "teacher" || mine[0]["notes"] != "mine" {
		t.Errorf("record = %v", mine[0])
	}

	// Date filtering applies.
	req = reqWithSession(http.MethodGet, "/api/dashboard/my-timeoff?from=2027-01-01&to=2027-12-31", "", app, "user", "teacher", "T001")
	w = doReq(app.HandleDashboardMyTimeOff, req)
	var none []map[string]any
	json.NewDecoder(w.Body).Decode(&none)
	if len(none) != 0 {
		t.Errorf("out-of-range my-timeoff = %v", none)
	}

	// Anonymous: 401.
	req = httptest.NewRequest(http.MethodGet, "/api/dashboard/my-timeoff", nil)
	if w := doReq(app.HandleDashboardMyTimeOff, req); w.Code != http.StatusUnauthorized {
		t.Errorf("anonymous my-timeoff: code=%d, want 401", w.Code)
	}

	// Method guard.
	req = reqWithSession(http.MethodPost, "/api/dashboard/my-timeoff", "", app, "user", "teacher", "T001")
	if w := doReq(app.HandleDashboardMyTimeOff, req); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST my-timeoff: code=%d, want 405", w.Code)
	}

	// A student with no records gets an empty array.
	req = reqWithSession(http.MethodGet, "/api/dashboard/my-timeoff", "", app, "user", "student", "S001")
	w = doReq(app.HandleDashboardMyTimeOff, req)
	if strings.TrimSpace(w.Body.String()) != "[]" {
		t.Errorf("empty my-timeoff body = %q, want []", w.Body.String())
	}
}
