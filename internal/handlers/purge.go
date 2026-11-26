package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
)

// purgeMode controls how inbound references are handled when hard-deleting.
//
//	"strict"  — refuse if any references exist
//	"cascade" — delete the record AND all dependent rows (and remove from any list refs)
//	"detach"  — delete the record, NULL/blank dependent FKs (and remove from list refs);
//	            dependents whose FK is part of a primary key are deleted instead.
type depAction int

const (
	depDelete     depAction = iota // hard-delete dependent rows
	depNull                        // SET fk = NULL
	depBlank                       // SET fk = '' (for NOT NULL TEXT columns)
	depListRemove                  // remove from a semicolon-separated list column
)

// depRule describes one inbound reference from a dependent table to the entity being purged.
type depRule struct {
	table     string
	fkColumn  string
	extraCond string    // optional extra WHERE clause (e.g. "scope = 3"). Must be safe (no user input).
	cascade   depAction // what to do under cascade mode
	detach    depAction // what to do under detach mode
}

var purgeAllowedTypes = map[string]bool{
	"students":  true,
	"parents":   true,
	"teachers":  true,
	"rooms":     true,
	"schedules": true,
}

// dependentsFor returns the dependency rules for the given entity type.
// Both cascade and detach mode are honoured; strict mode just counts.
func dependentsFor(entity string) []depRule {
	switch entity {
	case "students":
		return []depRule{
			{table: "attendance", fkColumn: "student_id", cascade: depDelete, detach: depBlank},
			{table: "attendance_meta", fkColumn: "student_id", cascade: depDelete, detach: depNull},
			{table: "tracker_responses", fkColumn: "student_id", cascade: depDelete, detach: depBlank},
			{table: "student_tracker_items", fkColumn: "student_id", cascade: depDelete, detach: depBlank},
			{table: "task_items", fkColumn: "student_id", extraCond: "scope = 3", cascade: depDelete, detach: depNull},
			{table: "checkin_audit", fkColumn: "student_id", cascade: depDelete, detach: depNull},
			{table: "user_preferences", fkColumn: "user_id", extraCond: "user_type = 'student'", cascade: depDelete, detach: depDelete},
			{table: "schedules", fkColumn: "student_ids", cascade: depListRemove, detach: depListRemove},
		}
	case "parents":
		return []depRule{
			{table: "students", fkColumn: "parent_id", cascade: depNull, detach: depNull},
		}
	case "teachers":
		return []depRule{
			{table: "schedules", fkColumn: "teacher_id", cascade: depNull, detach: depNull},
			{table: "user_preferences", fkColumn: "user_id", extraCond: "user_type = 'teacher'", cascade: depDelete, detach: depDelete},
		}
	case "rooms":
		return []depRule{
			{table: "schedules", fkColumn: "room_id", cascade: depNull, detach: depNull},
		}
	case "schedules":
		return []depRule{
			{table: "task_items", fkColumn: "schedule_id", extraCond: "scope = 2", cascade: depDelete, detach: depNull},
			{table: "attendance_meta", fkColumn: "schedule_id", cascade: depDelete, detach: depNull},
		}
	}
	return nil
}

// countDependent returns the number of rows in the dependent table that reference id.
// For list-style columns (schedules.student_ids) it counts rows whose list contains id.
func countDependent(q sqlQuerier, rule depRule, id string) (int, error) {
	where := buildWhere(rule, id)
	var n int
	err := q.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s", rule.table, where), id).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count %s: %w", rule.table, err)
	}
	// For list columns the LIKE pre-filter may match substrings; verify with exact token match.
	if rule.cascade == depListRemove && n > 0 {
		n = 0
		rows, err := q.Query(fmt.Sprintf("SELECT %s FROM %s WHERE %s", rule.fkColumn, rule.table, where), id)
		if err != nil {
			return 0, fmt.Errorf("scan %s: %w", rule.table, err)
		}
		defer rows.Close()
		for rows.Next() {
			var raw sql.NullString
			if err := rows.Scan(&raw); err != nil {
				return 0, err
			}
			if listContains(raw.String, id) {
				n++
			}
		}
	}
	return n, nil
}

// buildWhere returns a WHERE clause body for the given rule. The placeholder `?`
// receives the entity id at query time. listRemove rules use LIKE for pre-filter;
// the caller must verify token boundaries afterwards.
func buildWhere(rule depRule, id string) string {
	var w string
	switch {
	case rule.cascade == depListRemove || rule.detach == depListRemove:
		// pre-filter; exact token match happens in Go
		_ = id // unused here — placeholder takes it
		w = fmt.Sprintf("%s LIKE '%%' || ? || '%%'", rule.fkColumn)
	default:
		w = fmt.Sprintf("%s = ?", rule.fkColumn)
	}
	if rule.extraCond != "" {
		w += " AND " + rule.extraCond
	}
	return w
}

