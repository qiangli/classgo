package main

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"classgo/internal/handlers"
)

func setupTeacherTest(t *testing.T) (*handlers.App, func()) {
	t.Helper()
	app, cleanup := setupTest(t)
	for _, tr := range []struct{ id, first, last, subjects string }{
		{"T001", "Carol", "Doe", "Math"},
		{"T002", "Dan", "Roe", "English;History"},
	} {
		if _, err := app.DB.Exec(
			"INSERT INTO teachers (id, first_name, last_name, subjects, active, deleted) VALUES (?, ?, ?, ?, 1, 0)",
			tr.id, tr.first, tr.last, tr.subjects,
		); err != nil {
			cleanup()
			t.Fatalf("seed teacher: %v", err)
		}
	}
	return app, cleanup
}

func TestTeacherCheckIn(t *testing.T) {
	app, cleanup := setupTeacherTest(t)
	defer cleanup()

	w := postJSON(app.HandleTeacherCheckIn, `{"teacher_name":"Carol Doe","device_type":"mobile"}`)
	resp := decodeResp(t, w)

	if w.Code != 200 || resp["ok"] != true {
		t.Fatalf("teacher check-in failed: code=%d resp=%v", w.Code, resp)
	}
	if msg, _ := resp["message"].(string); !strings.Contains(msg, "Carol") {
		t.Errorf("expected welcome message with name, got %q", msg)
	}

	var teacherID, deviceType string
	var checkOut any
	err := app.DB.QueryRow(
		"SELECT teacher_id, device_type, check_out_time FROM teacher_attendance WHERE teacher_name = ? AND date(check_in_time) = date('now','localtime')",
		"Carol Doe",
	).Scan(&teacherID, &deviceType, &checkOut)
	if err != nil {
		t.Fatalf("expected teacher_attendance row, got error: %v", err)
	}
	if teacherID != "T001" {
		t.Errorf("expected teacher_id=T001, got %q", teacherID)
	}
	if deviceType != "mobile" {
		t.Errorf("expected device_type=mobile, got %q", deviceType)
	}
	if checkOut != nil {
		t.Errorf("expected check_out_time nil, got %v", checkOut)
	}
}

func TestTeacherCheckInById(t *testing.T) {
	app, cleanup := setupTeacherTest(t)
	defer cleanup()

	w := postJSON(app.HandleTeacherCheckIn, `{"teacher_id":"T002","device_type":"kiosk"}`)
	resp := decodeResp(t, w)
	if resp["ok"] != true {
		t.Fatalf("teacher check-in by ID failed: %v", resp)
	}

	var name, deviceType string
	if err := app.DB.QueryRow(
		"SELECT teacher_name, device_type FROM teacher_attendance WHERE teacher_id = ?",
		"T002",
	).Scan(&name, &deviceType); err != nil {
		t.Fatalf("row missing: %v", err)
	}
	if name != "Dan Roe" {
		t.Errorf("expected name 'Dan Roe', got %q", name)
	}
	if deviceType != "kiosk" {
		t.Errorf("expected kiosk, got %q", deviceType)
	}
}

func TestTeacherCheckInUnknown(t *testing.T) {
	app, cleanup := setupTeacherTest(t)
	defer cleanup()

	w := postJSON(app.HandleTeacherCheckIn, `{"teacher_name":"Nobody Here","device_type":"mobile"}`)
	resp := decodeResp(t, w)

	if w.Code != 400 {
		t.Fatalf("expected 400, got %d: %v", w.Code, resp)
	}
	if resp["ok"] != false {
		t.Errorf("expected ok=false, got %v", resp["ok"])
	}
}

func TestTeacherCheckInDuplicate(t *testing.T) {
	app, cleanup := setupTeacherTest(t)
	defer cleanup()

	postJSON(app.HandleTeacherCheckIn, `{"teacher_name":"Carol Doe","device_type":"mobile"}`)
	w := postJSON(app.HandleTeacherCheckIn, `{"teacher_name":"Carol Doe","device_type":"mobile"}`)
	resp := decodeResp(t, w)
	if resp["ok"] != true {
		t.Fatalf("expected ok=true on duplicate, got %v", resp)
	}
	if msg, _ := resp["message"].(string); !strings.Contains(strings.ToLower(msg), "already") {
		t.Errorf("expected 'already' message, got %q", msg)
	}

	var count int
	app.DB.QueryRow("SELECT COUNT(*) FROM teacher_attendance WHERE teacher_id = 'T001'").Scan(&count)
	if count != 1 {
		t.Errorf("expected 1 row, got %d", count)
	}
}

