package database

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Server status values.
const (
	StatusStopped = "stopped"
	StatusRunning = "running"
	StatusError   = "error"
)

// Server is a row of the servers table.
type Server struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Egg             string            `json:"egg"`
	RuntimeMode     string            `json:"runtime_mode"` // "docker" or "process"
	Status          string            `json:"status"`       // stopped, running, error
	StartupCommand  string            `json:"startup_command"`
	Env             map[string]string `json:"env"`
	MemoryLimitMB   int               `json:"memory_limit_mb"`
	CPULimitPercent int               `json:"cpu_limit_percent"`
	Port            int               `json:"port"`
	Workdir         string            `json:"workdir"`
	PID             int               `json:"pid"`
	CreatedAt       time.Time         `json:"created_at"`
	UpdatedAt       time.Time         `json:"updated_at"`
}

const serverColumns = `id, name, egg, runtime_mode, status, startup_command,
	env_json, memory_limit_mb, cpu_limit_percent, port, workdir, pid,
	created_at, updated_at`

// CreateServer inserts a server row.
func (db *DB) CreateServer(s Server) error {
	env, _ := json.Marshal(s.Env)
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := db.sql.Exec(
		`INSERT INTO servers (`+serverColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.ID, s.Name, s.Egg, s.RuntimeMode, s.Status, s.StartupCommand,
		string(env), s.MemoryLimitMB, s.CPULimitPercent, s.Port, s.Workdir, s.PID,
		now, now,
	)
	if err != nil {
		return fmt.Errorf("database: create server: %w", err)
	}
	return nil
}

// ListServers returns all servers, newest first.
func (db *DB) ListServers() ([]Server, error) {
	rows, err := db.sql.Query(`SELECT ` + serverColumns + ` FROM servers ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("database: list servers: %w", err)
	}
	defer rows.Close()
	servers := []Server{}
	for rows.Next() {
		s, err := scanServer(rows)
		if err != nil {
			return nil, err
		}
		servers = append(servers, s)
	}
	return servers, rows.Err()
}

// GetServer returns one server by id, or ErrNotFound.
func (db *DB) GetServer(id string) (Server, error) {
	return scanServer(db.sql.QueryRow(`SELECT `+serverColumns+` FROM servers WHERE id = ?`, id))
}

// DeleteServer removes a server row.
func (db *DB) DeleteServer(id string) error {
	_, err := db.sql.Exec(`DELETE FROM servers WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("database: delete server: %w", err)
	}
	return nil
}

// SetServerState updates status and pid.
func (db *DB) SetServerState(id, status string, pid int) error {
	_, err := db.sql.Exec(
		`UPDATE servers SET status = ?, pid = ?, updated_at = ? WHERE id = ?`,
		status, pid, time.Now().UTC().Format(time.RFC3339), id,
	)
	if err != nil {
		return fmt.Errorf("database: set server state: %w", err)
	}
	return nil
}

// PortInUse reports whether another server already uses port.
func (db *DB) PortInUse(port int) (bool, error) {
	var count int
	err := db.sql.QueryRow(`SELECT COUNT(*) FROM servers WHERE port = ?`, port).Scan(&count)
	return count > 0, err
}

type rowScanner interface{ Scan(dest ...any) error }

func scanServer(row rowScanner) (Server, error) {
	var s Server
	var envJSON, createdAt, updatedAt string
	err := row.Scan(
		&s.ID, &s.Name, &s.Egg, &s.RuntimeMode, &s.Status, &s.StartupCommand,
		&envJSON, &s.MemoryLimitMB, &s.CPULimitPercent, &s.Port, &s.Workdir, &s.PID,
		&createdAt, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Server{}, ErrNotFound
	}
	if err != nil {
		return Server{}, fmt.Errorf("database: scan server: %w", err)
	}
	s.Env = map[string]string{}
	_ = json.Unmarshal([]byte(envJSON), &s.Env)
	s.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	s.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
	return s, nil
}