// applyRule executes the chosen action for one dependency rule and returns rows affected.
func applyRule(tx *sql.Tx, rule depRule, id, mode string) (int, error) {
	action := rule.cascade
	if mode == "detach" {
		action = rule.detach
	}
	switch action {
	case depDelete:
		where := buildWhere(rule, id)
		res, err := tx.Exec(fmt.Sprintf("DELETE FROM %s WHERE %s", rule.table, where), id)
		if err != nil {
			return 0, fmt.Errorf("delete from %s: %w", rule.table, err)
		}
		n, _ := res.RowsAffected()
		return int(n), nil
	case depNull:
		where := buildWhere(rule, id)
		res, err := tx.Exec(fmt.Sprintf("UPDATE %s SET %s = NULL WHERE %s", rule.table, rule.fkColumn, where), id)
		if err != nil {
			return 0, fmt.Errorf("null %s: %w", rule.table, err)
		}
		n, _ := res.RowsAffected()
		return int(n), nil
	case depBlank:
		where := buildWhere(rule, id)
		res, err := tx.Exec(fmt.Sprintf("UPDATE %s SET %s = '' WHERE %s", rule.table, rule.fkColumn, where), id)
		if err != nil {
			return 0, fmt.Errorf("blank %s: %w", rule.table, err)
		}
		n, _ := res.RowsAffected()
		return int(n), nil
	case depListRemove:
		return removeFromList(tx, rule, id)
	}
	return 0, nil
}

// removeFromList scans rows whose list column may contain id (LIKE pre-filter),
// then for each row, splits the list on ';', drops exact-match tokens, and writes back.
func removeFromList(tx *sql.Tx, rule depRule, id string) (int, error) {
	where := buildWhere(rule, id)
	rows, err := tx.Query(fmt.Sprintf("SELECT rowid, %s FROM %s WHERE %s", rule.fkColumn, rule.table, where), id)
	if err != nil {
		return 0, fmt.Errorf("list scan %s: %w", rule.table, err)
	}
	type pending struct {
		rowid   int64
		newList string
	}
	var updates []pending
	for rows.Next() {
		var rowid int64
		var raw sql.NullString
		if err := rows.Scan(&rowid, &raw); err != nil {
			rows.Close()
			return 0, err
		}
		if !listContains(raw.String, id) {
			continue
		}
		updates = append(updates, pending{rowid: rowid, newList: removeListToken(raw.String, id)})
	}
	rows.Close()
	for _, u := range updates {
		if _, err := tx.Exec(fmt.Sprintf("UPDATE %s SET %s = ? WHERE rowid = ?", rule.table, rule.fkColumn), u.newList, u.rowid); err != nil {
			return 0, fmt.Errorf("list update %s: %w", rule.table, err)
		}
	}
	return len(updates), nil
}

func listTokens(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ";")
	out := parts[:0]
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

func listContains(s, id string) bool {
	for _, t := range listTokens(s) {
		if t == id {
			return true
		}
	}
	return false
}

func removeListToken(s, id string) string {
	tokens := listTokens(s)
	out := tokens[:0]
	for _, t := range tokens {
		if t != id {
			out = append(out, t)
		}
	}
	return strings.Join(out, ";")
}

// purgeOne hard-deletes a single record. Caller manages the transaction.
// Returns affected counts by table; on strict mode, returns an error if any dependents exist.
// Refuses to purge a record that is not already soft-deleted.
func purgeOne(tx *sql.Tx, entity, id, mode string) (map[string]int, error) {
	var deleted int
	if err := tx.QueryRow("SELECT deleted FROM "+entity+" WHERE id = ?", id).Scan(&deleted); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("record not found")
		}
		return nil, fmt.Errorf("check %s: %w", entity, err)
	}
	if deleted != 1 {
		return nil, fmt.Errorf("record is not soft-deleted; soft-delete first")
	}
	rules := dependentsFor(entity)
	if mode == "strict" {
		for _, r := range rules {
			n, err := countDependent(tx, r, id)
			if err != nil {
				return nil, err
			}
			if n > 0 {
				return nil, fmt.Errorf("strict: %d dependent row(s) in %s", n, r.table)
			}
		}
	}
	affected := map[string]int{}
	for _, r := range rules {
		n, err := applyRule(tx, r, id, mode)
		if err != nil {
			return nil, err
		}
		if n > 0 {
			affected[r.table] += n
		}
	}
	res, err := tx.Exec(fmt.Sprintf("DELETE FROM %s WHERE id = ?", entity), id)
	if err != nil {
		return nil, fmt.Errorf("delete %s: %w", entity, err)
	}
	n, _ := res.RowsAffected()
	affected[entity] = int(n)
	return affected, nil
}

// HandleRestore clears soft-delete flags for a single record.
func (a *App) HandleRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Type string `json:"type"`
		ID   string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid request"})
		return
	}
	if !purgeAllowedTypes[req.Type] {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Unknown type"})
		return
	}
	if req.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "ID is required"})
		return
	}
	res, err := a.DB.Exec("UPDATE "+req.Type+" SET deleted = 0, deleted_at = NULL, deleted_by = NULL WHERE id = ?", req.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Database error"})
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Record not found"})
		return
	}
	sess := a.GetSession(r)
	by := ""
	if sess != nil {
		by = sess.Username
	}
	log.Printf("restore: %s %s by %s", req.Type, req.ID, by)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// HandlePurgePreview returns dependent-row counts for ?type=…&id=… (or whole-tab when id omitted).
