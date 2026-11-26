package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"classgo/internal/handlers"
)

// softDelete marks the row in <table>/<id> as soft-deleted so purge endpoints will accept it.
func softDelete(t *testing.T, app *handlers.App, table, id string) {
	t.Helper()
	_, err := app.DB.Exec("UPDATE "+table+" SET deleted = 1, deleted_at = datetime('now','localtime'), deleted_by = 'test' WHERE id = ?", id)
	if err != nil {
		t.Fatalf("soft-delete %s/%s: %v", table, id, err)
	}
}

func purgeReq(method, path, body string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	return req
}

func runHandler(h http.HandlerFunc, req *http.Request) (*httptest.ResponseRecorder, map[string]any) {
	w := httptest.NewRecorder()
	h(w, req)
	var body map[string]any
	if w.Body.Len() > 0 {
		_ = json.NewDecoder(w.Body).Decode(&body)
	}
	return w, body
}

func countRows(t *testing.T, app *handlers.App, query string, args ...any) int {
	t.Helper()
	var n int
	if err := app.DB.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

// --- Restore ---

func TestRestore_SoftDeletedStudent(t *testing.T) {
	app, cleanup := setupTestWithData(t)
	defer cleanup()

	softDelete(t, app, "students", "S001")

	w, body := runHandler(app.HandleRestore, purgeReq("POST", "/api/v1/restore", `{"type":"students","id":"S001"}`))
	if w.Code != 200 || body["ok"] != true {
		t.Fatalf("restore: status=%d body=%v", w.Code, body)
	}
	if got := countRows(t, app, "SELECT COUNT(*) FROM students WHERE id = ? AND deleted = 0", "S001"); got != 1 {
		t.Fatalf("expected restored row, got count=%d", got)
	}
}

func TestRestore_UnknownType(t *testing.T) {
	app, cleanup := setupTestWithData(t)
	defer cleanup()
	w, body := runHandler(app.HandleRestore, purgeReq("POST", "/api/v1/restore", `{"type":"bogus","id":"X"}`))
	if w.Code == 200 {
		t.Fatalf("expected non-200, got %d body=%v", w.Code, body)
	}
}

// --- Preview ---

func TestPurgePreview_StudentWithAttendance(t *testing.T) {
	app, cleanup := setupTestWithData(t)
	defer cleanup()

	for i := 0; i < 3; i++ {
		_, err := app.DB.Exec("INSERT INTO attendance (student_id, student_name, device_type, check_in_time) VALUES (?, ?, 'kiosk', datetime('now','localtime'))", "S001", "Alice Wang")
		if err != nil {
			t.Fatalf("seed attendance: %v", err)
		}
	}
	softDelete(t, app, "students", "S001")

	w, body := runHandler(app.HandlePurgePreview, purgeReq("GET", "/api/v1/purge/preview?type=students&id=S001", ""))
	if w.Code != 200 || body["ok"] != true {
		t.Fatalf("preview: status=%d body=%v", w.Code, body)
	}
	deps, _ := body["dependents"].(map[string]any)
	if deps["attendance"] != float64(3) {
		t.Fatalf("expected 3 attendance dependents, got %v", deps["attendance"])
	}
}

// --- Strict ---

func TestPurge_StrictRefusesWithDeps(t *testing.T) {
	app, cleanup := setupTestWithData(t)
	defer cleanup()

	_, err := app.DB.Exec("INSERT INTO attendance (student_id, student_name, device_type, check_in_time) VALUES (?, ?, 'kiosk', datetime('now','localtime'))", "S001", "Alice Wang")
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	softDelete(t, app, "students", "S001")

	w, body := runHandler(app.HandlePurge, purgeReq("POST", "/api/v1/purge", `{"type":"students","id":"S001","mode":"strict"}`))
	if w.Code == 200 {
		t.Fatalf("expected strict refusal, got 200 body=%v", body)
	}
	if got := countRows(t, app, "SELECT COUNT(*) FROM students WHERE id = ?", "S001"); got != 1 {
		t.Fatal("student row should still exist after strict refusal")
	}
}

func TestPurge_StrictSucceedsWhenClean(t *testing.T) {
	app, cleanup := setupTestWithData(t)
	defer cleanup()

	// Find a parent that no student references.
	row := app.DB.QueryRow(`SELECT p.id FROM parents p WHERE NOT EXISTS (SELECT 1 FROM students s WHERE s.parent_id = p.id) LIMIT 1`)
	var pid string
	if err := row.Scan(&pid); err != nil {
		// Seed one if the fixture doesn't have a free parent.
		_, err := app.DB.Exec(`INSERT INTO parents (id, first_name, last_name) VALUES ('P999','Free','Parent')`)
		if err != nil {
			t.Fatalf("seed free parent: %v", err)
		}
		pid = "P999"
	}
	softDelete(t, app, "parents", pid)

	w, body := runHandler(app.HandlePurge, purgeReq("POST", "/api/v1/purge", `{"type":"parents","id":"`+pid+`","mode":"strict"}`))
	if w.Code != 200 || body["ok"] != true {
		t.Fatalf("strict purge clean: status=%d body=%v", w.Code, body)
	}
	if got := countRows(t, app, "SELECT COUNT(*) FROM parents WHERE id = ?", pid); got != 0 {
		t.Fatal("parent row should be gone")
	}
}

// --- Cascade ---

func TestPurge_CascadeRemovesDependents(t *testing.T) {
	app, cleanup := setupTestWithData(t)
	defer cleanup()

	_, err := app.DB.Exec("INSERT INTO attendance (student_id, student_name, device_type, check_in_time) VALUES (?, ?, 'kiosk', datetime('now','localtime'))", "S001", "Alice Wang")
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	softDelete(t, app, "students", "S001")

	w, body := runHandler(app.HandlePurge, purgeReq("POST", "/api/v1/purge", `{"type":"students","id":"S001","mode":"cascade"}`))
	if w.Code != 200 || body["ok"] != true {
		t.Fatalf("cascade: status=%d body=%v", w.Code, body)
	}
	if got := countRows(t, app, "SELECT COUNT(*) FROM students WHERE id = ?", "S001"); got != 0 {
		t.Fatal("student row should be gone")
	}
	if got := countRows(t, app, "SELECT COUNT(*) FROM attendance WHERE student_id = ?", "S001"); got != 0 {
		t.Fatalf("attendance should be cascaded, got %d", got)
	}
}

// --- Detach ---

func TestPurge_DetachBlanksDependents(t *testing.T) {
	app, cleanup := setupTestWithData(t)
	defer cleanup()

	_, err := app.DB.Exec("INSERT INTO attendance (student_id, student_name, device_type, check_in_time) VALUES (?, ?, 'kiosk', datetime('now','localtime'))", "S001", "Alice Wang")
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	softDelete(t, app, "students", "S001")

	w, _ := runHandler(app.HandlePurge, purgeReq("POST", "/api/v1/purge", `{"type":"students","id":"S001","mode":"detach"}`))
	if w.Code != 200 {
		t.Fatalf("detach: status=%d", w.Code)
	}
	if got := countRows(t, app, "SELECT COUNT(*) FROM students WHERE id = ?", "S001"); got != 0 {
		t.Fatal("student row should be gone")
	}
	if got := countRows(t, app, "SELECT COUNT(*) FROM attendance WHERE student_id = ?", "S001"); got != 0 {
		t.Fatal("attendance student_id should be blanked, not match S001")
	}
	if got := countRows(t, app, "SELECT COUNT(*) FROM attendance WHERE student_id = ''"); got == 0 {
		t.Fatal("expected at least one detached attendance row with empty student_id")
	}
}

// --- schedules.student_ids semicolon list surgery ---

func TestPurge_StudentRemovedFromScheduleList(t *testing.T) {
	app, cleanup := setupTestWithData(t)
	defer cleanup()

	// Pick a schedule that contains S001 in its semicolon-list. Sample CSV has SCH001 = "S001;S002".
	_, err := app.DB.Exec("INSERT INTO schedules (id, day_of_week, start_time, end_time, student_ids) VALUES ('SCH_TEST', 'Monday', '15:00', '16:00', 'S001;S0010;S002')")
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	softDelete(t, app, "students", "S001")

	w, _ := runHandler(app.HandlePurge, purgeReq("POST", "/api/v1/purge", `{"type":"students","id":"S001","mode":"cascade"}`))
	if w.Code != 200 {
		t.Fatalf("status=%d", w.Code)
	}
	var got string
	if err := app.DB.QueryRow("SELECT student_ids FROM schedules WHERE id = 'SCH_TEST'").Scan(&got); err != nil {
		t.Fatalf("read schedule: %v", err)
	}
	if got != "S0010;S002" {
		t.Fatalf("expected exact token removal, got %q", got)
	}
}

// --- Bulk ---

func TestPurgeBulk_StrictSkipsDependents(t *testing.T) {
	app, cleanup := setupTestWithData(t)
	defer cleanup()

	// S001 has dependents; S002 does not.
	_, err := app.DB.Exec("INSERT INTO attendance (student_id, student_name, device_type, check_in_time) VALUES (?, ?, 'kiosk', datetime('now','localtime'))", "S001", "Alice Wang")
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	// Clean S002 of any incoming refs that fixtures might have introduced.
	app.DB.Exec("DELETE FROM attendance WHERE student_id = ?", "S002")
	app.DB.Exec("UPDATE schedules SET student_ids = REPLACE(REPLACE(REPLACE(student_ids, 'S002;', ''), ';S002', ''), 'S002', '')")

	softDelete(t, app, "students", "S001")
	softDelete(t, app, "students", "S002")

	w, body := runHandler(app.HandlePurgeBulk, purgeReq("POST", "/api/v1/purge/bulk", `{"type":"students","mode":"strict"}`))
	if w.Code != 200 || body["ok"] != true {
		t.Fatalf("bulk: status=%d body=%v", w.Code, body)
	}
	purged, _ := body["purged"].(float64)
	skipped, _ := body["skipped"].([]any)
	if int(purged) < 1 {
		t.Fatalf("expected at least one purged, got purged=%v skipped=%v", purged, skipped)
	}
	if len(skipped) < 1 {
		t.Fatalf("expected at least one skipped (S001 with deps), got skipped=%v", skipped)
	}
	// S001 must still exist (skipped), S002 must be gone (purged).
	if got := countRows(t, app, "SELECT COUNT(*) FROM students WHERE id = ?", "S001"); got != 1 {
		t.Fatal("S001 should be skipped and still present")
	}
	if got := countRows(t, app, "SELECT COUNT(*) FROM students WHERE id = ?", "S002"); got != 0 {
		t.Fatal("S002 should be purged")
	}
}

// --- Active record protection ---

func TestPurge_RefusesActiveRecord(t *testing.T) {
	app, cleanup := setupTestWithData(t)
	defer cleanup()
	// S001 is active by default; no soft-delete.
	w, body := runHandler(app.HandlePurge, purgeReq("POST", "/api/v1/purge", `{"type":"students","id":"S001","mode":"cascade"}`))
	if w.Code == 200 {
		t.Fatalf("expected refusal for active record, got 200 body=%v", body)
	}
	if got := countRows(t, app, "SELECT COUNT(*) FROM students WHERE id = ?", "S001"); got != 1 {
		t.Fatal("active record must remain after refused purge")
	}
}

// --- Bad input ---

func TestPurge_BadMode(t *testing.T) {
	app, cleanup := setupTestWithData(t)
	defer cleanup()
	softDelete(t, app, "students", "S001")
	w, _ := runHandler(app.HandlePurge, purgeReq("POST", "/api/v1/purge", `{"type":"students","id":"S001","mode":"nuke"}`))
	if w.Code == 200 {
		t.Fatalf("expected bad-mode rejection, got 200")
	}
}
