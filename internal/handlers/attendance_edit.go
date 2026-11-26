package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"classgo/internal/models"
)

// HandleAttendanceEdit lets an admin correct check_in_time / check_out_time on
// an existing student or teacher attendance row. Every edit is logged to
// attendance_edits with the old/new values, editor, and a required reason.
func (a *App) HandleAttendanceEdit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sess := a.GetSession(r)
	if sess == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Not authenticated"})
		return
	}
	if sess.Role != "admin" {
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "Admin access required"})
		return
	}

	var req struct {
		ID           int     `json:"id"`
		UserType     string  `json:"user_type"`
		CheckInTime  *string `json:"check_in_time"`
		CheckOutTime *string `json:"check_out_time"`
		Reason       string  `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid request"})
		return
	}

	if req.ID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "id is required"})
		return
	}
	if req.UserType != "student" && req.UserType != "teacher" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "user_type must be 'student' or 'teacher'"})
		return
	}
	if req.CheckInTime == nil && req.CheckOutTime == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Provide check_in_time and/or check_out_time"})
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Reason is required"})
		return
	}

	table := "attendance"
	if req.UserType == "teacher" {
		table = "teacher_attendance"
	}

	// Load existing row.
	var oldCheckIn string
	var oldCheckOut sql.NullString
	err := a.DB.QueryRow(
		"SELECT check_in_time, check_out_time FROM "+table+" WHERE id = ?",
		req.ID,
	).Scan(&oldCheckIn, &oldCheckOut)
	if err == sql.ErrNoRows {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Attendance row not found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Database error"})
		return
	}

	// Compute effective new values.
	oldCheckInTime, _ := models.ParseTimestamp(oldCheckIn)
	var oldCheckOutTime *time.Time
	if oldCheckOut.Valid {
		t, _ := models.ParseTimestamp(oldCheckOut.String)
		oldCheckOutTime = &t
	}

	newCheckInTime := oldCheckInTime
	checkInChanged := false
	if req.CheckInTime != nil {
		s := strings.TrimSpace(*req.CheckInTime)
		if s == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "check_in_time cannot be cleared"})
			return
		}
		t, err := parseEditTime(s)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid check_in_time: " + err.Error()})
			return
		}
		newCheckInTime = t
		checkInChanged = !t.Equal(oldCheckInTime)
	}

	var newCheckOutTime *time.Time
	checkOutChanged := false
	clearCheckOut := false
	if req.CheckOutTime != nil {
		s := strings.TrimSpace(*req.CheckOutTime)
		if s == "" {
			// Explicit clear.
			newCheckOutTime = nil
			clearCheckOut = oldCheckOutTime != nil
			checkOutChanged = clearCheckOut
		} else {
			t, err := parseEditTime(s)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid check_out_time: " + err.Error()})
				return
			}
			newCheckOutTime = &t
			if oldCheckOutTime == nil || !t.Equal(*oldCheckOutTime) {
				checkOutChanged = true
			}
		}
	} else {
		newCheckOutTime = oldCheckOutTime
	}

	if !checkInChanged && !checkOutChanged {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "No changes provided"})
		return
	}

	now := time.Now()
	if newCheckInTime.After(now) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "check_in_time cannot be in the future"})
		return
	}
	if newCheckOutTime != nil {
		if newCheckOutTime.Before(newCheckInTime) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "check_out_time must be on or after check_in_time"})
			return
		}
		if newCheckOutTime.After(now.Add(24 * time.Hour)) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "check_out_time is too far in the future"})
			return
		}
	}

	editedBy := sess.EntityID
	if editedBy == "" {
		editedBy = sess.Username
	}

	tx, err := a.DB.Begin()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Database error"})
		return
	}
	defer tx.Rollback()

	var setParts []string
	var args []any
	if checkInChanged {
		setParts = append(setParts, "check_in_time = ?")
		args = append(args, formatStoredTime(newCheckInTime))
	}
	if checkOutChanged {
		if clearCheckOut || newCheckOutTime == nil {
			setParts = append(setParts, "check_out_time = NULL")
		} else {
			setParts = append(setParts, "check_out_time = ?")
			args = append(args, formatStoredTime(*newCheckOutTime))
		}
	}
	args = append(args, req.ID)
	if _, err := tx.Exec(
		"UPDATE "+table+" SET "+strings.Join(setParts, ", ")+" WHERE id = ?",
		args...,
	); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Failed to update attendance"})
		return
	}

	if _, err := tx.Exec(
		`INSERT INTO attendance_edits
		 (attendance_id, user_type, old_check_in_time, new_check_in_time, old_check_out_time, new_check_out_time, reason, edited_by)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		req.ID, req.UserType,
		formatStoredTime(oldCheckInTime),
		formatStoredTime(newCheckInTime),
		nullableTime(oldCheckOutTime),
		nullableTime(newCheckOutTime),
		reason, editedBy,
	); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Failed to record edit"})
		return
	}

	if err := tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Database error"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// parseEditTime accepts the loose datetime strings the admin form emits
// (HTML datetime-local, ISO with/without seconds, with or without "Z").
func parseEditTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "T", " ")
	s = strings.TrimSuffix(s, "Z")
	if idx := strings.LastIndexAny(s, "+-"); idx > 10 {
		s = s[:idx]
	}
	s = strings.TrimSpace(s)
	layouts := []string{
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("expected YYYY-MM-DD HH:MM[:SS]")
}

func formatStoredTime(t time.Time) string {
	return t.Format("2006-01-02 15:04:05")
}

func nullableTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return formatStoredTime(*t)
}
