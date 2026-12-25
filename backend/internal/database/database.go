// Package database provides SQLite storage (pure Go, modernc.org/sqlite).
package database

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jochris/gorvix/backend/internal/auth"

	_ "modernc.org/sqlite"
)

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("database: not found")

// ErrEmailTaken is returned when an email already belongs to another user.
var ErrEmailTaken = errors.New("database: email taken")

// Role values.
const (
	RoleAdmin = "admin"
	RoleUser  = "user"
)

// User is a row of the users table. A limit of 0 means "unlimited" for
// admins and "no allocation allowed" for regular users.
type User struct {
	ID            int64     `json:"id"`
	Email         string    `json:"email"`
	PasswordHash  string    `json:"-"`
	Role          string    `json:"role"`
	MaxServers    int       `json:"max_servers"`
	MaxMemoryMB   int       `json:"max_memory_mb"`
	MaxCPUPercent int       `json:"max_cpu_percent"`
	CreatedAt     time.Time `json:"created_at"`
}

const userColumns = `id, email, password_hash, role,
	max_servers, max_memory_mb, max_cpu_percent, created_at`

// NormalizeEmail lowercases and trims an email for storage and lookup.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// DB wraps the SQLite connection.
type DB struct {
	sql *sql.DB
}

// Open opens (creating if needed) the SQLite database at path and migrates it.
func Open(path string) (*DB, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("database: create dir: %w", err)
		}
	}
	dsn := path + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	sqldb, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("database: open: %w", err)
	}
	// SQLite allows one writer at a time; a single connection avoids locking.
	sqldb.SetMaxOpenConns(1)
	if err := sqldb.Ping(); err != nil {
		sqldb.Close()
		return nil, fmt.Errorf("database: ping: %w", err)
	}
	db := &DB{sql: sqldb}
	if err := db.Migrate(); err != nil {
		sqldb.Close()
		return nil, err
	}
	return db, nil
}

// Close closes the database.
func (db *DB) Close() error { return db.sql.Close() }

