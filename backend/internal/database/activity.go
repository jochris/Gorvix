package database

import (
	"fmt"
	"time"
)

// ActivityKeep is how many activity rows are retained; older rows are
// pruned on every insert.
const ActivityKeep = 1000

// Activity is one row of the activity table: who did what. Email is a
// snapshot taken at insert time, so history survives account deletion
// (there is deliberately no foreign key on user_id). Detail is a short
// human-readable summary and must never contain passwords or API keys.
type Activity struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Email     string    `json:"email"`
	Action    string    `json:"action"`
	Detail    string    `json:"detail"`
	CreatedAt time.Time `json:"created_at"`
}

// RecordActivity appends one activity row for user and prunes the table
// back to the newest ActivityKeep rows.
func (db *DB) RecordActivity(user User, action, detail string) error {
	_, err := db.sql.Exec(
		`INSERT INTO activity (user_id, email, action, detail, created_at)
		 VALUES (?, ?, ?, ?, ?)`,
		user.ID, user.Email, action, detail,
		time.Now().UTC().Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("database: record activity: %w", err)
	}
	_, err = db.sql.Exec(
		`DELETE FROM activity WHERE id NOT IN
			(SELECT id FROM activity ORDER BY id DESC LIMIT ?)`, ActivityKeep)
	if err != nil {
		return fmt.Errorf("database: prune activity: %w", err)
	}
	return nil
}

// ListActivity returns the newest activity rows, newest first. A
// userID of 0 means every user (the admin view); otherwise only that
// user's rows come back.
func (db *DB) ListActivity(userID int64, limit int) ([]Activity, error) {
	query := `SELECT id, user_id, email, action, detail, created_at
		FROM activity`
	args := []any{}
	if userID != 0 {
		query += ` WHERE user_id = ?`
		args = append(args, userID)
	}
	query += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)

	rows, err := db.sql.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("database: list activity: %w", err)
	}
	defer rows.Close()
	out := []Activity{}
	for rows.Next() {
		var a Activity
		var createdAt string
		if err := rows.Scan(&a.ID, &a.UserID, &a.Email, &a.Action,
			&a.Detail, &createdAt); err != nil {
			return nil, fmt.Errorf("database: scan activity: %w", err)
		}
		a.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("database: list activity: %w", err)
	}
	return out, nil
}
