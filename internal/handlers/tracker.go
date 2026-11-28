package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"classgo/internal/auth"
	"classgo/internal/database"
	"classgo/internal/models"
)

// HandleTrackerDue returns due tracker items for a student today.
// Pass signoff_only=true to return only items that require signoff (used during checkout).
func (a *App) HandleTrackerDue(w http.ResponseWriter, r *http.Request) {
	studentID := r.URL.Query().Get("student_id")
	studentName := r.URL.Query().Get("student_name")
	signoffOnly := r.URL.Query().Get("signoff_only") == "true"

	if studentID == "" && studentName != "" {
		studentID = a.findStudentID(studentName)
	}
	if studentID == "" {
		writeJSON(w, http.StatusOK, []any{})
		return
	}

	var items []models.DueItem
	var err error
	if signoffOnly {
		items, err = database.PendingSignoffItems(a.DB, studentID)
	} else {
		today := time.Now().Format("2006-01-02")
		items, err = database.GetDueItems(a.DB, studentID, today)
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
		return
	}
	if items == nil {
		items = []models.DueItem{}
	}
	writeJSON(w, http.StatusOK, items)
}

// HandleTrackerRespond submits tracker responses and completes checkout atomically.
func (a *App) HandleTrackerRespond(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		StudentName string `json:"student_name"`
		StudentID   string `json:"student_id"`
		PIN         string `json:"pin"`
		Responses   []struct {
			ItemType string `json:"item_type"`
			ItemID   int    `json:"item_id"`
			ItemName string `json:"item_name"`
			Status   string `json:"status"`
			Notes    string `json:"notes"`
		} `json:"responses"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid request"})
		return
	}

	if req.StudentID != "" && req.StudentName == "" {
		req.StudentName = a.lookupStudentName(req.StudentID)
	}
	if req.StudentName == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Name is required"})
		return
	}
	if req.StudentID == "" {
		req.StudentID = a.findStudentID(req.StudentName)
	}

	// Refuse a name that is not on the roster before anything is checked or
	// written, with the same reply /api/checkin gives an unknown name.
	if req.StudentID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Student not found. Please check the name and try again."})
		return
	}

	// Validate PIN (center-wide and per-student override)
	_, pinErr := a.ValidatePIN(req.StudentID, req.PIN)
	if pinErr != "" {
		if strings.Contains(pinErr, "required") {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "needs_pin": true, "error": pinErr})
		} else {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": pinErr})
		}
		return
	}

	for _, resp := range req.Responses {
		if resp.Status != "done" && resp.Status != "not_done" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid status: " + resp.Status})
			return
		}
		if resp.ItemType != "global" && resp.ItemType != "personal" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid item type"})
			return
		}
	}

	// Checkout through respond must answer every pending sign-off task, the
	// same rule /api/checkout enforces; an empty or partial list is refused.
	if req.StudentID != "" {
		pending, err := database.PendingSignoffItems(a.DB, req.StudentID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Database error"})
			return
		}
		answered := make(map[string]bool, len(req.Responses))
		for _, resp := range req.Responses {
			answered[resp.ItemType+":"+strconv.Itoa(resp.ItemID)] = true
		}
		var missing []models.DueItem
		for _, it := range pending {
			if !answered[it.ItemType+":"+strconv.Itoa(it.ItemID)] {
				missing = append(missing, it)
			}
		}
		if len(missing) > 0 {
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":            false,
				"pending_tasks": true,
				"items":         missing,
				"error":         "Please complete required tasks before checking out",
			})
			return
		}
	}

	var responses []models.TrackerResponse
	for _, resp := range req.Responses {
		responses = append(responses, models.TrackerResponse{
			ItemType: resp.ItemType,
			ItemID:   resp.ItemID,
			ItemName: resp.ItemName,
			Status:   resp.Status,
			Notes:    resp.Notes,
		})
	}

	rows, err := database.SaveTrackerResponses(a.DB, req.StudentID, req.StudentName, responses)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Database error"})
		return
	}
	if rows == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "No active check-in found"})
		return
	}

	a.InvalidateProgressCache(req.StudentID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "Goodbye, " + req.StudentName + "!"})
}

// HandleLateSignoff records a late signoff for a task item (admin/teacher only).
func (a *App) HandleLateSignoff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	sess := a.GetSession(r)
	if sess == nil || (sess.UserType != "teacher" && sess.UserType != "admin" && sess.Role != "admin") {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "Only teachers and admins can record late signoffs"})
		return
	}

	var req struct {
		StudentID string `json:"student_id"`
		ItemID    int    `json:"item_id"`
		DueDate   string `json:"due_date"`
		Status    string `json:"status"`
		Notes     string `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Invalid request"})
		return
	}
	if req.StudentID == "" || req.ItemID == 0 || req.DueDate == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "student_id, item_id, and due_date are required"})
		return
	}
	if req.Status == "" {
		req.Status = "done"
	}
	if err := database.SaveLateSignoff(a.DB, req.StudentID, req.DueDate, req.ItemID, req.Status, req.Notes); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
		return
	}
	a.InvalidateProgressCache(req.StudentID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// HandleStudentFieldValues returns distinct values for a student field (for criteria dropdowns).
func (a *App) HandleStudentFieldValues(w http.ResponseWriter, r *http.Request) {
	field := r.URL.Query().Get("field")
	allowed := map[string]string{
		"grade":          "grade",
		"birthplace":     "birthplace",
		"school":         "school",
		"first_language": "first_language",
	}
	col, ok := allowed[field]
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Invalid field"})
		return
	}
	rows, err := a.DB.Query(
		"SELECT DISTINCT " + col + " FROM students WHERE " + col + " IS NOT NULL AND " + col + " != '' AND active = 1 AND deleted = 0 ORDER BY " + col,
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
		return
	}
	defer rows.Close()
	var values []string
	for rows.Next() {
		var v string
		rows.Scan(&v)
		values = append(values, v)
	}
	if values == nil {
		values = []string{}
	}
	writeJSON(w, http.StatusOK, values)
}

