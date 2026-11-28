package main

import (
	"database/sql"
	"fmt"
	"net/http"
	"testing"
)

// TestTrackerRespond_RequiresEveryPendingSignoff: checkout through
// /api/tracker/respond must answer every pending sign-off task, the same rule
// /api/checkout enforces. An empty or partial list is refused before any
// write; a complete list checks the student out.
func TestTrackerRespond_RequiresEveryPendingSignoff(t *testing.T) {
	app, cleanup := setupS1CTest(t)
	defer cleanup()
	app.PinMode = "off"
	app.SetRequirePIN(false)

	first := createSignoffItem(t, app, "S001", "Finish Worksheet")
	second := createSignoffItem(t, app, "S001", "Read Chapter")

	if resp := decodeResp(t, postJSON(app.HandleCheckIn, `{"student_name":"Alice","device_type":"mobile"}`)); resp["ok"] != true {
		t.Fatalf("check-in failed: %v", resp)
	}

	stillOpen := func(label string) {
		t.Helper()
		var checkOut sql.NullString
		if err := app.DB.QueryRow(
			`SELECT check_out_time FROM attendance WHERE student_id = 'S001' AND date(check_in_time) = date('now','localtime')`,
		).Scan(&checkOut); err != nil {
			t.Fatalf("%s: attendance row missing: %v", label, err)
		}
		if checkOut.Valid {
			t.Errorf("%s: student was checked out (%v), want the check-in still open", label, checkOut.String)
		}
		if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM tracker_responses WHERE student_id = 'S001'`); n != 0 {
			t.Errorf("%s: %d tracker_responses rows written, want 0", label, n)
		}
	}
	refused := func(label, responses string, wantMissing int) {
		t.Helper()
		w := postJSON(app.HandleTrackerRespond, respondBody("Alice", "S001", "", responses))
		resp := decodeResp(t, w)
		if w.Code != http.StatusOK || resp["ok"] != false || resp["pending_tasks"] != true {
			t.Fatalf("%s: code=%d resp=%v, want ok=false pending_tasks=true", label, w.Code, resp)
		}
		if msg, _ := resp["error"].(string); msg != "Please complete required tasks before checking out" {
			t.Errorf("%s: error = %q", label, msg)
		}
		if items, _ := resp["items"].([]any); len(items) != wantMissing {
			t.Errorf("%s: %d missing items reported, want %d", label, len(items), wantMissing)
		}
		stillOpen(label)
	}

	refused("empty list", `[]`, 2)
	refused("omitted list", `null`, 2)
	refused("partial list", fmt.Sprintf(
		`[{"item_type":"personal","item_id":%d,"item_name":"Finish Worksheet","status":"done"}]`, first), 1)
	refused("other item only", `[{"item_type":"personal","item_id":999999,"item_name":"Unrelated","status":"done"}]`, 2)

	w := postJSON(app.HandleTrackerRespond, respondBody("Alice", "S001", "", fmt.Sprintf(
		`[{"item_type":"personal","item_id":%d,"item_name":"Finish Worksheet","status":"done"},`+
			`{"item_type":"personal","item_id":%d,"item_name":"Read Chapter","status":"not_done","notes":"tomorrow"}]`, first, second)))
	if resp := decodeResp(t, w); w.Code != http.StatusOK || resp["ok"] != true {
		t.Fatalf("complete list: code=%d resp=%v", w.Code, resp)
	}
	if n := mustCount(t, app.DB, `SELECT COUNT(*) FROM tracker_responses WHERE student_id = 'S001'`); n != 2 {
		t.Errorf("complete list: %d response rows, want 2", n)
	}
}
