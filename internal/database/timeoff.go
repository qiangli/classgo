package database

import (
	"database/sql"
	"errors"

	"classgo/internal/models"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// ErrTimeOffNotFound is returned by UpdateTimeOff when no record has the id.
var ErrTimeOffNotFound = errors.New("time-off record not found")

// ErrTimeOffDuplicate is returned when a create or an update would give two
// records the same (user_id, user_type, date, schedule_type).
var ErrTimeOffDuplicate = errors.New("time-off record already exists")

// isUniqueViolation reports whether err is SQLite's UNIQUE constraint error.
func isUniqueViolation(err error) bool {
	var se *sqlite.Error
	return errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE
}

// CreateTimeOff inserts a new time-off record. Returns the new row ID, or
// ErrTimeOffDuplicate when a record with the same (user_id, user_type, date,
// schedule_type) exists; the existing record is left as it was.
func CreateTimeOff(db *sql.DB, userID, userType, date, typ, scheduleType string, hours float64, notes, createdBy string) (int64, error) {
	res, err := db.Exec(
		`INSERT INTO timeoff (user_id, user_type, date, type, schedule_type, hours, notes, created_by)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		userID, userType, date, typ, scheduleType, hours, notes, createdBy,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return 0, ErrTimeOffDuplicate
		}
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateTimeOff updates an existing time-off record by ID: its date, type,
// schedule type, hours and notes; its user, user type and creator stay. A new
// date moves the record. It returns ErrTimeOffNotFound when no record has the
// id, and ErrTimeOffDuplicate when the new date or schedule type would
// collide with another record of the same user and user type; nothing is
// written in either case.
func UpdateTimeOff(db *sql.DB, id int, date, typ, scheduleType string, hours float64, notes string) error {
	res, err := db.Exec(
		`UPDATE timeoff SET date = ?, type = ?, schedule_type = ?, hours = ?, notes = ? WHERE id = ?`,
		date, typ, scheduleType, hours, notes, id,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrTimeOffDuplicate
		}
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrTimeOffNotFound
	}
	return nil
}

// DeleteTimeOff hard-deletes a time-off record by ID.
func DeleteTimeOff(db *sql.DB, id int) error {
	_, err := db.Exec(`DELETE FROM timeoff WHERE id = ?`, id)
	return err
}

// ListTimeOff returns time-off records filtered by user and date range.
// Pass empty strings to skip a filter.
func ListTimeOff(db *sql.DB, userID, userType, fromDate, toDate string) ([]models.TimeOff, error) {
	q := `SELECT id, user_id, user_type, date, type, schedule_type, hours, COALESCE(notes,''), COALESCE(created_by,''), COALESCE(created_at,'') FROM timeoff WHERE 1=1`
	var args []any
	if userID != "" {
		q += " AND user_id = ?"
		args = append(args, userID)
	}
	if userType != "" {
		q += " AND user_type = ?"
		args = append(args, userType)
	}
	if fromDate != "" {
		q += " AND date >= ?"
		args = append(args, fromDate)
	}
	if toDate != "" {
		q += " AND date <= ?"
		args = append(args, toDate)
	}
	q += " ORDER BY date DESC, user_id"

	rows, err := db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.TimeOff
	for rows.Next() {
		var t models.TimeOff
		if err := rows.Scan(&t.ID, &t.UserID, &t.UserType, &t.Date, &t.Type, &t.ScheduleType, &t.Hours, &t.Notes, &t.CreatedBy, &t.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, t)
	}
	return result, rows.Err()
}