func TestTeacherCheckOut(t *testing.T) {
	app, cleanup := setupTeacherTest(t)
	defer cleanup()

	postJSON(app.HandleTeacherCheckIn, `{"teacher_name":"Carol Doe","device_type":"mobile"}`)

	w := postJSON(app.HandleTeacherCheckOut, `{"teacher_name":"Carol Doe"}`)
	resp := decodeResp(t, w)
	if resp["ok"] != true {
		t.Fatalf("teacher check-out failed: %v", resp)
	}

	var checkOut any
	app.DB.QueryRow(
		"SELECT check_out_time FROM teacher_attendance WHERE teacher_id = 'T001'",
	).Scan(&checkOut)
	if checkOut == nil {
		t.Error("expected check_out_time to be set after check-out")
	}
}

func TestTeacherCheckOutNoCheckIn(t *testing.T) {
	app, cleanup := setupTeacherTest(t)
	defer cleanup()

	w := postJSON(app.HandleTeacherCheckOut, `{"teacher_name":"Carol Doe"}`)
	resp := decodeResp(t, w)
	if resp["ok"] != false {
		t.Errorf("expected ok=false when no check-in exists, got %v", resp)
	}
}

func TestTeacherSearch(t *testing.T) {
	app, cleanup := setupTeacherTest(t)
	defer cleanup()

	w := getJSON(app.HandleTeacherSearch, "/api/teachers/search?q=carol")
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var results []map[string]any
	json.NewDecoder(w.Body).Decode(&results)
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0]["id"] != "T001" {
		t.Errorf("expected id T001, got %v", results[0]["id"])
	}
}

func TestTeacherAppearsInAttendeesFeed(t *testing.T) {
	app, cleanup := setupTeacherTest(t)
	defer cleanup()

	// Check in one student (seeded) and one teacher
	postJSON(app.HandleCheckIn, `{"student_name":"Alice","pin":"1234","device_type":"mobile"}`)
	postJSON(app.HandleTeacherCheckIn, `{"teacher_name":"Carol Doe","device_type":"mobile"}`)

	w := getJSON(app.HandleAttendees, "/api/attendees")
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var attendees []map[string]any
	if err := json.NewDecoder(w.Body).Decode(&attendees); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(attendees) != 2 {
		t.Fatalf("expected 2 rows (1 student + 1 teacher), got %d: %v", len(attendees), attendees)
	}

	foundTeacher := false
	for _, a := range attendees {
		if a["user_type"] == "teacher" {
			foundTeacher = true
			if a["student_name"] != "Carol Doe" {
				t.Errorf("expected teacher name 'Carol Doe', got %v", a["student_name"])
			}
			if a["student_id"] != "T001" {
				t.Errorf("expected teacher id 'T001', got %v", a["student_id"])
			}
		}
	}
	if !foundTeacher {
		t.Error("teacher row missing from /api/attendees response")
	}
}

func TestTeacherStatus(t *testing.T) {
	app, cleanup := setupTeacherTest(t)
	defer cleanup()

	// Not yet checked in
	w := getJSON(app.HandleTeacherStatus, "/api/teacher/status?teacher_id=T001")
	resp := decodeResp(t, w)
	if resp["checked_in"] != false {
		t.Errorf("expected checked_in=false initially, got %v", resp)
	}

	// After check-in
	postJSON(app.HandleTeacherCheckIn, `{"teacher_id":"T001","device_type":"mobile"}`)
	w = getJSON(app.HandleTeacherStatus, "/api/teacher/status?teacher_name="+url.QueryEscape("Carol Doe"))
	resp = decodeResp(t, w)
	if resp["checked_in"] != true {
		t.Errorf("expected checked_in=true after check-in, got %v", resp)
	}
	if resp["checked_out"] != false {
		t.Errorf("expected checked_out=false, got %v", resp)
	}
}