// HandleTrackerItems handles CRUD for global tracker items (admin only).
func (a *App) HandleTrackerItems(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		includeDeleted := r.URL.Query().Get("include_deleted") == "1"
		items, err := database.ListTrackerItems(a.DB, includeDeleted)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
			return
		}
		if items == nil {
			items = []models.TrackerItem{}
		}
		writeJSON(w, http.StatusOK, items)

	case http.MethodPost:
		var req struct {
			models.TrackerItem
			RequiresSignoff *bool `json:"requires_signoff"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Invalid request"})
			return
		}
		item := req.TrackerItem
		// Map requires_signoff to type for backward compat
		if item.Type == "" {
			if req.RequiresSignoff != nil && *req.RequiresSignoff {
				item.Type = models.TaskTypeTodo
			} else if req.RequiresSignoff != nil {
				item.Type = models.TaskTypeTask
			} else {
				item.Type = models.TaskTypeTodo // default for center items
			}
		}
		if item.Name == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Name is required"})
			return
		}
		if item.Priority == "" {
			item.Priority = "medium"
		}
		if item.Recurrence == "" {
			item.Recurrence = "daily"
		}
		if item.CreatedBy == "" {
			item.CreatedBy = "admin"
		}
		id, err := database.SaveTrackerItem(a.DB, item)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// HandleTrackerItemDelete soft-deletes a global tracker item (superadmin
// only, LAN-only). The route is registered behind RequireSuperAdminAPI; the
// handler repeats the same shared check because it needs the session.
func (a *App) HandleTrackerItemDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	sess := a.SuperAdminSession(w, r)
	if sess == nil {
		return
	}
	var req struct {
		ID int `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Invalid request"})
		return
	}
	deletedBy := sess.EntityID
	if deletedBy == "" {
		deletedBy = sess.Username
	}
	if err := database.DeleteTrackerItem(a.DB, req.ID, deletedBy); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// HandleTrackerResponses returns tracker responses for a student on a date (admin only).