func (a *App) HandlePurgePreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	t := r.URL.Query().Get("type")
	id := r.URL.Query().Get("id")
	if !purgeAllowedTypes[t] {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Unknown type"})
		return
	}
	if id != "" {
		counts, total, err := previewOne(a.DB, t, id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "type": t, "id": id, "dependents": counts, "total": total})
		return
	}
	// Whole-tab preview: enumerate soft-deleted ids and sum dependent counts.
	rows, err := a.DB.Query("SELECT id FROM " + t + " WHERE deleted = 1")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Database error"})
		return
	}
	defer rows.Close()
	totals := map[string]int{}
	records := 0
	for rows.Next() {
		var rid string
		if err := rows.Scan(&rid); err != nil {
			continue
		}
		records++
		counts, _, err := previewOne(a.DB, t, rid)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		for table, n := range counts {
			totals[table] += n
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "type": t, "records": records, "dependents": totals})
}

func previewOne(db *sql.DB, entity, id string) (map[string]int, int, error) {
	counts := map[string]int{}
	total := 0
	for _, r := range dependentsFor(entity) {
		n, err := countDependent(db, r, id)
		if err != nil {
			return nil, 0, err
		}
		if n > 0 {
			counts[r.table] = n
			total += n
		}
	}
	return counts, total, nil
}

// HandlePurge hard-deletes one record with the chosen mode.
func (a *App) HandlePurge(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Type string `json:"type"`
		ID   string `json:"id"`
		Mode string `json:"mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid request"})
		return
	}
	if !purgeAllowedTypes[req.Type] {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Unknown type"})
		return
	}
	if req.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "ID is required"})
		return
	}
	if req.Mode != "strict" && req.Mode != "cascade" && req.Mode != "detach" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Mode must be strict, cascade, or detach"})
		return
	}
	tx, err := a.DB.Begin()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Database error"})
		return
	}
	affected, err := purgeOne(tx, req.Type, req.ID, req.Mode)
	if err != nil {
		tx.Rollback()
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if err := tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Commit failed"})
		return
	}
	sess := a.GetSession(r)
	by := ""
	if sess != nil {
		by = sess.Username
	}
	log.Printf("purge: %s %s by %s mode=%s affected=%v", req.Type, req.ID, by, req.Mode, affected)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "affected": affected})
}

// HandlePurgeBulk hard-deletes every soft-deleted row in {type} using the chosen mode.
// Strict-mode records with dependents are skipped (reported in `skipped`) without aborting the run.
func (a *App) HandlePurgeBulk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Type string `json:"type"`
		Mode string `json:"mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid request"})
		return
	}
	if !purgeAllowedTypes[req.Type] {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Unknown type"})
		return
	}
	if req.Mode != "strict" && req.Mode != "cascade" && req.Mode != "detach" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Mode must be strict, cascade, or detach"})
		return
	}
	rows, err := a.DB.Query("SELECT id FROM " + req.Type + " WHERE deleted = 1")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Database error"})
		return
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Scan failed"})
			return
		}
		ids = append(ids, id)
	}
	rows.Close()

	tx, err := a.DB.Begin()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Database error"})
		return
	}
	totals := map[string]int{}
	purged := 0
	skipped := []map[string]string{}
	for _, id := range ids {
		// Use a savepoint so a strict-mode skip doesn't abort the outer transaction.
		spName := "sp_purge_bulk"
		if _, err := tx.Exec("SAVEPOINT " + spName); err != nil {
			tx.Rollback()
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Savepoint failed"})
			return
		}
		affected, err := purgeOne(tx, req.Type, id, req.Mode)
		if err != nil {
			tx.Exec("ROLLBACK TO SAVEPOINT " + spName)
			tx.Exec("RELEASE SAVEPOINT " + spName)
			skipped = append(skipped, map[string]string{"id": id, "reason": err.Error()})
			continue
		}
		if _, err := tx.Exec("RELEASE SAVEPOINT " + spName); err != nil {
			tx.Rollback()
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Release failed"})
			return
		}
		for table, n := range affected {
			totals[table] += n
		}
		purged++
	}
	if err := tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Commit failed"})
		return
	}
	sess := a.GetSession(r)
	by := ""
	if sess != nil {
		by = sess.Username
	}
	log.Printf("purge-bulk: %s by %s mode=%s purged=%d skipped=%d affected=%v", req.Type, by, req.Mode, purged, len(skipped), totals)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"purged":   purged,
		"skipped":  skipped,
		"affected": totals,
	})
}

// sqlQuerier is the subset of *sql.DB / *sql.Tx used by countDependent.
type sqlQuerier interface {
	QueryRow(query string, args ...any) *sql.Row
	Query(query string, args ...any) (*sql.Rows, error)
}
