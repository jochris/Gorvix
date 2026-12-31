package database

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const (
	StatusStopped = "stopped"
	StatusRunning = "running"
	StatusError   = "error"
)

type Server struct {
	ID              string            `json:"id"`
	UserID          int64             `json:"user_id"`
	OwnerEmail      string            `json:"owner_email"`
	Name            string            `json:"name"`
	Egg             string            `json:"egg"`
	RuntimeMode     string            `json:"runtime_mode"`
	Status          string            `json:"status"`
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

const serverColumns = `servers.id, servers.user_id, COALESCE(users.email, ''),
	servers.name, servers.egg, servers.runtime_mode, servers.status,
	servers.startup_command, servers.env_json, servers.memory_limit_mb,
	servers.cpu_limit_percent, servers.port, servers.workdir, servers.pid,
	servers.created_at, servers.updated_at`

const serverFrom = ` FROM servers LEFT JOIN users ON users.id = servers.user_id`

func (db *DB) CreateServer(s Server) error {
	env, _ := json.Marshal(s.Env)
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := db.sql.Exec(
		`INSERT INTO servers (id, name, egg, runtime_mode, status, startup_command,
			env_json, memory_limit_mb, cpu_limit_percent, port, workdir, pid,
			created_at, updated_at, user_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.ID, s.Name, s.Egg, s.RuntimeMode, s.Status, s.StartupCommand,
		string(env), s.MemoryLimitMB, s.CPULimitPercent, s.Port, s.Workdir, s.PID,
		now, now, s.UserID,
	)
	if err != nil {
		return fmt.Errorf("database: create server: %w", err)
	}
	return nil
}

func (db *DB) ListServers() ([]Server, error) {
	return db.queryServers(`SELECT ` + serverColumns + serverFrom + ` ORDER BY servers.created_at DESC`)
}

func (db *DB) ListServersForUser(user User) ([]Server, error) {
	if user.Role == RoleAdmin {
		return db.ListServers()
	}
	return db.queryServers(
		`SELECT `+serverColumns+serverFrom+`
		 WHERE servers.user_id = ?
		    OR servers.id IN (SELECT server_id FROM subusers WHERE user_id = ?)
		 ORDER BY servers.created_at DESC`,
		user.ID, user.ID)
}

func (db *DB) queryServers(query string, args ...any) ([]Server, error) {
	rows, err := db.sql.Query(query, args...)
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

func (db *DB) GetServer(id string) (Server, error) {
	return scanServer(db.sql.QueryRow(
		`SELECT `+serverColumns+serverFrom+` WHERE servers.id = ?`, id))
}

func (db *DB) DeleteServer(id string) error {
	for _, table := range []string{"schedules", "subusers", "server_databases"} {
		if _, err := db.sql.Exec(`DELETE FROM `+table+` WHERE server_id = ?`, id); err != nil {
			return fmt.Errorf("database: delete server %s: %w", table, err)
		}
	}
	_, err := db.sql.Exec(`DELETE FROM servers WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("database: delete server: %w", err)
	}
	return nil
}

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

func (db *DB) UpdateServerLimits(id string, memoryMB, cpuPercent int) error {
	_, err := db.sql.Exec(
		`UPDATE servers SET memory_limit_mb = ?, cpu_limit_percent = ?, updated_at = ? WHERE id = ?`,
		memoryMB, cpuPercent, time.Now().UTC().Format(time.RFC3339), id,
	)
	if err != nil {
		return fmt.Errorf("database: update server limits: %w", err)
	}
	return nil
}

func (db *DB) UpdateServerSettings(id, name, startupCommand string, memoryMB, cpuPercent int) error {
	_, err := db.sql.Exec(
		`UPDATE servers SET name = ?, startup_command = ?, memory_limit_mb = ?,
			cpu_limit_percent = ?, updated_at = ? WHERE id = ?`,
		name, startupCommand, memoryMB, cpuPercent,
		time.Now().UTC().Format(time.RFC3339), id,
	)
	if err != nil {
		return fmt.Errorf("database: update server settings: %w", err)
	}
	return nil
}

func (db *DB) UpdateServerEgg(id, egg, startupCommand string, env map[string]string) error {
	raw, _ := json.Marshal(env)
	_, err := db.sql.Exec(
		`UPDATE servers SET egg = ?, startup_command = ?, env_json = ?,
			status = ?, pid = 0, updated_at = ? WHERE id = ?`,
		egg, startupCommand, string(raw), StatusStopped,
		time.Now().UTC().Format(time.RFC3339), id,
	)
	if err != nil {
		return fmt.Errorf("database: update server egg: %w", err)
	}
	return nil
}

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
		&s.ID, &s.UserID, &s.OwnerEmail, &s.Name, &s.Egg, &s.RuntimeMode, &s.Status,
		&s.StartupCommand, &envJSON, &s.MemoryLimitMB, &s.CPULimitPercent, &s.Port,
		&s.Workdir, &s.PID, &createdAt, &updatedAt,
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
