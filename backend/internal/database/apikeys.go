package database

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// APIKey is a row of the api_keys table. The full key is never stored:
// KeyHash is its SHA256 hash and Prefix its first characters, for display.
// LastUsedAt is nil until the key is first used.
type APIKey struct {
	ID         int64      `json:"id"`
	UserID     int64      `json:"-"`
	Name       string     `json:"name"`
	KeyHash    string     `json:"-"`
	Prefix     string     `json:"prefix"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

const apiKeyColumns = `id, user_id, name, key_hash, prefix, created_at, last_used_at`

func scanAPIKey(row rowScanner) (APIKey, error) {
	var key APIKey
	var createdAt string
	var lastUsedAt sql.NullString
	err := row.Scan(&key.ID, &key.UserID, &key.Name, &key.KeyHash, &key.Prefix,
		&createdAt, &lastUsedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return APIKey{}, ErrNotFound
	}
	if err != nil {
		return APIKey{}, fmt.Errorf("database: scan api key: %w", err)
	}
	key.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	if lastUsedAt.Valid {
		if t, err := time.Parse(time.RFC3339, lastUsedAt.String); err == nil {
			key.LastUsedAt = &t
		}
	}
	return key, nil
}

// ListAPIKeys returns one user's API keys, oldest first.
func (db *DB) ListAPIKeys(userID int64) ([]APIKey, error) {
	rows, err := db.sql.Query(
		`SELECT `+apiKeyColumns+` FROM api_keys WHERE user_id = ? ORDER BY id ASC`, userID)
	if err != nil {
		return nil, fmt.Errorf("database: list api keys: %w", err)
	}
	defer rows.Close()
	keys := []APIKey{}
	for rows.Next() {
		key, err := scanAPIKey(rows)
		if err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

// CreateAPIKey inserts an API key (hash + prefix only) and returns it.
func (db *DB) CreateAPIKey(key APIKey) (APIKey, error) {
	res, err := db.sql.Exec(
		`INSERT INTO api_keys (user_id, name, key_hash, prefix, created_at)
		 VALUES (?, ?, ?, ?, ?)`,
		key.UserID, key.Name, key.KeyHash, key.Prefix,
		time.Now().UTC().Format(time.RFC3339),
	)
	if err != nil {
		return APIKey{}, fmt.Errorf("database: create api key: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return APIKey{}, fmt.Errorf("database: create api key id: %w", err)
	}
	return scanAPIKey(db.sql.QueryRow(
		`SELECT `+apiKeyColumns+` FROM api_keys WHERE id = ?`, id))
}

// GetAPIKeyUser returns the owner of the API key with this hash, or
// ErrNotFound, and stamps last_used_at. A revoked (deleted) key and a
// key whose owner was deleted both answer ErrNotFound.
func (db *DB) GetAPIKeyUser(keyHash string) (User, error) {
	var userID int64
	err := db.sql.QueryRow(
		`SELECT user_id FROM api_keys WHERE key_hash = ?`, keyHash).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("database: get api key: %w", err)
	}
	user, err := db.GetUserByID(userID)
	if err != nil {
		return User{}, err
	}
	_, _ = db.sql.Exec(
		`UPDATE api_keys SET last_used_at = ? WHERE key_hash = ?`,
		time.Now().UTC().Format(time.RFC3339), keyHash)
	return user, nil
}

// DeleteAPIKey removes one of a user's API keys. It reports whether a
// row was deleted, so another user's key id answers "not found".
func (db *DB) DeleteAPIKey(userID, id int64) (bool, error) {
	res, err := db.sql.Exec(
		`DELETE FROM api_keys WHERE user_id = ? AND id = ?`, userID, id)
	if err != nil {
		return false, fmt.Errorf("database: delete api key: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// DeleteUserAPIKeys removes every API key of a user.
func (db *DB) DeleteUserAPIKeys(userID int64) error {
	if _, err := db.sql.Exec(`DELETE FROM api_keys WHERE user_id = ?`, userID); err != nil {
		return fmt.Errorf("database: delete user api keys: %w", err)
	}
	return nil
}