func (a *App) HandleTrackerResponses(w http.ResponseWriter, r *http.Request) {
	studentID := r.URL.Query().Get("student_id")
	date := r.URL.Query().Get("date")
	if studentID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "student_id is required"})
		return
	}
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	responses, err := database.GetTrackerResponsesForDate(a.DB, studentID, date)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
		return
	}
	if responses == nil {
		responses = []models.TrackerResponse{}
	}
	writeJSON(w, http.StatusOK, responses)
}

// HandleStudentTrackerItems reads and saves personal tracker items. It
// requires a login (401 otherwise). An admin acts for any student; anyone
// else reads only the items of a student they may act for
// (canAccessStudent), creates items only for such a student (a student only
// for themselves) or as their own unassigned library template, and updates
// only a personal item they created. The update's scope and owner are in its
// WHERE clause (UpdateStudentTrackerItem), so a center-scoped item, a deleted
// one or another owner's is never written here.
func (a *App) HandleStudentTrackerItems(w http.ResponseWriter, r *http.Request) {
	sess := a.GetSession(r)
	if sess == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Authentication required"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		studentID := r.URL.Query().Get("student_id")
		if studentID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "student_id is required"})
			return
		}
		// Enforce access: users can only see items for students they have access to
		if sess.Role != "admin" {
			if !a.canAccessStudent(sess, studentID) {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "Access denied"})
				return
			}
		}
		items, err := database.ListStudentTrackerItems(a.DB, studentID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
			return
		}
		if items == nil {
			items = []models.StudentTrackerItem{}
		}
		writeJSON(w, http.StatusOK, items)

	case http.MethodPost:
		var req struct {
			models.StudentTrackerItem
			RequiresSignoff *bool `json:"requires_signoff"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Invalid request"})
			return
		}
		item := req.StudentTrackerItem
		if item.Name == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "name is required"})
			return
		}
		if item.Priority == "" {
			item.Priority = "medium"
		}
		if item.Recurrence == "" {
			item.Recurrence = "none"
		}
		// Map requires_signoff to type for backward compat
		if item.Type == "" {
			if req.RequiresSignoff != nil && *req.RequiresSignoff {
				item.Type = models.TaskTypeTodo
			} else {
				item.Type = models.TaskTypeTask
			}
		}
		// The id is 0 for a new item or the positive id of an existing one;
		// anything else is refused before any write.
		if item.ID < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Invalid id"})
			return
		}
		// Enforce ownership and access for everyone but an admin.
		ownerID := ""
		if sess.Role != "admin" {
			ownerID = sess.EntityID
			if ownerID == "" {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "Access denied"})
				return
			}
			// Students always create items for themselves; only admins/teachers can require signoff
			if sess.UserType == "student" {
				item.StudentID = sess.EntityID
			}
			if sess.UserType == "student" || sess.UserType == "parent" {
				item.Type = models.TaskTypeTask
			}
		}
		if item.ID > 0 {
			// Only a live personal item, and for anyone but an admin only
			// one the caller created: enforced by the UPDATE itself.
			ok, err := database.UpdateStudentTrackerItem(a.DB, item, ownerID)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
				return
			}
			if !ok {
				if ownerID != "" {
					writeJSON(w, http.StatusForbidden, map[string]any{"error": "Only the owner can edit this item"})
				} else {
					writeJSON(w, http.StatusNotFound, map[string]any{"error": "Item not found"})
				}
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": item.ID})
			return
		}
		// The one insert branch: a new item (id 0). Its owner is assigned
		// here, never taken from the request, and anyone but an admin
		// creates only for a student they may act for, or their own
		// unassigned library template.
		item.Active = true
		if sess.Role == "admin" {
			item.CreatedBy, item.OwnerType = "admin", "admin"
		} else {
			if item.StudentID != "" && !a.canAccessStudent(sess, item.StudentID) {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "Access denied"})
				return
			}
			item.CreatedBy, item.OwnerType = sess.EntityID, sess.UserType
		}
		id, err := database.InsertStudentTrackerItem(a.DB, item)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// HandleStudentTrackerItemDelete soft-deletes a personal tracker item. It
// requires a login: an admin deletes any personal item, anyone else only an
// item they created. The scope is enforced in the UPDATE's WHERE clause;
// center-scoped items are deleted only through the superadmin route
// /api/v1/tracker/items/delete.
func (a *App) HandleStudentTrackerItemDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	sess := a.GetSession(r)
	if sess == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Authentication required"})
		return
	}
	var req struct {
		ID int `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Invalid request"})
		return
	}
	ownerID := ""
	if sess.Role != "admin" {
		ownerID = sess.EntityID
		if ownerID == "" {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "Only the owner can delete this item"})
			return
		}
	}
	deletedBy := sess.EntityID
	if deletedBy == "" {
		deletedBy = sess.Username
	}
	ok, err := database.DeleteStudentTrackerItem(a.DB, req.ID, ownerID, deletedBy)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
		return
	}
	if !ok {
		var n int
		a.DB.QueryRow("SELECT COUNT(*) FROM task_items WHERE id = ? AND deleted = 0 AND scope = ?", req.ID, models.ScopePersonal).Scan(&n)
		if n > 0 {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "Only the owner can delete this item"})
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "Item not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// HandleTrackerComplete marks a one-time task as done/undone (student sign-off).
func (a *App) HandleTrackerComplete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID       int    `json:"id"`
		Complete bool   `json:"complete"`
		EntityID string `json:"entity_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Invalid request"})
		return
	}
	sess := a.GetSession(r)
	if sess == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Not authenticated"})
		return
	}
	// The item must be live and assigned to a student (an item with no
	// student, a library template or a center item, has no one to complete
	// it for). An admin may complete any such item; anyone else only one
	// for a student they may act for. The write is scoped to the item,
	// scope and student checked here.
	target, found, err := database.LiveItemForCompletion(a.DB, req.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "Item not found"})
		return
	}
	if target.StudentID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Item is not assigned to a student"})
		return
	}
	if !a.canAccessStudent(sess, target.StudentID) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "Access denied"})
		return
	}
	var ok bool
	if req.Complete {
		ok, err = database.CompleteTarget(a.DB, target, sess.EntityID)
	} else {
		ok, err = database.UncompleteTarget(a.DB, target)
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "Item not found"})
		return
	}
	a.InvalidateProgressCache(target.StudentID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// HandleTrackerBulkAssign creates the same item for multiple students in a class.
func (a *App) HandleTrackerBulkAssign(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		StudentIDs      []string `json:"student_ids"`
		ScheduleID      string   `json:"schedule_id"`
		Name            string   `json:"name"`
		Notes           string   `json:"notes"`
		StartDate       string   `json:"start_date"`
		EndDate         string   `json:"end_date"`
		Priority        string   `json:"priority"`
		Recurrence      string   `json:"recurrence"`
		Category        string   `json:"category"`
		RequiresSignoff *bool    `json:"requires_signoff"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Invalid request"})
		return
	}
	if req.Name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Name is required"})
		return
	}

	sess := a.GetSession(r)

	// Only teachers and admins can bulk-assign
	isTeacherOrAdmin := sess != nil && (sess.UserType == "teacher" || sess.UserType == "admin" || sess.Role == "admin")
	if !isTeacherOrAdmin {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "Only teachers and admins can bulk-assign"})
		return
	}

	// If schedule_id provided, get student IDs from that schedule
	studentIDs := req.StudentIDs
	if req.ScheduleID != "" && len(studentIDs) == 0 {
		var sids string
		err := a.DB.QueryRow("SELECT COALESCE(student_ids,'') FROM schedules WHERE id = ?", req.ScheduleID).Scan(&sids)
		if err == nil {
			for _, id := range splitSemicolon(sids) {
				studentIDs = append(studentIDs, id)
			}
		}
	}
	if len(studentIDs) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "No students specified"})
		return
	}

	createdBy := sess.EntityID
	ownerType := sess.UserType

	itemType := models.TaskTypeTodo
	if req.RequiresSignoff != nil && !*req.RequiresSignoff {
		itemType = models.TaskTypeTask
	}
	item := models.StudentTrackerItem{
		Name:       req.Name,
		Notes:      req.Notes,
		StartDate:  req.StartDate,
		EndDate:    req.EndDate,
		Priority:   req.Priority,
		Recurrence: req.Recurrence,
		Category:   req.Category,
		CreatedBy:  createdBy,
		OwnerType:  ownerType,
		Type:       itemType,
		Active:     true,
	}
	if item.Priority == "" {
		item.Priority = "medium"
	}
	if item.Recurrence == "" {
		item.Recurrence = "none"
	}

	if err := database.BulkCreateStudentItems(a.DB, studentIDs, item); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
		return
	}
	for _, sid := range studentIDs {
		a.InvalidateProgressCache(sid)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(studentIDs)})
}

