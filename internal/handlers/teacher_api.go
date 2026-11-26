package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

	"classgo/internal/database"
	"classgo/internal/models"
)

func (a *App) HandleTeacherSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	if q == "" {
		writeJSON(w, http.StatusOK, []any{})
		return
	}
	teachers, err := database.SearchTeachers(a.DB, q, 10)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
		return
	}
	if teachers == nil {
		teachers = []models.Teacher{}
	}
	writeJSON(w, http.StatusOK, teachers)
}

func (a *App) HandleTeacherCheckIn(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		TeacherName string `json:"teacher_name"`
		TeacherID   string `json:"teacher_id"`
		DeviceType  string `json:"device_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid request"})
		return
	}

	if req.TeacherID != "" && req.TeacherName == "" {
		req.TeacherName = a.lookupTeacherName(req.TeacherID)
	}
	if req.TeacherName == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Name is required"})
		return
	}
	if req.TeacherID == "" {
		req.TeacherID = a.findTeacherID(req.TeacherName)
	}
	if req.TeacherID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Teacher not found. Please check the name and try again."})
		return
	}

	if req.DeviceType != "mobile" && req.DeviceType != "kiosk" {
		req.DeviceType = "mobile"
	}

	var existingID int
	err := a.DB.QueryRow(
		"SELECT id FROM teacher_attendance WHERE teacher_id = ? AND date(check_in_time) = date('now','localtime') AND check_out_time IS NULL LIMIT 1",
		req.TeacherID,
	).Scan(&existingID)
	if err == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "Already checked in today!"})
		return
	}

	if _, err := a.DB.Exec(
		"INSERT INTO teacher_attendance (teacher_id, teacher_name, device_type) VALUES (?, ?, ?)",
		req.TeacherID, req.TeacherName, req.DeviceType,
	); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Failed to record attendance"})
		log.Printf("Teacher checkin insert error: %v", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": fmt.Sprintf("Welcome, %s!", req.TeacherName)})
}

func (a *App) HandleTeacherCheckOut(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		TeacherName string `json:"teacher_name"`
		TeacherID   string `json:"teacher_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid request"})
		return
	}

	if req.TeacherID != "" && req.TeacherName == "" {
		req.TeacherName = a.lookupTeacherName(req.TeacherID)
	}
	if req.TeacherName == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Name is required"})
		return
	}
	if req.TeacherID == "" {
		req.TeacherID = a.findTeacherID(req.TeacherName)
	}
	if req.TeacherID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Teacher not found"})
		return
	}

	result, err := a.DB.Exec(
		"UPDATE teacher_attendance SET check_out_time = datetime('now','localtime') WHERE teacher_id = ? AND date(check_in_time) = date('now','localtime') AND check_out_time IS NULL",
		req.TeacherID,
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Database error"})
		return
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "No active check-in found"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": fmt.Sprintf("Goodbye, %s!", req.TeacherName)})
}

// HandleTeacherStatus returns whether a teacher is currently checked in today.
func (a *App) HandleTeacherStatus(w http.ResponseWriter, r *http.Request) {
	teacherName := r.URL.Query().Get("teacher_name")
	teacherID := r.URL.Query().Get("teacher_id")
	if teacherID == "" && teacherName != "" {
		teacherID = a.findTeacherID(teacherName)
	}
	if teacherID == "" {
		writeJSON(w, http.StatusOK, map[string]any{"checked_in": false})
		return
	}

	var id int
	var checkOutTime sql.NullString
	err := a.DB.QueryRow(
		"SELECT id, check_out_time FROM teacher_attendance WHERE teacher_id = ? AND date(check_in_time) = date('now','localtime') ORDER BY check_in_time DESC LIMIT 1",
		teacherID,
	).Scan(&id, &checkOutTime)
	if err == sql.ErrNoRows {
		writeJSON(w, http.StatusOK, map[string]any{"checked_in": false})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"checked_in": false, "error": "Database error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"checked_in":  true,
		"checked_out": checkOutTime.Valid,
	})
}

func (a *App) lookupTeacherName(teacherID string) string {
	var firstName, lastName string
	err := a.DB.QueryRow(
		"SELECT first_name, last_name FROM teachers WHERE id = ? AND active = 1 AND deleted = 0",
		teacherID,
	).Scan(&firstName, &lastName)
	if err != nil {
		return ""
	}
	return firstName + " " + lastName
}

func (a *App) findTeacherID(name string) string {
	name = strings.TrimSpace(name)
	nameLower := strings.ToLower(name)

	var id string
	err := a.DB.QueryRow(
		"SELECT id FROM teachers WHERE LOWER(first_name || ' ' || last_name) = ? AND active = 1 AND deleted = 0 LIMIT 1",
		nameLower,
	).Scan(&id)
	if err == nil {
		return id
	}

	err = a.DB.QueryRow(
		"SELECT id FROM teachers WHERE LOWER(first_name) = ? AND active = 1 AND deleted = 0 LIMIT 1",
		nameLower,
	).Scan(&id)
	if err == nil {
		return id
	}
	return ""
}
