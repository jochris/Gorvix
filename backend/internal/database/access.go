package database

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Subuser is a row of the subusers table: a user granted a set of
// permissions on someone else's server. Email is filled in by a join
// for display and is not a stored column.
type Subuser struct {
	ServerID    string    `json:"-"`
	UserID      int64     `json:"user_id"`
	Email       string    `json:"email"`
	Permissions []string  `json:"permissions"`
	CreatedAt   time.Time `json:"created_at"`
}

const subuserColumns = `subusers.server_id, subusers.user_id,
	COALESCE(users.email, ''), subusers.permissions, subusers.created_at`

const subuserFrom = ` FROM subusers LEFT JOIN users ON users.id = subusers.user_id`

func scanSubuser(row rowScanner) (Subuser, error) {
	var sub Subuser
	var permissionsJSON, createdAt string
	err := row.Scan(&sub.ServerID, &sub.UserID, &sub.Email, &permissionsJSON, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Subuser{}, ErrNotFound
	}
	if err != nil {
		return Subuser{}, fmt.Errorf("database: scan subuser: %w", err)
	}
	sub.Permissions = []string{}
	_ = json.Unmarshal([]byte(permissionsJSON), &sub.Permissions)
	if sub.Permissions == nil {
		sub.Permissions = []string{}
	}
	sub.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	return sub, nil
}

// GetSubuser returns the subuser row for (serverID, userID), or ErrNotFound.
func (db *DB) GetSubuser(serverID string, userID int64) (Subuser, error) {
	return scanSubuser(db.sql.QueryRow(
		`SELECT `+subuserColumns+subuserFrom+
			` WHERE subusers.server_id = ? AND subusers.user_id = ?`,
		serverID, userID))
}

// ListSubusers returns a server's subusers, oldest first.
func (db *DB) ListSubusers(serverID string) ([]Subuser, error) {
	rows, err := db.sql.Query(
		`SELECT `+subuserColumns+subuserFrom+
			` WHERE subusers.server_id = ? ORDER BY subusers.created_at ASC, subusers.user_id ASC`,
		serverID)
	if err != nil {
		return nil, fmt.Errorf("database: list subusers: %w", err)
	}
	defer rows.Close()
	subusers := []Subuser{}
	for rows.Next() {
		sub, err := scanSubuser(rows)
		if err != nil {
			return nil, err
		}
		subusers = append(subusers, sub)
	}
	return subusers, rows.Err()
}

// ErrSubuserExists is returned when a user is already a subuser of a server.
var ErrSubuserExists = errors.New("database: subuser already exists")

// CreateSubuser grants userID the given permissions on serverID.
func (db *DB) CreateSubuser(serverID string, userID int64, permissions []string) (Subuser, error) {
	if permissions == nil {
		permissions = []string{}
	}
	raw, _ := json.Marshal(permissions)
	_, err := db.sql.Exec(
		`INSERT INTO subusers (server_id, user_id, permissions, created_at)
		 VALUES (?, ?, ?, ?)`,
		serverID, userID, string(raw), time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		if isUniqueViolation(err) {
			return Subuser{}, ErrSubuserExists
		}
		return Subuser{}, fmt.Errorf("database: create subuser: %w", err)
	}
	return db.GetSubuser(serverID, userID)
}