// HandleTrackerProgress returns completion stats for students.
func (a *App) HandleTrackerProgress(w http.ResponseWriter, r *http.Request) {
	studentID := r.URL.Query().Get("student_id")
	startDate := r.URL.Query().Get("start_date")
	endDate := r.URL.Query().Get("end_date")

	if startDate == "" {
		startDate = time.Now().AddDate(0, 0, -7).Format("2006-01-02")
	}
	if endDate == "" {
		endDate = time.Now().Format("2006-01-02")
	}

	var studentIDs []string
	if studentID != "" {
		studentIDs = []string{studentID}
	} else {
		// Get student IDs based on session
		sess := a.GetSession(r)
		if sess != nil {
			switch sess.UserType {
			case "teacher":
				ids, _ := database.GetTeacherStudentIDs(a.DB, sess.EntityID)
				studentIDs = ids
			case "parent":
				ids, _ := database.GetParentStudentIDs(a.DB, sess.EntityID)
				studentIDs = ids
			case "student":
				studentIDs = []string{sess.EntityID}
			}
		}
	}

	if len(studentIDs) == 0 {
		writeJSON(w, http.StatusOK, []any{})
		return
	}

	stats, err := database.GetProgressStats(a.DB, studentIDs, startDate, endDate)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
		return
	}
	if stats == nil {
		stats = []models.ProgressStats{}
	}
	writeJSON(w, http.StatusOK, stats)
}

