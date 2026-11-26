package database_test

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"classgo/internal/database"
	"classgo/internal/models"
)

// Regression coverage for monthly tracker-item due-listing. A freshly-created
// monthly center item must appear in a student's due list, including right
// after daily/weekly items were created and soft-deleted (the sequence
// tracker-recurrence.spec.ts exercises). Added while investigating an e2e flake
// on that case; these confirm the DB layer is correct (the e2e failure is a
// harness/environment artifact, not a product bug).

func setupDueDB(t *testing.T) *sql.DB {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "classgo.db")
	db, err := database.OpenDB(dbPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.MigrateDB(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	// The real server seeds sample/library task items on startup (main.go);
	// the e2e DB has them, so reproduce that here.
	database.SeedSampleData(db)
	if _, err := db.Exec(
		"INSERT INTO students (id, first_name, last_name, active) VALUES ('S001', 'Alice', 'Wang', 1)",
	); err != nil {
		t.Fatalf("seed student: %v", err)
	}
	return db
}

// createGlobal mirrors POST /api/v1/tracker/items (HandleTrackerItems → center
// scope, type=todo, the handler's defaults).
func createGlobal(t *testing.T, db *sql.DB, name, recurrence string) int {
	t.Helper()
	id, err := database.SaveTrackerItem(db, models.TaskItem{
		Name:       name,
		Recurrence: recurrence,
		Priority:   "medium",
		Type:       models.TaskTypeTodo,
		CreatedBy:  "admin",
		Active:     true,
	})
	if err != nil {
		t.Fatalf("create %s item: %v", recurrence, err)
	}
	return int(id)
}

func dueHas(due []models.DueItem, id int) bool {
	for _, d := range due {
		if d.ItemID == id {
			return true
		}
	}
	return false
}

func dueIDs(due []models.DueItem) []int {
	ids := make([]int, 0, len(due))
	for _, d := range due {
		ids = append(ids, d.ItemID)
	}
	return ids
}

// Control: a monthly item on its own must be due.
func TestDueList_MonthlyAlone(t *testing.T) {
	db := setupDueDB(t)
	today := time.Now().Format("2006-01-02")

	m := createGlobal(t, db, "Monthly Alone", "monthly")
	due, err := database.GetDueItems(db, "S001", today)
	if err != nil {
		t.Fatalf("GetDueItems: %v", err)
	}
	if !dueHas(due, m) {
		t.Fatalf("monthly item %d not in due list (alone); due=%v", m, dueIDs(due))
	}
}

// The exact failing e2e sequence: daily create+delete, weekly create+delete,
// then monthly create — the monthly item must still be due.
func TestDueList_MonthlyAfterDailyWeekly(t *testing.T) {
	db := setupDueDB(t)
	today := time.Now().Format("2006-01-02")

	d := createGlobal(t, db, "Daily X", "daily")
	if err := database.DeleteTrackerItem(db, d, "admin"); err != nil {
		t.Fatalf("delete daily: %v", err)
	}
	w := createGlobal(t, db, "Weekly X", "weekly")
	if err := database.DeleteTrackerItem(db, w, "admin"); err != nil {
		t.Fatalf("delete weekly: %v", err)
	}
	m := createGlobal(t, db, "Monthly X", "monthly")

	due, err := database.GetDueItems(db, "S001", today)
	if err != nil {
		t.Fatalf("GetDueItems: %v", err)
	}
	if !dueHas(due, m) {
		t.Fatalf("monthly item %d missing from due list after daily(%d)+weekly(%d) create+delete; due=%v",
			m, d, w, dueIDs(due))
	}
}
