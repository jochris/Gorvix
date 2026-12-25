package server

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/jochris/gorvix/backend/internal/database"

	"github.com/labstack/echo/v4"

	// SQLite driver for creating per-server database files (the same
	// pure-Go driver the panel database uses).
	_ "modernc.org/sqlite"
)

// maxServerDatabases caps how many local SQLite databases one server
// may have.
const maxServerDatabases = 5

var serverDatabaseNamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// serverDatabaseDir is where one server's database files live:
// data/databases/<server-id>/.
func (s *Server) serverDatabaseDir(serverID string) string {
	return filepath.Join(s.cfg.DataDir, "databases", serverID)
}

func (s *Server) serverDatabasePath(serverID, name string) string {
	return filepath.Join(s.serverDatabaseDir(serverID), name+".db")
}

// serverDatabaseView is the API shape of one per-server database.
// Path is the honest relative location of the local SQLite file.
type serverDatabaseView struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Filename  string    `json:"filename"`
	Path      string    `json:"path"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Server) viewServerDatabase(d database.ServerDatabase) serverDatabaseView {
	var size int64
	if info, err := os.Stat(s.serverDatabasePath(d.ServerID, d.Name)); err == nil {
		size = info.Size()
	}
	return serverDatabaseView{
		ID:        d.ID,
		Name:      d.Name,
		Filename:  d.Name + ".db",
		Path:      "data/databases/" + d.ServerID + "/" + d.Name + ".db",
		Size:      size,
		CreatedAt: d.CreatedAt,
	}
}

func (s *Server) listServerDatabasesHandler(c echo.Context) error {
	srv, _, ok := s.loadServerPerm(c, permDatabase)
	if !ok {
		return nil
	}
	databases, err := s.db.ListServerDatabases(srv.ID)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat database"})
	}
	views := make([]serverDatabaseView, 0, len(databases))
	for _, d := range databases {
		views = append(views, s.viewServerDatabase(d))
	}
	return c.JSON(http.StatusOK, map[string]any{"databases": views})
}

type createServerDatabaseRequest struct {
	Name string `json:"name"`
}

func (s *Server) createServerDatabaseHandler(c echo.Context) error {
	srv, _, ok := s.loadServerPerm(c, permDatabase)
	if !ok {
		return nil
	}
	var req createServerDatabaseRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
	}
	if !serverDatabaseNamePattern.MatchString(req.Name) {
		return c.JSON(http.StatusBadRequest, map[string]string{
			"error": "nama database tidak valid (huruf, angka, -, _, maksimal 64 karakter)",
		})
	}

	// Serialize create/delete so the limit and duplicate checks
	// cannot race the file creation.
	s.databaseMu.Lock()
	defer s.databaseMu.Unlock()

	existing, err := s.db.ListServerDatabases(srv.ID)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat database"})
	}
	for _, d := range existing {
		if d.Name == req.Name {
			return c.JSON(http.StatusConflict,
				map[string]string{"error": "database dengan nama itu sudah ada"})
		}
	}
	if len(existing) >= maxServerDatabases {
		return c.JSON(http.StatusConflict, map[string]string{
			"error": fmt.Sprintf("maksimal %d database per server", maxServerDatabases),
		})
	}
	path := s.serverDatabasePath(srv.ID, req.Name)
	if _, err := os.Stat(path); err == nil {
		// A file without a row: never overwrite unknown data.
		return c.JSON(http.StatusConflict,
			map[string]string{"error": "file database dengan nama itu sudah ada"})
	}
	if err := os.MkdirAll(s.serverDatabaseDir(srv.ID), 0o755); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal membuat folder database"})
	}
	if err := createSQLiteFile(path); err != nil {
		_ = os.Remove(path)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal membuat file database"})
	}
	created, err := s.db.CreateServerDatabase(srv.ID, req.Name)
	if err != nil {
		_ = os.Remove(path)
		if errors.Is(err, database.ErrServerDatabaseExists) {
			return c.JSON(http.StatusConflict,
				map[string]string{"error": "database dengan nama itu sudah ada"})
		}
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal menyimpan database"})
	}
	return c.JSON(http.StatusCreated, map[string]any{"database": s.viewServerDatabase(created)})
}

// createSQLiteFile creates a valid, empty SQLite database at path.
func createSQLiteFile(path string) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	// Writing the header page (user_version) materializes a real
	// SQLite file instead of a zero-byte placeholder.
	if _, err := db.Exec(`PRAGMA user_version = 1`); err != nil {
		return err
	}
	return db.Close()
}

// loadServerDatabase resolves :dbId within an already
// permission-checked server, writing the error response itself.
func (s *Server) loadServerDatabase(c echo.Context, srv database.Server) (database.ServerDatabase, bool) {
	id, err := strconv.ParseInt(c.Param("dbId"), 10, 64)
	if err != nil || id <= 0 {
		_ = c.JSON(http.StatusNotFound, map[string]string{"error": "database tidak ditemukan"})
		return database.ServerDatabase{}, false
	}
	d, err := s.db.GetServerDatabase(srv.ID, id)
	if errors.Is(err, database.ErrNotFound) {
		_ = c.JSON(http.StatusNotFound, map[string]string{"error": "database tidak ditemukan"})
		return database.ServerDatabase{}, false
	}
	if err != nil {
		_ = c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat database"})
		return database.ServerDatabase{}, false
	}
	return d, true
}

func (s *Server) downloadServerDatabaseHandler(c echo.Context) error {
	srv, _, ok := s.loadServerPerm(c, permDatabase)
	if !ok {
		return nil
	}
	d, ok := s.loadServerDatabase(c, srv)
	if !ok {
		return nil
	}
	path := s.serverDatabasePath(srv.ID, d.Name)
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "file database tidak ditemukan"})
	}
	c.Response().Header().Set(echo.HeaderContentType, "application/vnd.sqlite3")
	return c.Attachment(path, d.Name+".db")
}

func (s *Server) deleteServerDatabaseHandler(c echo.Context) error {
	srv, _, ok := s.loadServerPerm(c, permDatabase)
	if !ok {
		return nil
	}
	d, ok := s.loadServerDatabase(c, srv)
	if !ok {
		return nil
	}
	s.databaseMu.Lock()
	defer s.databaseMu.Unlock()
	if err := s.db.DeleteServerDatabase(srv.ID, d.ID); errors.Is(err, database.ErrNotFound) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "database tidak ditemukan"})
	} else if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal menghapus database"})
	}
	_ = os.Remove(s.serverDatabasePath(srv.ID, d.Name))
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}
