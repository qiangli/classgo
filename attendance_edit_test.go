package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"
)

// seedStudentAttendance inserts an attendance row at a fixed time. Returns the
// row id.
func seedStudentAttendance(t *testing.T, db *sql.DB, studentID, name, checkIn string, checkOut string) int64 {
	t.Helper()
	var res sql.Result
	var err error
	if checkOut == "" {
		res, err = db.Exec(
			"INSERT INTO attendance (student_id, student_name, device_type, check_in_time) VALUES (?, ?, 'mobile', ?)",
			studentID, name, checkIn,
		)
	} else {
		res, err = db.Exec(
			"INSERT INTO attendance (student_id, student_name, device_type, check_in_time, check_out_time) VALUES (?, ?, 'mobile', ?, ?)",
			studentID, name, checkIn, checkOut,
		)
	}
	if err != nil {
		t.Fatalf("seed attendance: %v", err)
	}
	id, _ := res.LastInsertId()
	return id
}

func seedTeacherAttendance(t *testing.T, db *sql.DB, teacherID, name, checkIn string) int64 {
	t.Helper()
	res, err := db.Exec(
		"INSERT INTO teacher_attendance (teacher_id, teacher_name, device_type, check_in_time) VALUES (?, ?, 'mobile', ?)",
		teacherID, name, checkIn,
	)
	if err != nil {
		t.Fatalf("seed teacher attendance: %v", err)
	}
	id, _ := res.LastInsertId()
	return id
}

func TestAttendanceEdit_RequiresAdmin(t *testing.T) {
	app, cleanup := setupTrackerTest(t)
	defer cleanup()

	id := seedStudentAttendance(t, app.DB, "S001", "Alice", "2026-05-31 09:00:00", "")

	body := fmt.Sprintf(`{"id":%d,"user_type":"student","check_out_time":"2026-05-31 17:00:00","reason":"forgot"}`, id)
	// No session at all — should be rejected by handler's defensive check.
	req := reqWithSession("POST", "/api/v1/attendance/edit", body, app, "student", "student", "S001")
	w := doReq(app.HandleAttendanceEdit, req)

	if w.Code == http.StatusOK {
		t.Fatalf("expected non-200 for non-admin session, got %d", w.Code)
	}
}

func TestAttendanceEdit_StudentRow(t *testing.T) {
	app, cleanup := setupTrackerTest(t)
	defer cleanup()

	id := seedStudentAttendance(t, app.DB, "S001", "Alice", "2026-05-31 09:00:00", "")

	body := fmt.Sprintf(`{"id":%d,"user_type":"student","check_out_time":"2026-05-31 17:00:00","reason":"forgot to check out"}`, id)
	req := reqWithSuperAdmin("POST", "/api/v1/attendance/edit", body, app)
	w := doReq(app.HandleAttendanceEdit, req)
	resp := mustDecode(t, w)

	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("expected ok, got code=%d resp=%v", w.Code, resp)
	}

	var checkOut sql.NullString
	app.DB.QueryRow("SELECT check_out_time FROM attendance WHERE id = ?", id).Scan(&checkOut)
	if !checkOut.Valid || checkOut.String == "" {
		t.Errorf("expected check_out_time set, got %v", checkOut)
	}

	var editCount int
	var reason, editedBy, newCheckOut string
	app.DB.QueryRow(
		"SELECT COUNT(*), MAX(reason), MAX(edited_by), MAX(new_check_out_time) FROM attendance_edits WHERE attendance_id = ? AND user_type = 'student'",
		id,
	).Scan(&editCount, &reason, &editedBy, &newCheckOut)
	if editCount != 1 {
		t.Errorf("expected 1 edit row, got %d", editCount)
	}
	if reason != "forgot to check out" {
		t.Errorf("reason = %q", reason)
	}
	if editedBy == "" {
		t.Error("edited_by empty")
	}
	if newCheckOut == "" {
		t.Error("new_check_out_time empty")
	}
}

func TestAttendanceEdit_TeacherRow(t *testing.T) {
	app, cleanup := setupTrackerTest(t)
	defer cleanup()

	id := seedTeacherAttendance(t, app.DB, "T001", "Teacher One", "2026-05-31 09:00:00")

	body := fmt.Sprintf(`{"id":%d,"user_type":"teacher","check_out_time":"2026-05-31 17:00:00","reason":"end of day"}`, id)
	req := reqWithSuperAdmin("POST", "/api/v1/attendance/edit", body, app)
	w := doReq(app.HandleAttendanceEdit, req)
	resp := mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("teacher edit failed: code=%d resp=%v", w.Code, resp)
	}

	var checkOut sql.NullString
	app.DB.QueryRow("SELECT check_out_time FROM teacher_attendance WHERE id = ?", id).Scan(&checkOut)
	if !checkOut.Valid {
		t.Error("teacher check_out_time still null after edit")
	}

	var editCount int
	app.DB.QueryRow(
		"SELECT COUNT(*) FROM attendance_edits WHERE attendance_id = ? AND user_type = 'teacher'",
		id,
	).Scan(&editCount)
	if editCount != 1 {
		t.Errorf("expected 1 teacher edit row, got %d", editCount)
	}
}

