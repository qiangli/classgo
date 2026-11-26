package main

import (
	"fmt"
	"net/http"
	"testing"
)

func TestAdminTaskOverride_NonAdminGets403(t *testing.T) {
	app, cleanup := setupTrackerTest(t)
	defer cleanup()

	res, err := app.DB.Exec(
		`INSERT INTO task_items (scope, student_id, name, priority, recurrence, active, deleted)
		 VALUES (3, 'S001', 'Read Chapter 1', 'medium', 'none', 1, 0)`,
	)
	if err != nil {
		t.Fatalf("seed task: %v", err)
	}
	id, _ := res.LastInsertId()

	body := fmt.Sprintf(`{"task_id":%d,"status":"done","note":"on it"}`, id)
	req := reqWithSession("POST", "/api/v1/tracker/override", body, app, "user", "student", "S001")
	w := doReq(app.RequireAdminAPI(app.HandleAdminTaskOverride), req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin, got %d body=%s", w.Code, w.Body.String())
	}
}

func TestAdminTaskOverride_FlipDoneWithNote(t *testing.T) {
	app, cleanup := setupTrackerTest(t)
	defer cleanup()

	res, err := app.DB.Exec(
		`INSERT INTO task_items (scope, student_id, name, priority, recurrence, active, deleted)
		 VALUES (3, 'S001', 'Submit Essay', 'high', 'none', 1, 0)`,
	)
	if err != nil {
		t.Fatalf("seed task: %v", err)
	}
	id, _ := res.LastInsertId()

	body := fmt.Sprintf(`{"task_id":%d,"status":"done","note":"manually verified"}`, id)
	req := reqWithSuperAdmin("POST", "/api/v1/tracker/override", body, app)
	w := doReq(app.HandleAdminTaskOverride, req)
	resp := mustDecode(t, w)

	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("override failed: code=%d resp=%v", w.Code, resp)
	}

	var completed int
	var completedBy string
	app.DB.QueryRow(`SELECT completed, COALESCE(completed_by,'') FROM task_items WHERE id = ?`, id).
		Scan(&completed, &completedBy)
	if completed != 1 {
		t.Errorf("task_items.completed = %d, want 1", completed)
	}
	if completedBy != "superadmin" {
		t.Errorf("task_items.completed_by = %q, want %q", completedBy, "superadmin")
	}

	var status, notes, respondedBy string
	var rowCount int
	app.DB.QueryRow(
		`SELECT COUNT(*) FROM tracker_responses WHERE item_id = ? AND student_id = 'S001' AND response_date = date('now','localtime')`,
		id,
	).Scan(&rowCount)
	if rowCount != 1 {
		t.Fatalf("expected 1 tracker_responses row for today, got %d", rowCount)
	}
	app.DB.QueryRow(
		`SELECT status, COALESCE(notes,''), COALESCE(responded_by,'') FROM tracker_responses WHERE item_id = ? AND response_date = date('now','localtime')`,
		id,
	).Scan(&status, &notes, &respondedBy)
	if status != "done" {
		t.Errorf("tracker_responses.status = %q, want done", status)
	}
	if notes != "manually verified" {
		t.Errorf("tracker_responses.notes = %q, want %q", notes, "manually verified")
	}
	if respondedBy != "superadmin" {
		t.Errorf("tracker_responses.responded_by = %q, want %q", respondedBy, "superadmin")
	}
}

func TestAdminTaskOverride_SecondFlipUpdatesInPlace(t *testing.T) {
	app, cleanup := setupTrackerTest(t)
	defer cleanup()

	res, err := app.DB.Exec(
		`INSERT INTO task_items (scope, student_id, name, priority, recurrence, active, deleted)
		 VALUES (3, 'S001', 'Daily Read', 'medium', 'daily', 1, 0)`,
	)
	if err != nil {
		t.Fatalf("seed task: %v", err)
	}
	id, _ := res.LastInsertId()

	// First: mark done with one note
	body := fmt.Sprintf(`{"task_id":%d,"status":"done","note":"first pass"}`, id)
	req := reqWithSuperAdmin("POST", "/api/v1/tracker/override", body, app)
	w := doReq(app.HandleAdminTaskOverride, req)
	if w.Code != http.StatusOK {
		t.Fatalf("first override: code=%d", w.Code)
	}

	// Second: flip back to not_done with a different note
	body = fmt.Sprintf(`{"task_id":%d,"status":"not_done","note":"reverted"}`, id)
	req = reqWithSuperAdmin("POST", "/api/v1/tracker/override", body, app)
	w = doReq(app.HandleAdminTaskOverride, req)
	if w.Code != http.StatusOK {
		t.Fatalf("second override: code=%d", w.Code)
	}

	// Only one row for today, with the updated values
	var count int
	app.DB.QueryRow(
		`SELECT COUNT(*) FROM tracker_responses WHERE item_id = ? AND response_date = date('now','localtime')`,
		id,
	).Scan(&count)
	if count != 1 {
		t.Errorf("expected 1 row after two flips, got %d", count)
	}

	var status, notes string
	app.DB.QueryRow(
		`SELECT status, COALESCE(notes,'') FROM tracker_responses WHERE item_id = ? AND response_date = date('now','localtime')`,
		id,
	).Scan(&status, &notes)
	if status != "not_done" {
		t.Errorf("status = %q, want not_done", status)
	}
	if notes != "reverted" {
		t.Errorf("notes = %q, want reverted", notes)
	}

	// task_items state should also reflect the second flip
	var completed int
	var completedBy string
	app.DB.QueryRow(`SELECT completed, COALESCE(completed_by,'') FROM task_items WHERE id = ?`, id).
		Scan(&completed, &completedBy)
	if completed != 0 {
		t.Errorf("task_items.completed = %d, want 0", completed)
	}
	if completedBy != "" {
		t.Errorf("task_items.completed_by = %q, want empty after revert", completedBy)
	}
}

