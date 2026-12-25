package database

import (
	"fmt"
	"strings"
	"time"
)

// UserWithUsage is a user plus how much of their quota their servers use.
type UserWithUsage struct {
	User
	ServerCount         int `json:"server_count"`
	AllocatedMemoryMB   int `json:"allocated_memory_mb"`
	AllocatedCPUPercent int `json:"allocated_cpu_percent"`
}

// ListUsersWithUsage returns all users, oldest first, with server counts
// and allocated memory/CPU totals.
func (db *DB) ListUsersWithUsage() ([]UserWithUsage, error) {
	rows, err := db.sql.Query(
		`SELECT users.id, users.email, users.password_hash, users.role,
			users.max_servers, users.max_memory_mb, users.max_cpu_percent, users.created_at,
			COUNT(servers.id),
			COALESCE(SUM(servers.memory_limit_mb), 0),
			COALESCE(SUM(servers.cpu_limit_percent), 0)
		FROM users LEFT JOIN servers ON servers.user_id = users.id
		GROUP BY users.id ORDER BY users.id ASC`)
	if err != nil {
		return nil, fmt.Errorf("database: list users: %w", err)
	}
	defer rows.Close()
	users := []UserWithUsage{}
	for rows.Next() {
		var u UserWithUsage
		var createdAt string
		if err := rows.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Role,
			&u.MaxServers, &u.MaxMemoryMB, &u.MaxCPUPercent, &createdAt,
			&u.ServerCount, &u.AllocatedMemoryMB, &u.AllocatedCPUPercent); err != nil {
			return nil, fmt.Errorf("database: scan user usage: %w", err)
		}
		u.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		users = append(users, u)
	}
	return users, rows.Err()
}

// CreateUser inserts a user and returns it with its new id.
// A duplicate email yields ErrEmailTaken.
func (db *DB) CreateUser(u User) (User, error) {
	res, err := db.sql.Exec(
		`INSERT INTO users (email, password_hash, role, max_servers, max_memory_mb, max_cpu_percent, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		NormalizeEmail(u.Email), u.PasswordHash, u.Role,
		u.MaxServers, u.MaxMemoryMB, u.MaxCPUPercent,
		time.Now().UTC().Format(time.RFC3339),
	)
	if err != nil {
		if isUniqueViolation(err) {
			return User{}, ErrEmailTaken
		}
		return User{}, fmt.Errorf("database: create user: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return User{}, fmt.Errorf("database: create user id: %w", err)
	}
	return db.GetUserByID(id)
}

// UpdateUserRoleLimits replaces a user's role and quota limits.
func (db *DB) UpdateUserRoleLimits(id int64, role string, maxServers, maxMemoryMB, maxCPUPercent int) error {
	_, err := db.sql.Exec(
		`UPDATE users SET role = ?, max_servers = ?, max_memory_mb = ?, max_cpu_percent = ? WHERE id = ?`,
		role, maxServers, maxMemoryMB, maxCPUPercent, id)
	if err != nil {
		return fmt.Errorf("database: update user: %w", err)
	}
	return nil
}

// UpdateUserEmail changes a user's email. A duplicate yields ErrEmailTaken.
func (db *DB) UpdateUserEmail(id int64, email string) error {
	_, err := db.sql.Exec(`UPDATE users SET email = ? WHERE id = ?`, NormalizeEmail(email), id)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrEmailTaken
		}
		return fmt.Errorf("database: update user email: %w", err)
	}
	return nil
}

// UpdateUserPasswordHash replaces a user's password hash.
func (db *DB) UpdateUserPasswordHash(id int64, hash string) error {
	_, err := db.sql.Exec(`UPDATE users SET password_hash = ? WHERE id = ?`, hash, id)
	if err != nil {
		return fmt.Errorf("database: update user password: %w", err)
	}
	return nil
}

// DeleteUser removes a user, all of their sessions, their API keys, and
// their subuser grants on other people's servers.
func (db *DB) DeleteUser(id int64) error {
	if err := db.DeleteUserSessions(id, ""); err != nil {
		return err
	}
	if err := db.DeleteUserAPIKeys(id); err != nil {
		return err
	}
	if _, err := db.sql.Exec(`DELETE FROM subusers WHERE user_id = ?`, id); err != nil {
		return fmt.Errorf("database: delete user subusers: %w", err)
	}
	if _, err := db.sql.Exec(`DELETE FROM users WHERE id = ?`, id); err != nil {
		return fmt.Errorf("database: delete user: %w", err)
	}
	return nil
}

// CountAdmins returns how many admin users exist.
func (db *DB) CountAdmins() (int, error) {
	var count int
	err := db.sql.QueryRow(`SELECT COUNT(*) FROM users WHERE role = 'admin'`).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("database: count admins: %w", err)
	}
	return count, nil
}

// OwnerUsage returns a user's server count and allocated memory/CPU,
// optionally excluding one server (for limit edits).
func (db *DB) OwnerUsage(userID int64, excludeServerID string) (count, memoryMB, cpuPercent int, err error) {
	err = db.sql.QueryRow(
		`SELECT COUNT(*), COALESCE(SUM(memory_limit_mb), 0), COALESCE(SUM(cpu_limit_percent), 0)
		 FROM servers WHERE user_id = ? AND id <> ?`, userID, excludeServerID,
	).Scan(&count, &memoryMB, &cpuPercent)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("database: owner usage: %w", err)
	}
	return count, memoryMB, cpuPercent, nil
}

func isUniqueViolation(err error) bool {
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}