// UpdateSubuserPermissions replaces a subuser's permission set.
func (db *DB) UpdateSubuserPermissions(serverID string, userID int64, permissions []string) (Subuser, error) {
	if permissions == nil {
		permissions = []string{}
	}
	raw, _ := json.Marshal(permissions)
	res, err := db.sql.Exec(
		`UPDATE subusers SET permissions = ? WHERE server_id = ? AND user_id = ?`,
		string(raw), serverID, userID)
	if err != nil {
		return Subuser{}, fmt.Errorf("database: update subuser: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Subuser{}, ErrNotFound
	}
	return db.GetSubuser(serverID, userID)
}

// DeleteSubuser removes a subuser grant, or ErrNotFound when there is none.
func (db *DB) DeleteSubuser(serverID string, userID int64) error {
	res, err := db.sql.Exec(
		`DELETE FROM subusers WHERE server_id = ? AND user_id = ?`, serverID, userID)
	if err != nil {
		return fmt.Errorf("database: delete subuser: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ServerDatabase is a row of the server_databases table: one local
// SQLite file belonging to a server. The file itself lives at
// data/databases/<server-id>/<name>.db (managed by the server package).
type ServerDatabase struct {
	ID        int64     `json:"id"`
	ServerID  string    `json:"-"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

func scanServerDatabase(row rowScanner) (ServerDatabase, error) {
	var d ServerDatabase
	var createdAt string
	err := row.Scan(&d.ID, &d.ServerID, &d.Name, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ServerDatabase{}, ErrNotFound
	}
	if err != nil {
		return ServerDatabase{}, fmt.Errorf("database: scan server database: %w", err)
	}
	d.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	return d, nil
}

const serverDatabaseColumns = `id, server_id, name, created_at`

// ListServerDatabases returns a server's databases, oldest first.
func (db *DB) ListServerDatabases(serverID string) ([]ServerDatabase, error) {
	rows, err := db.sql.Query(
		`SELECT `+serverDatabaseColumns+` FROM server_databases
		 WHERE server_id = ? ORDER BY id ASC`, serverID)
	if err != nil {
		return nil, fmt.Errorf("database: list server databases: %w", err)
	}
	defer rows.Close()
	databases := []ServerDatabase{}
	for rows.Next() {
		d, err := scanServerDatabase(rows)
		if err != nil {
			return nil, err
		}
		databases = append(databases, d)
	}
	return databases, rows.Err()
}

// GetServerDatabase returns one database of a server, or ErrNotFound.
func (db *DB) GetServerDatabase(serverID string, id int64) (ServerDatabase, error) {
	return scanServerDatabase(db.sql.QueryRow(
		`SELECT `+serverDatabaseColumns+` FROM server_databases
		 WHERE server_id = ? AND id = ?`, serverID, id))
}

// ErrServerDatabaseExists is returned when a server already has a
// database with the same name.
var ErrServerDatabaseExists = errors.New("database: server database already exists")

// CreateServerDatabase inserts a server database row.
func (db *DB) CreateServerDatabase(serverID, name string) (ServerDatabase, error) {
	res, err := db.sql.Exec(
		`INSERT INTO server_databases (server_id, name, created_at) VALUES (?, ?, ?)`,
		serverID, name, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		if isUniqueViolation(err) {
			return ServerDatabase{}, ErrServerDatabaseExists
		}
		return ServerDatabase{}, fmt.Errorf("database: create server database: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return ServerDatabase{}, fmt.Errorf("database: create server database id: %w", err)
	}
	return db.GetServerDatabase(serverID, id)
}

// DeleteServerDatabase removes a server database row, or ErrNotFound.
func (db *DB) DeleteServerDatabase(serverID string, id int64) error {
	res, err := db.sql.Exec(
		`DELETE FROM server_databases WHERE server_id = ? AND id = ?`, serverID, id)
	if err != nil {
		return fmt.Errorf("database: delete server database: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// CustomEgg is a row of the custom_eggs table: an egg imported by an
// admin. Source records the import format ("gorvix" or "pterodactyl").
type CustomEgg struct {
	Name           string
	Description    string
	Image          string
	StartupCommand string
	Env            map[string]string
	Source         string
	CreatedAt      time.Time
}

func scanCustomEgg(row rowScanner) (CustomEgg, error) {
	var e CustomEgg
	var envJSON, createdAt string
	err := row.Scan(&e.Name, &e.Description, &e.Image, &e.StartupCommand,
		&envJSON, &e.Source, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return CustomEgg{}, ErrNotFound
	}
	if err != nil {
		return CustomEgg{}, fmt.Errorf("database: scan custom egg: %w", err)
	}
	e.Env = map[string]string{}
	_ = json.Unmarshal([]byte(envJSON), &e.Env)
	if e.Env == nil {
		e.Env = map[string]string{}
	}
	e.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	return e, nil
}

const customEggColumns = `name, description, image, startup_command, env_json, source, created_at`

// ListCustomEggs returns all imported eggs, sorted by name.
func (db *DB) ListCustomEggs() ([]CustomEgg, error) {
	rows, err := db.sql.Query(
		`SELECT ` + customEggColumns + ` FROM custom_eggs ORDER BY name ASC`)
	if err != nil {
		return nil, fmt.Errorf("database: list custom eggs: %w", err)
	}
	defer rows.Close()
	eggs := []CustomEgg{}
	for rows.Next() {
		e, err := scanCustomEgg(rows)
		if err != nil {
			return nil, err
		}
		eggs = append(eggs, e)
	}
	return eggs, rows.Err()
}

// GetCustomEgg returns one imported egg by name, or ErrNotFound.
func (db *DB) GetCustomEgg(name string) (CustomEgg, error) {
	return scanCustomEgg(db.sql.QueryRow(
		`SELECT `+customEggColumns+` FROM custom_eggs WHERE name = ?`, name))
}

// ErrCustomEggExists is returned when a custom egg name is taken.
var ErrCustomEggExists = errors.New("database: custom egg already exists")

// CreateCustomEgg stores an imported egg.
func (db *DB) CreateCustomEgg(e CustomEgg) (CustomEgg, error) {
	if e.Env == nil {
		e.Env = map[string]string{}
	}
	env, _ := json.Marshal(e.Env)
	_, err := db.sql.Exec(
		`INSERT INTO custom_eggs (name, description, image, startup_command, env_json, source, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		e.Name, e.Description, e.Image, e.StartupCommand, string(env), e.Source,
		time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		if isUniqueViolation(err) {
			return CustomEgg{}, ErrCustomEggExists
		}
		return CustomEgg{}, fmt.Errorf("database: create custom egg: %w", err)
	}
	return db.GetCustomEgg(e.Name)
}

// DeleteCustomEgg removes an imported egg, or ErrNotFound.
func (db *DB) DeleteCustomEgg(name string) error {
	res, err := db.sql.Exec(`DELETE FROM custom_eggs WHERE name = ?`, name)
	if err != nil {
		return fmt.Errorf("database: delete custom egg: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