// Migrate creates the users, sessions, servers, schedules, api_keys,
// subusers, server_databases, custom_eggs, and activity tables if needed, adds columns introduced by later stages to older
// databases, and assigns ownerless legacy servers to the first admin
// (or the first user).
func (db *DB) Migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			email TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			role TEXT NOT NULL DEFAULT 'user',
			max_servers INTEGER NOT NULL DEFAULT 0,
			max_memory_mb INTEGER NOT NULL DEFAULT 0,
			max_cpu_percent INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS sessions (
			token_hash TEXT PRIMARY KEY,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			expires_at TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS servers (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			egg TEXT NOT NULL,
			runtime_mode TEXT NOT NULL DEFAULT 'process',
			status TEXT NOT NULL DEFAULT 'stopped',
			startup_command TEXT NOT NULL,
			env_json TEXT NOT NULL DEFAULT '{}',
			memory_limit_mb INTEGER NOT NULL DEFAULT 512,
			cpu_limit_percent INTEGER NOT NULL DEFAULT 100,
			port INTEGER NOT NULL DEFAULT 0,
			workdir TEXT NOT NULL,
			pid INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			user_id INTEGER NOT NULL DEFAULT 0
		)`,
		// Tahap 6: per-server cron schedules. Deleting a server deletes
		// its schedules with it.
		`CREATE TABLE IF NOT EXISTS schedules (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			server_id TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
			name TEXT NOT NULL,
			cron TEXT NOT NULL,
			action TEXT NOT NULL,
			command TEXT NOT NULL DEFAULT '',
			enabled INTEGER NOT NULL DEFAULT 1,
			last_run_at TEXT,
			last_status TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		// Tahap 7: subusers — users granted permissions on someone
		// else's server. Deleting the server or the user removes the
		// grant with it.
		`CREATE TABLE IF NOT EXISTS subusers (
			server_id TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			permissions TEXT NOT NULL DEFAULT '[]',
			created_at TEXT NOT NULL,
			PRIMARY KEY (server_id, user_id)
		)`,
		// Tahap 7: per-server local SQLite databases (the files live
		// under data/databases/<server-id>/). Deleting a server
		// deletes its database rows with it.
		`CREATE TABLE IF NOT EXISTS server_databases (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			server_id TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
			name TEXT NOT NULL,
			created_at TEXT NOT NULL,
			UNIQUE (server_id, name)
		)`,
		// Tahap 7: eggs imported by an admin (Gorvix or Pterodactyl
		// format; source records which one).
		`CREATE TABLE IF NOT EXISTS custom_eggs (
			name TEXT PRIMARY KEY,
			description TEXT NOT NULL DEFAULT '',
			image TEXT NOT NULL DEFAULT '',
			startup_command TEXT NOT NULL,
			env_json TEXT NOT NULL DEFAULT '{}',
			source TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		// Tahap 6: API keys. Only the SHA256 hash is stored; prefix is
		// the first characters of the key, kept for display. Deleting a
		// user deletes their keys with it.
		`CREATE TABLE IF NOT EXISTS api_keys (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			name TEXT NOT NULL,
			key_hash TEXT NOT NULL UNIQUE,
			prefix TEXT NOT NULL,
			created_at TEXT NOT NULL,
			last_used_at TEXT
		)`,
		// Tahap 8: activity log. Email is a snapshot and there is no
		// foreign key, so history survives account deletion. Pruned
		// to the newest 1000 rows on insert (see activity.go).
		`CREATE TABLE IF NOT EXISTS activity (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL DEFAULT 0,
			email TEXT NOT NULL DEFAULT '',
			action TEXT NOT NULL,
			detail TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_activity_user
			ON activity (user_id, id DESC)`,
	}
	for _, stmt := range stmts {
		if _, err := db.sql.Exec(stmt); err != nil {
			return fmt.Errorf("database: migrate: %w", err)
		}
	}
	// Columns added in tahap 5; older databases get them in place.
	additions := []struct{ table, column, definition string }{
		{"users", "max_servers", "INTEGER NOT NULL DEFAULT 0"},
		{"users", "max_memory_mb", "INTEGER NOT NULL DEFAULT 0"},
		{"users", "max_cpu_percent", "INTEGER NOT NULL DEFAULT 0"},
		{"servers", "user_id", "INTEGER NOT NULL DEFAULT 0"},
	}
	for _, add := range additions {
		if err := db.ensureColumn(add.table, add.column, add.definition); err != nil {
			return err
		}
	}
	return db.assignOrphanServers()
}

// ensureColumn adds column to table when PRAGMA table_info shows it missing.
// Table, column, and definition are internal constants, never user input.
func (db *DB) ensureColumn(table, column, definition string) error {
	rows, err := db.sql.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return fmt.Errorf("database: table_info %s: %w", table, err)
	}
	found := false
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			rows.Close()
			return fmt.Errorf("database: table_info %s: %w", table, err)
		}
		if name == column {
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("database: table_info %s: %w", table, err)
	}
	rows.Close()
	if found {
		return nil
	}
	if _, err := db.sql.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + column + ` ` + definition); err != nil {
		return fmt.Errorf("database: add column %s.%s: %w", table, column, err)
	}
	return nil
}

// assignOrphanServers gives servers without a valid owner to the first
// admin (smallest id), falling back to the first user. With no users at
// all the owner stays 0 until SeedAdmin runs.
func (db *DB) assignOrphanServers() error {
	_, err := db.sql.Exec(`UPDATE servers SET user_id = COALESCE(
			(SELECT id FROM users WHERE role = 'admin' ORDER BY id ASC LIMIT 1),
			(SELECT id FROM users ORDER BY id ASC LIMIT 1),
			0)
		WHERE user_id = 0 OR user_id NOT IN (SELECT id FROM users)`)
	if err != nil {
		return fmt.Errorf("database: assign orphan servers: %w", err)
	}
	return nil
}

// SeedAdmin creates the first admin user when the users table is empty.
// The seeded admin has limits of 0, meaning unlimited.
func (db *DB) SeedAdmin(email, password string) error {
	var count int
	if err := db.sql.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return fmt.Errorf("database: count users: %w", err)
	}
	if count > 0 {
		return nil
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return fmt.Errorf("database: hash admin password: %w", err)
	}
	_, err = db.sql.Exec(
		`INSERT INTO users (email, password_hash, role, max_servers, max_memory_mb, max_cpu_percent, created_at)
		 VALUES (?, ?, 'admin', 0, 0, 0, ?)`,
		NormalizeEmail(email), hash, time.Now().UTC().Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("database: seed admin: %w", err)
	}
	// Legacy servers in a database that had no users now belong to the admin.
	return db.assignOrphanServers()
}

// GetUserByEmail returns the user with email (case-insensitive), or ErrNotFound.
func (db *DB) GetUserByEmail(email string) (User, error) {
	return scanUser(db.sql.QueryRow(
		`SELECT `+userColumns+` FROM users WHERE lower(email) = ?`, NormalizeEmail(email)))
}

// GetUserByID returns the user with id, or ErrNotFound.
func (db *DB) GetUserByID(id int64) (User, error) {
	return scanUser(db.sql.QueryRow(
		`SELECT `+userColumns+` FROM users WHERE id = ?`, id))
}

func scanUser(row rowScanner) (User, error) {
	var u User
	var createdAt string
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Role,
		&u.MaxServers, &u.MaxMemoryMB, &u.MaxCPUPercent, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("database: scan user: %w", err)
	}
	u.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	return u, nil
}

// CreateSession stores a session for userID, keyed by the token's SHA256 hash.
func (db *DB) CreateSession(tokenHash string, userID int64, expiresAt time.Time) error {
	_, err := db.sql.Exec(
		`INSERT INTO sessions (token_hash, user_id, expires_at, created_at) VALUES (?, ?, ?, ?)`,
		tokenHash, userID,
		expiresAt.UTC().Format(time.RFC3339),
		time.Now().UTC().Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("database: create session: %w", err)
	}
	return nil
}

// GetSessionUser returns the user owning the session token hash.
// Expired sessions are deleted and reported as ErrNotFound.
func (db *DB) GetSessionUser(tokenHash string) (User, error) {
	var userID int64
	var expiresAt string
	err := db.sql.QueryRow(
		`SELECT user_id, expires_at FROM sessions WHERE token_hash = ?`, tokenHash,
	).Scan(&userID, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("database: get session: %w", err)
	}
	if exp, err := time.Parse(time.RFC3339, expiresAt); err != nil || time.Now().UTC().After(exp) {
		_ = db.DeleteSession(tokenHash)
		return User{}, ErrNotFound
	}
	return db.GetUserByID(userID)
}

// DeleteSession removes a session by token hash.
func (db *DB) DeleteSession(tokenHash string) error {
	_, err := db.sql.Exec(`DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	if err != nil {
		return fmt.Errorf("database: delete session: %w", err)
	}
	return nil
}

// DeleteUserSessions removes every session of a user except exceptTokenHash
// (pass "" to remove all of them).
func (db *DB) DeleteUserSessions(userID int64, exceptTokenHash string) error {
	_, err := db.sql.Exec(
		`DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, userID, exceptTokenHash)
	if err != nil {
		return fmt.Errorf("database: delete user sessions: %w", err)
	}
	return nil
}
