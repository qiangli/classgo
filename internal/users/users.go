// Package users is the local credential store. It replaces the embedded
// Memos user table and is designed to be self-contained — it owns its own
// schema (created in internal/database/migrate.go), uses only database/sql
// + golang.org/x/crypto/bcrypt, and exposes a tight three-function API.
//
// If this is ever promoted to its own module, only the import path on the
// four call sites in internal/handlers/ changes.
package users

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// User is the persisted credential record. Username is the primary key
// (lowercased entity_id, matching the convention from the old Memos store).
type User struct {
	Username     string
	PasswordHash string
	Nickname     string
	Email        string
}

// ErrNotFound is returned when a username has no matching row.
var ErrNotFound = errors.New("users: not found")

// Get loads a user by username. Returns ErrNotFound (not nil, nil) when the
// username has no row — callers that want the "no user" branch should compare
// errors.Is(err, ErrNotFound).
func Get(db *sql.DB, username string) (*User, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	if username == "" {
		return nil, ErrNotFound
	}
	row := db.QueryRow(
		`SELECT username, password_hash, COALESCE(nickname,''), COALESCE(email,'')
		   FROM users WHERE username = ?`,
		username,
	)
	var u User
	err := row.Scan(&u.Username, &u.PasswordHash, &u.Nickname, &u.Email)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// Ensure returns the existing user for `username`, or creates a new row with
// the supplied nickname/email/password if no row exists. Idempotent: a second
// call with the same username (any password) returns the *original* row
// unchanged. Use ResetPassword to overwrite the password.
func Ensure(db *sql.DB, username, nickname, email, password string) (*User, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	if username == "" {
		return nil, errors.New("users: username is required")
	}
	if existing, err := Get(db, username); err == nil {
		return existing, nil
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("users: hash password: %w", err)
	}
	_, err = db.Exec(
		`INSERT INTO users (username, password_hash, nickname, email)
		 VALUES (?, ?, ?, ?)`,
		username, string(hash), nickname, email,
	)
	if err != nil {
		return nil, fmt.Errorf("users: insert: %w", err)
	}
	return &User{Username: username, PasswordHash: string(hash), Nickname: nickname, Email: email}, nil
}

// SetInitialPassword gives `username` its first password: it creates the
// row, or sets the password of an existing row that has none. It never
// changes a row that already has a password; the condition is part of the
// write itself, so two concurrent calls cannot both succeed. It reports
// whether the password was set.
func SetInitialPassword(db *sql.DB, username, nickname, email, password string) (bool, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	if username == "" {
		return false, errors.New("users: username is required")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return false, fmt.Errorf("users: hash password: %w", err)
	}
	res, err := db.Exec(
		`INSERT INTO users (username, password_hash, nickname, email)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(username) DO UPDATE SET
		   password_hash = excluded.password_hash,
		   nickname = CASE WHEN users.nickname = '' THEN excluded.nickname ELSE users.nickname END,
		   email = CASE WHEN users.email = '' THEN excluded.email ELSE users.email END,
		   updated_at = datetime('now','localtime')
		 WHERE users.password_hash = ''`,
		username, string(hash), nickname, email,
	)
	if err != nil {
		return false, fmt.Errorf("users: set initial password: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// ResetPassword overwrites the password hash for an existing user. Returns
// ErrNotFound if the username has no row.
func ResetPassword(db *sql.DB, username, newPassword string) error {
	username = strings.ToLower(strings.TrimSpace(username))
	if username == "" {
		return ErrNotFound
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("users: hash password: %w", err)
	}
	res, err := db.Exec(
		`UPDATE users SET password_hash = ?, updated_at = datetime('now','localtime') WHERE username = ?`,
		string(hash), username,
	)
	if err != nil {
		return fmt.Errorf("users: update: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// VerifyPassword returns nil when `password` matches the stored hash.
// A non-nil result (typically bcrypt.ErrMismatchedHashAndPassword) means
// authentication should be rejected. Wraps bcrypt.CompareHashAndPassword
// so call sites don't need to import bcrypt.
func VerifyPassword(u *User, password string) error {
	if u == nil {
		return ErrNotFound
	}
	return bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password))
}
