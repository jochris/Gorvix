package database

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Schedule actions.
const (
	ScheduleRestart = "restart"
	ScheduleStart   = "start"
	ScheduleStop    = "stop"
	ScheduleBackup  = "backup"
	ScheduleCommand = "command"
)

// Schedule is a row of the schedules table: one cron job for one server.
// LastRunAt is nil until the schedule first runs; LastStatus is "" before
// that, then "ok" or "error: ...".
type Schedule struct {
	ID         int64      `json:"id"`
	ServerID   string     `json:"server_id"`
	Name       string     `json:"name"`
	Cron       string     `json:"cron"`
	Action     string     `json:"action"`
	Command    string     `json:"command"`
	Enabled    bool       `json:"enabled"`
	LastRunAt  *time.Time `json:"last_run_at"`
	LastStatus string     `json:"last_status"`
	CreatedAt  time.Time  `json:"created_at"`
}

const scheduleColumns = `id, server_id, name, cron, action, command,
	enabled, last_run_at, last_status, created_at`

func scanSchedule(row rowScanner) (Schedule, error) {
	var sch Schedule
	var enabled int
	var lastRunAt sql.NullString
	var createdAt string
	err := row.Scan(&sch.ID, &sch.ServerID, &sch.Name, &sch.Cron, &sch.Action,
		&sch.Command, &enabled, &lastRunAt, &sch.LastStatus, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Schedule{}, ErrNotFound
	}
	if err != nil {
		return Schedule{}, fmt.Errorf("database: scan schedule: %w", err)
	}
	sch.Enabled = enabled != 0
	if lastRunAt.Valid {
		if t, err := time.Parse(time.RFC3339, lastRunAt.String); err == nil {
			sch.LastRunAt = &t
		}
	}
	sch.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	return sch, nil
}

func (db *DB) querySchedules(query string, args ...any) ([]Schedule, error) {
	rows, err := db.sql.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("database: list schedules: %w", err)
	}
	defer rows.Close()
	schedules := []Schedule{}
	for rows.Next() {
		sch, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		schedules = append(schedules, sch)
	}
	return schedules, rows.Err()
}

// ListSchedules returns one server's schedules, oldest first.
func (db *DB) ListSchedules(serverID string) ([]Schedule, error) {
	return db.querySchedules(
		`SELECT `+scheduleColumns+` FROM schedules WHERE server_id = ? ORDER BY id ASC`,
		serverID)
}

// ListEnabledSchedules returns every enabled schedule, for the scheduler.
func (db *DB) ListEnabledSchedules() ([]Schedule, error) {
	return db.querySchedules(
		`SELECT ` + scheduleColumns + ` FROM schedules WHERE enabled <> 0 ORDER BY id ASC`)
}

// GetSchedule returns one schedule of a server, or ErrNotFound. The
// server_id scope means a schedule id from another server never matches.
func (db *DB) GetSchedule(serverID string, id int64) (Schedule, error) {
	return scanSchedule(db.sql.QueryRow(
		`SELECT `+scheduleColumns+` FROM schedules WHERE server_id = ? AND id = ?`,
		serverID, id))
}

// CreateSchedule inserts a schedule and returns it with its new id.
func (db *DB) CreateSchedule(sch Schedule) (Schedule, error) {
	enabled := 0
	if sch.Enabled {
		enabled = 1
	}
	res, err := db.sql.Exec(
		`INSERT INTO schedules (server_id, name, cron, action, command, enabled, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		sch.ServerID, sch.Name, sch.Cron, sch.Action, sch.Command, enabled,
		time.Now().UTC().Format(time.RFC3339),
	)
	if err != nil {
		return Schedule{}, fmt.Errorf("database: create schedule: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Schedule{}, fmt.Errorf("database: create schedule id: %w", err)
	}
	return db.GetSchedule(sch.ServerID, id)
}

// UpdateSchedule replaces a schedule's editable fields.
func (db *DB) UpdateSchedule(sch Schedule) error {
	enabled := 0
	if sch.Enabled {
		enabled = 1
	}
	_, err := db.sql.Exec(
		`UPDATE schedules SET name = ?, cron = ?, action = ?, command = ?, enabled = ?
		 WHERE server_id = ? AND id = ?`,
		sch.Name, sch.Cron, sch.Action, sch.Command, enabled, sch.ServerID, sch.ID)
	if err != nil {
		return fmt.Errorf("database: update schedule: %w", err)
	}
	return nil
}

// DeleteSchedule removes one schedule of a server.
func (db *DB) DeleteSchedule(serverID string, id int64) error {
	_, err := db.sql.Exec(
		`DELETE FROM schedules WHERE server_id = ? AND id = ?`, serverID, id)
	if err != nil {
		return fmt.Errorf("database: delete schedule: %w", err)
	}
	return nil
}

// RecordScheduleRun stamps a schedule's last run time and outcome
// ("ok" or "error: ...").
func (db *DB) RecordScheduleRun(id int64, at time.Time, status string) error {
	_, err := db.sql.Exec(
		`UPDATE schedules SET last_run_at = ?, last_status = ? WHERE id = ?`,
		at.UTC().Format(time.RFC3339), status, id)
	if err != nil {
		return fmt.Errorf("database: record schedule run: %w", err)
	}
	return nil
}