// HandleAdminProgressSummary returns cached progress stats for all students (admin only).
func (a *App) HandleAdminProgressSummary(w http.ResponseWriter, r *http.Request) {
	startDate := r.URL.Query().Get("start_date")
	endDate := r.URL.Query().Get("end_date")
	refresh := r.URL.Query().Get("refresh") == "true"

	if startDate == "" {
		startDate = time.Now().AddDate(0, 0, -7).Format("2006-01-02")
	}
	if endDate == "" {
		endDate = time.Now().Format("2006-01-02")
	}

	// If refresh requested or date range changed, clear entire cache
	a.progressMu.RLock()
	rangeChanged := a.progressStart != startDate || a.progressEnd != endDate
	cacheNil := a.progressCache == nil
	a.progressMu.RUnlock()

	if refresh || rangeChanged || cacheNil {
		a.progressMu.Lock()
		a.progressCache = nil
		a.progressStart = startDate
		a.progressEnd = endDate
		a.progressMu.Unlock()
	}

	// Get all active student IDs
	allIDs, err := database.GetAllActiveStudentIDs(a.DB)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
		return
	}

	// Find which students are missing from cache
	a.progressMu.RLock()
	var missingIDs []string
	for _, id := range allIDs {
		if _, ok := a.progressCache[id]; !ok {
			missingIDs = append(missingIDs, id)
		}
	}
	a.progressMu.RUnlock()

	// Recompute missing entries
	if len(missingIDs) > 0 {
		stats, err := database.GetProgressStats(a.DB, missingIDs, startDate, endDate)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
			return
		}
		a.progressMu.Lock()
		if a.progressCache == nil {
			a.progressCache = make(map[string]models.ProgressStats)
		}
		// Store computed stats
		for _, s := range stats {
			a.progressCache[s.StudentID] = s
		}
		// Store zero-stats for students with no responses (so they aren't re-queried)
		computed := make(map[string]bool)
		for _, s := range stats {
			computed[s.StudentID] = true
		}
		for _, id := range missingIDs {
			if !computed[id] {
				a.progressCache[id] = models.ProgressStats{StudentID: id}
			}
		}
		a.progressMu.Unlock()
	}

	// Collect results
	a.progressMu.RLock()
	result := make([]models.ProgressStats, 0, len(allIDs))
	for _, id := range allIDs {
		if s, ok := a.progressCache[id]; ok {
			result = append(result, s)
		}
	}
	a.progressMu.RUnlock()

	// Sort by student name
	for i := 0; i < len(result); i++ {
		for j := i + 1; j < len(result); j++ {
			if result[i].StudentName > result[j].StudentName {
				result[i], result[j] = result[j], result[i]
			}
		}
	}

	writeJSON(w, http.StatusOK, result)
}

