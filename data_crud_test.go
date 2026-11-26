package main

import (
	"net/http"
	"testing"
)

// TestSave_RejectsDuplicateID covers the bug where Duplicate with an existing
// ID silently overwrote the original record (issue #8).
func TestSave_RejectsDuplicateID(t *testing.T) {
	app, cleanup := setupTrackerTest(t)
	defer cleanup()

	body := `{"action":"save","type":"students","original_id":"","data":{"id":"S001","first_name":"Mallory","last_name":"NewKid"}}`
	req := reqWithSuperAdmin("POST", "/api/v1/data", body, app)
	w := doReq(app.HandleDataCRUD, req)

	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d body=%s", w.Code, w.Body.String())
	}
	resp := mustDecode(t, w)
	if resp["ok"] != false {
		t.Errorf("expected ok=false, got %v", resp["ok"])
	}

	// Original record must be unchanged
	var first, last string
	if err := app.DB.QueryRow("SELECT first_name, last_name FROM students WHERE id = 'S001'").Scan(&first, &last); err != nil {
		t.Fatalf("query: %v", err)
	}
	if first != "Alice" || last != "" {
		t.Errorf("original S001 was overwritten: first=%q last=%q (want first=Alice last=empty)", first, last)
	}
}

func TestSave_AcceptsNewID(t *testing.T) {
	app, cleanup := setupTrackerTest(t)
	defer cleanup()

	body := `{"action":"save","type":"students","original_id":"","data":{"id":"S999","first_name":"New","last_name":"Student"}}`
	req := reqWithSuperAdmin("POST", "/api/v1/data", body, app)
	w := doReq(app.HandleDataCRUD, req)
	resp := mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("expected ok=true, got code=%d resp=%v", w.Code, resp)
	}
	var n int
	app.DB.QueryRow("SELECT COUNT(*) FROM students WHERE id = 'S999'").Scan(&n)
	if n != 1 {
		t.Errorf("expected new row inserted, got %d", n)
	}
}

func TestSave_AllowsEditExisting(t *testing.T) {
	app, cleanup := setupTrackerTest(t)
	defer cleanup()

	body := `{"action":"save","type":"students","original_id":"S001","data":{"id":"S001","first_name":"Alice","last_name":"Renamed"}}`
	req := reqWithSuperAdmin("POST", "/api/v1/data", body, app)
	w := doReq(app.HandleDataCRUD, req)
	resp := mustDecode(t, w)
	if w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("edit failed: code=%d resp=%v", w.Code, resp)
	}

	var last string
	app.DB.QueryRow("SELECT last_name FROM students WHERE id = 'S001'").Scan(&last)
	if last != "Renamed" {
		t.Errorf("expected last_name=Renamed, got %q", last)
	}
}

func TestSave_RejectsChangingIDOnEdit(t *testing.T) {
	app, cleanup := setupTrackerTest(t)
	defer cleanup()

	body := `{"action":"save","type":"students","original_id":"S001","data":{"id":"S002","first_name":"Alice","last_name":""}}`
	req := reqWithSuperAdmin("POST", "/api/v1/data", body, app)
	w := doReq(app.HandleDataCRUD, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", w.Code, w.Body.String())
	}
	resp := mustDecode(t, w)
	if resp["ok"] != false {
		t.Errorf("expected ok=false, got %v", resp)
	}
}
