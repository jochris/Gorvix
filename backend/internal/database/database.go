// Package database provides SQLite storage (pure Go, modernc.org/sqlite).
package database

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/jochris/gorvix/backend/internal/auth"

	_ "modernc.org/sqlite"
)

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("database: not found")

// User is a row of the users table.
type User struct {
	ID           int64     `json:"id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	CreatedAt    time.Time `json:"created_at"`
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

// Migrate creates the users, sessions, and servers tables if needed.
func (db *DB) Migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			email TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			role TEXT NOT NULL DEFAULT 'admin',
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
			updated_at TEXT NOT NULL
		)`,
	}
	for _, stmt := range stmts {
		if _, err := db.sql.Exec(stmt); err != nil {
			return fmt.Errorf("database: migrate: %w", err)
		}
	}
	return nil
}

// SeedAdmin creates the first admin user when the users table is empty.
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
		`INSERT INTO users (email, password_hash, role, created_at) VALUES (?, ?, 'admin', ?)`,
		email, hash, time.Now().UTC().Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("database: seed admin: %w", err)
	}
	return nil
}

// GetUserByEmail returns the user with email, or ErrNotFound.
func (db *DB) GetUserByEmail(email string) (User, error) {
	return db.scanUser(db.sql.QueryRow(
		`SELECT id, email, password_hash, role, created_at FROM users WHERE email = ?`, email))
}

// GetUserByID returns the user with id, or ErrNotFound.
func (db *DB) GetUserByID(id int64) (User, error) {
	return db.scanUser(db.sql.QueryRow(
		`SELECT id, email, password_hash, role, created_at FROM users WHERE id = ?`, id))
}

func (db *DB) scanUser(row *sql.Row) (User, error) {
	var u User
	var createdAt string
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Role, &createdAt)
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
