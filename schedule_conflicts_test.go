package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestScheduleConflictsAPI_ReportsOverlap exercises the route plumbing end to
// end: two overlapping schedules in the DB should surface as conflicts via
// the /api/v1/schedule/conflicts handler.
func TestScheduleConflictsAPI_ReportsOverlap(t *testing.T) {
	app, cleanup := setupTrackerTest(t)
	defer cleanup()

	// Pick a day-of-week that falls within the next 4 weeks (any weekday works).
	day := time.Now().Weekday().String()

	// Two schedules: same teacher, same room, overlapping times.
	_, err := app.DB.Exec(
		`INSERT OR REPLACE INTO schedules (id, day_of_week, start_time, end_time, teacher_id, room_id, subject, student_ids, type, deleted)
		 VALUES ('SCHA', ?, '09:00', '10:00', 'T001', 'R1', 'Math',    'S001', 'class', 0),
		        ('SCHB', ?, '09:30', '10:30', 'T001', 'R1', 'Science', 'S002', 'class', 0)`,
		day, day,
	)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/schedule/conflicts", nil)
	w := httptest.NewRecorder()
	app.HandleScheduleConflicts(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var conflicts []map[string]any
	if err := json.NewDecoder(w.Body).Decode(&conflicts); err != nil {
		t.Fatalf("decode: %v", err)
	}

	involving := func(scheduleID string) []map[string]any {
		var out []map[string]any
		for _, c := range conflicts {
			s1, _ := c["session1"].(map[string]any)
			s2, _ := c["session2"].(map[string]any)
			if (s1 != nil && s1["schedule_id"] == scheduleID) || (s2 != nil && s2["schedule_id"] == scheduleID) {
				out = append(out, c)
			}
		}
		return out
	}

	if len(involving("SCHB")) == 0 {
		t.Fatalf("expected conflicts referencing SCHB; got %d total: %v", len(conflicts), conflicts)
	}

	types := map[string]bool{}
	for _, c := range involving("SCHB") {
		if s, ok := c["type"].(string); ok {
			types[s] = true
		}
	}
	if !types["room"] {
		t.Errorf("expected a room conflict (R1 double-booked); types seen: %v", types)
	}
	if !types["teacher"] {
		t.Errorf("expected a teacher conflict (T001 double-booked); types seen: %v", types)
	}
}