func TestAttendanceEdit_RejectsEmptyReason(t *testing.T) {
	app, cleanup := setupTrackerTest(t)
	defer cleanup()
	id := seedStudentAttendance(t, app.DB, "S001", "Alice", "2026-05-31 09:00:00", "")

	body := fmt.Sprintf(`{"id":%d,"user_type":"student","check_out_time":"2026-05-31 17:00:00","reason":"   "}`, id)
	req := reqWithSuperAdmin("POST", "/api/v1/attendance/edit", body, app)
	w := doReq(app.HandleAttendanceEdit, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
	var n int
	app.DB.QueryRow("SELECT COUNT(*) FROM attendance_edits WHERE attendance_id = ?", id).Scan(&n)
	if n != 0 {
		t.Errorf("no audit row should be written, got %d", n)
	}
}

func TestAttendanceEdit_RejectsCheckoutBeforeCheckin(t *testing.T) {
	app, cleanup := setupTrackerTest(t)
	defer cleanup()
	id := seedStudentAttendance(t, app.DB, "S001", "Alice", "2026-05-31 09:00:00", "")

	body := fmt.Sprintf(`{"id":%d,"user_type":"student","check_out_time":"2026-05-31 08:00:00","reason":"oops"}`, id)
	req := reqWithSuperAdmin("POST", "/api/v1/attendance/edit", body, app)
	w := doReq(app.HandleAttendanceEdit, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
	var checkOut sql.NullString
	app.DB.QueryRow("SELECT check_out_time FROM attendance WHERE id = ?", id).Scan(&checkOut)
	if checkOut.Valid {
		t.Error("row should remain unchanged on validation failure")
	}
}

func TestAttendanceEdit_RejectsFutureCheckin(t *testing.T) {
	app, cleanup := setupTrackerTest(t)
	defer cleanup()
	id := seedStudentAttendance(t, app.DB, "S001", "Alice", "2026-05-31 09:00:00", "")

	future := time.Now().Add(48 * time.Hour).Format("2006-01-02 15:04:05")
	body := fmt.Sprintf(`{"id":%d,"user_type":"student","check_in_time":%q,"reason":"future trip"}`, id, future)
	req := reqWithSuperAdmin("POST", "/api/v1/attendance/edit", body, app)
	w := doReq(app.HandleAttendanceEdit, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestAttendanceEdit_NotFound(t *testing.T) {
	app, cleanup := setupTrackerTest(t)
	defer cleanup()

	body := `{"id":999999,"user_type":"student","check_out_time":"2026-05-31 17:00:00","reason":"x"}`
	req := reqWithSuperAdmin("POST", "/api/v1/attendance/edit", body, app)
	w := doReq(app.HandleAttendanceEdit, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestAttendees_EditedFlag(t *testing.T) {
	app, cleanup := setupTrackerTest(t)
	defer cleanup()

	// Insert today's attendance so it shows up in TodayAttendees.
	today := time.Now().Format("2006-01-02 15:04:05")
	id := seedStudentAttendance(t, app.DB, "S001", "Alice", today, "")

	// Apply an edit.
	body := fmt.Sprintf(`{"id":%d,"user_type":"student","check_out_time":%q,"reason":"end of session"}`,
		id, time.Now().Add(time.Hour).Format("2006-01-02 15:04:05"))
	req := reqWithSuperAdmin("POST", "/api/v1/attendance/edit", body, app)
	w := doReq(app.HandleAttendanceEdit, req)
	if w.Code != http.StatusOK {
		t.Fatalf("edit failed: code=%d body=%s", w.Code, w.Body.String())
	}

	// Read back through HandleAttendees and confirm edited=true.
	getReq := reqWithSuperAdmin("GET", "/api/attendees", "", app)
	getW := doReq(app.HandleAttendees, getReq)
	var rows []map[string]any
	if err := json.NewDecoder(getW.Body).Decode(&rows); err != nil {
		t.Fatalf("decode: %v", err)
	}
	var found map[string]any
	for _, r := range rows {
		if int(r["id"].(float64)) == int(id) && r["user_type"] == "student" {
			found = r
			break
		}
	}
	if found == nil {
		t.Fatalf("edited row not found in /api/attendees response: %v", rows)
	}
	if found["edited"] != true {
		t.Errorf("expected edited=true, got %v", found["edited"])
	}
}