// canAccessStudent checks if the session user has access to a student's data.
// Students can access their own. Parents can access their children. Teachers can access their scheduled students.
func (a *App) canAccessStudent(sess *auth.Session, studentID string) bool {
	if sess == nil || sess.Role == "admin" {
		return true
	}
	switch sess.UserType {
	case "student":
		return strings.EqualFold(sess.EntityID, studentID)
	case "parent":
		ids, _ := database.GetParentStudentIDs(a.DB, sess.EntityID)
		for _, id := range ids {
			if strings.EqualFold(id, studentID) {
				return true
			}
		}
		return false
	case "teacher":
		ids, _ := database.GetTeacherStudentIDs(a.DB, sess.EntityID)
		for _, id := range ids {
			if strings.EqualFold(id, studentID) {
				return true
			}
		}
		return false
	}
	return false
}

// HandleAssignLibraryItem copies a library (unassigned) item to one or more students.
func (a *App) HandleAssignLibraryItem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ItemID     int      `json:"item_id"`
		StudentIDs []string `json:"student_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Invalid request"})
		return
	}
	if req.ItemID == 0 || len(req.StudentIDs) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "item_id and student_ids are required"})
		return
	}

	// Load the source item
	var src models.StudentTrackerItem
	// Only personal items are library sources; a center-scoped item is
	// never read, copied or retired here.
	row := a.DB.QueryRow("SELECT "+database.StudentItemCols+" FROM task_items WHERE id = ? AND deleted = 0 AND scope = ?", req.ItemID, models.ScopePersonal)
	var err error
	src, err = database.ScanStudentItemRow(row)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "Item not found"})
		return
	}

	// Verify ownership
	sess := a.GetSession(r)
	if sess == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Authentication required"})
		return
	}
	ownerID := ""
	if sess.Role != "admin" {
		ownerID = sess.EntityID
	}
	if sess.Role != "admin" && (ownerID == "" || src.CreatedBy != ownerID) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "Only the owner can assign this item"})
		return
	}

	// Copy item properties into a new template for bulk creation
	item := models.StudentTrackerItem{
		Name:       src.Name,
		Notes:      src.Notes,
		StartDate:  src.StartDate,
		EndDate:    src.EndDate,
		Priority:   src.Priority,
		Recurrence: src.Recurrence,
		Category:   src.Category,
		CreatedBy:  src.CreatedBy,
		OwnerType:  src.OwnerType,
		Type:       src.Type,
		Active:     true,
	}

	if err := database.BulkCreateStudentItems(a.DB, req.StudentIDs, item); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Database error"})
		return
	}

	// Remove the unassigned template now that it has been assigned
	// (the write is limited to an unassigned personal template of the same
	// owner, so nothing else can be retired).
	if src.StudentID == "" {
		assignedBy := sess.EntityID
		if assignedBy == "" {
			assignedBy = sess.Username
		}
		if _, err := database.RetireLibraryItem(a.DB, src.ID, ownerID, assignedBy); err != nil {
			log.Printf("assign library item: retire template %d: %v", src.ID, err)
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(req.StudentIDs)})
}

// HandleAdminTaskOverride lets an admin flip a task's done/undone status with an optional note.
// POST /api/v1/tracker/override  body: {task_id, status: "done"|"not_done", note?}
func (a *App) HandleAdminTaskOverride(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		TaskID int    `json:"task_id"`
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Invalid request"})
		return
	}
	if req.TaskID == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "task_id is required"})
		return
	}
	if req.Status != "done" && req.Status != "not_done" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "status must be 'done' or 'not_done'"})
		return
	}
	sess := a.GetSession(r)
	if sess == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Not authenticated"})
		return
	}
	adminID := sess.EntityID
	if adminID == "" {
		adminID = sess.Username
	}
	if err := database.AdminSetTaskStatus(a.DB, req.TaskID, req.Status, adminID, req.Note); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if sid, err := database.GetStudentIDForResponseItem(a.DB, req.TaskID); err == nil && sid != "" {
		a.InvalidateProgressCache(sid)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// HandleAdminUserTasks returns the full task picture for any user (student/teacher/parent).
// GET /api/v1/admin/user-tasks?user_id=&user_type=[&start_date=&end_date=]
//
// Shape: { user_id, user_type, students: [{student_id, student_name, personal_items, due_items, global_items, latest_responses}] }
// For user_type=student: one entry. For teacher/parent: fan out via existing helpers.
func (a *App) HandleAdminUserTasks(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("user_id")
	userType := r.URL.Query().Get("user_type")
	startDate := r.URL.Query().Get("start_date")
	endDate := r.URL.Query().Get("end_date")
	if userID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "user_id is required"})
		return
	}
	if userType == "" {
		userType = "student"
	}

	var studentIDs []string
	switch userType {
	case "student":
		studentIDs = []string{userID}
	case "parent":
		ids, _ := database.GetParentStudentIDs(a.DB, userID)
		studentIDs = ids
	case "teacher":
		ids, _ := database.GetTeacherStudentIDs(a.DB, userID)
		studentIDs = ids
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "user_type must be student, parent, or teacher"})
		return
	}

	globalItems, err := database.ListTrackerItems(a.DB, false)
	if err != nil {
		globalItems = []models.TrackerItem{}
	}
	if globalItems == nil {
		globalItems = []models.TrackerItem{}
	}

	type studentBlock struct {
		StudentID       string                         `json:"student_id"`
		StudentName     string                         `json:"student_name"`
		PersonalItems   []models.StudentTrackerItem    `json:"personal_items"`
		DueItems        []models.DueItem               `json:"due_items"`
		LatestResponses map[int]models.TrackerResponse `json:"latest_responses"`
	}
	var blocks []studentBlock
	for _, sid := range studentIDs {
		personal, err := database.ListStudentTrackerItems(a.DB, sid)
		if err != nil || personal == nil {
			personal = []models.StudentTrackerItem{}
		}
		due, err := database.GetAllTasksForStudent(a.DB, sid)
		if err != nil || due == nil {
			due = []models.DueItem{}
		}
		latest, err := database.GetLatestResponseByItem(a.DB, sid, startDate, endDate)
		if err != nil || latest == nil {
			latest = map[int]models.TrackerResponse{}
		}
		blocks = append(blocks, studentBlock{
			StudentID:       sid,
			StudentName:     a.lookupStudentName(sid),
			PersonalItems:   personal,
			DueItems:        due,
			LatestResponses: latest,
		})
	}
	if blocks == nil {
		blocks = []studentBlock{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":      userID,
		"user_type":    userType,
		"students":     blocks,
		"global_items": globalItems,
	})
}

func splitSemicolon(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	sep := ";"
	if !strings.Contains(s, ";") {
		sep = ","
	}
	var result []string
	for _, p := range strings.Split(s, sep) {
		p = strings.TrimSpace(p)
		if p != "" {
			result = append(result, p)
		}
	}
	return result
}