func TestAdminTaskOverride_InvalidStatusRejected(t *testing.T) {
	app, cleanup := setupTrackerTest(t)
	defer cleanup()

	res, _ := app.DB.Exec(
		`INSERT INTO task_items (scope, student_id, name, priority, recurrence, active, deleted)
		 VALUES (3, 'S001', 'X', 'medium', 'none', 1, 0)`,
	)
	id, _ := res.LastInsertId()

	body := fmt.Sprintf(`{"task_id":%d,"status":"maybe"}`, id)
	req := reqWithSuperAdmin("POST", "/api/v1/tracker/override", body, app)
	w := doReq(app.HandleAdminTaskOverride, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid status, got %d", w.Code)
	}
}

func TestAdminUserTasks_StudentShape(t *testing.T) {
	app, cleanup := setupTrackerTest(t)
	defer cleanup()

	app.DB.Exec(
		`INSERT INTO task_items (scope, student_id, name, priority, recurrence, active, deleted)
		 VALUES (3, 'S001', 'Personal Item 1', 'medium', 'daily', 1, 0)`,
	)

	req := reqWithSuperAdmin("GET", "/api/v1/admin/user-tasks?user_id=S001&user_type=student", "", app)
	w := doReq(app.HandleAdminUserTasks, req)
	resp := mustDecode(t, w)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	if resp["user_id"] != "S001" || resp["user_type"] != "student" {
		t.Errorf("envelope mismatch: %v", resp)
	}
	students, ok := resp["students"].([]any)
	if !ok || len(students) != 1 {
		t.Fatalf("expected 1 student block, got %v", resp["students"])
	}
	block := students[0].(map[string]any)
	if block["student_id"] != "S001" {
		t.Errorf("student_id = %v, want S001", block["student_id"])
	}
	if _, ok := block["personal_items"]; !ok {
		t.Error("personal_items key missing")
	}
	if _, ok := block["due_items"]; !ok {
		t.Error("due_items key missing")
	}
	if _, ok := block["latest_responses"]; !ok {
		t.Error("latest_responses key missing")
	}
}

func TestAdminUserTasks_ParentFansOutToChildren(t *testing.T) {
	app, cleanup := setupTrackerTest(t)
	defer cleanup()

	// setupTrackerTest already wires P001 → S001, S002

	req := reqWithSuperAdmin("GET", "/api/v1/admin/user-tasks?user_id=P001&user_type=parent", "", app)
	w := doReq(app.HandleAdminUserTasks, req)
	resp := mustDecode(t, w)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	students, ok := resp["students"].([]any)
	if !ok || len(students) < 2 {
		t.Fatalf("expected 2+ student blocks for parent, got %v", resp["students"])
	}
	// Both children must appear
	seen := map[string]bool{}
	for _, s := range students {
		seen[s.(map[string]any)["student_id"].(string)] = true
	}
	if !seen["S001"] || !seen["S002"] {
		t.Errorf("expected S001 and S002 in fan-out, got %v", seen)
	}
}

func TestAdminUserTasks_NonAdminGets403(t *testing.T) {
	app, cleanup := setupTrackerTest(t)
	defer cleanup()

	req := reqWithSession("GET", "/api/v1/admin/user-tasks?user_id=S001&user_type=student", "", app, "user", "student", "S001")
	w := doReq(app.RequireAdminAPI(app.HandleAdminUserTasks), req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", w.Code)
	}
}
