package server

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jochris/gorvix/backend/internal/database"

	"github.com/labstack/echo/v4"
)

// Subuser permission strings (tahap 7). Owners and admins implicitly
// hold every permission; a subuser holds exactly the ones granted.
const (
	permConsoleView    = "console.view"
	permConsoleCommand = "console.command"
	permPowerStart     = "power.start"
	permPowerStop      = "power.stop"
	permPowerRestart   = "power.restart"
	permFilesRead      = "files.read"
	permFilesWrite     = "files.write"
	permBackup         = "backup"
	permSchedule       = "schedule"
	permDatabase       = "database"
)

// allPermissions is every valid permission, in display order.
var allPermissions = []string{
	permConsoleView, permConsoleCommand,
	permPowerStart, permPowerStop, permPowerRestart,
	permFilesRead, permFilesWrite,
	permBackup, permSchedule, permDatabase,
}

// access roles reported in serverView.access_role.
const (
	accessAdmin   = "admin"
	accessOwner   = "owner"
	accessSubuser = "subuser"
)

// serverAccess is one caller's relationship to one server.
type serverAccess struct {
	Role        string
	Permissions []string
}

func (a serverAccess) has(perm string) bool {
	for _, p := range a.Permissions {
		if p == perm {
			return true
		}
	}
	return false
}

// canManage reports whether the caller may do owner-only things
// (edit limits, delete the server, manage subusers).
func (a serverAccess) canManage() bool {
	return a.Role == accessAdmin || a.Role == accessOwner
}

// accessFor resolves user's relationship to srv: admin and owner get
// every permission, a subuser gets their granted set, and anyone else
// gets ok=false (callers answer 404, so existence never leaks).
func (s *Server) accessFor(user database.User, srv database.Server) (serverAccess, bool, error) {
	if isAdmin(user) {
		return serverAccess{Role: accessAdmin, Permissions: append([]string{}, allPermissions...)}, true, nil
	}
	if srv.UserID == user.ID {
		return serverAccess{Role: accessOwner, Permissions: append([]string{}, allPermissions...)}, true, nil
	}
	sub, err := s.db.GetSubuser(srv.ID, user.ID)
	if errors.Is(err, database.ErrNotFound) {
		return serverAccess{}, false, nil
	}
	if err != nil {
		return serverAccess{}, false, err
	}
	perms, _ := normalizePermissions(sub.Permissions)
	return serverAccess{Role: accessSubuser, Permissions: perms}, true, nil
}

// normalizePermissions validates a permission list, drops duplicates,
// and returns it in allPermissions order. The error names the first
// invalid entry.
func normalizePermissions(perms []string) ([]string, error) {
	seen := map[string]bool{}
	for _, p := range perms {
		p = strings.TrimSpace(p)
		valid := false
		for _, known := range allPermissions {
			if p == known {
				valid = true
				break
			}
		}
		if !valid {
			return nil, fmt.Errorf("permission tidak dikenal: %q (yang valid: %s)",
				p, strings.Join(allPermissions, ", "))
		}
		seen[p] = true
	}
	out := []string{}
	for _, known := range allPermissions {
		if seen[known] {
			out = append(out, known)
		}
	}
	return out, nil
}

func serverNotFound(c echo.Context) error {
	return c.JSON(http.StatusNotFound, map[string]string{"error": "server tidak ditemukan"})
}

// loadServerAccess loads the server named by :id and the caller's
// access to it. A missing server and a caller with no relationship to
// it both answer the same 404. On failure it writes the response
// itself and returns ok=false.
func (s *Server) loadServerAccess(c echo.Context) (database.Server, serverAccess, bool) {
	srv, err := s.db.GetServer(c.Param("id"))
	if errors.Is(err, database.ErrNotFound) {
		_ = serverNotFound(c)
		return database.Server{}, serverAccess{}, false
	}
	if err != nil {
		_ = c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat server"})
		return database.Server{}, serverAccess{}, false
	}
	access, ok, err := s.accessFor(currentUser(c), srv)
	if err != nil {
		_ = c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat akses server"})
		return database.Server{}, serverAccess{}, false
	}
	if !ok {
		_ = serverNotFound(c)
		return database.Server{}, serverAccess{}, false
	}
	return srv, access, true
}

// loadServer loads the server named by :id for any caller with access
// to it (admin, owner, or subuser with any permission set).
func (s *Server) loadServer(c echo.Context) (database.Server, bool) {
	srv, _, ok := s.loadServerAccess(c)
	return srv, ok
}

// loadServerPerm is loadServer plus a permission check: a subuser
// without perm gets a 403 (they already know the server exists),
// a stranger still gets the hiding 404.
func (s *Server) loadServerPerm(c echo.Context, perm string) (database.Server, serverAccess, bool) {
	srv, access, ok := s.loadServerAccess(c)
	if !ok {
		return database.Server{}, serverAccess{}, false
	}
	if !access.has(perm) {
		_ = c.JSON(http.StatusForbidden, map[string]string{
			"error": fmt.Sprintf("kamu tidak punya izin %s untuk server ini", perm),
		})
		return database.Server{}, serverAccess{}, false
	}
	return srv, access, true
}

// loadServerManage is loadServer for owner-only actions (edit limits,
// delete server, manage subusers): a subuser gets 403, a stranger 404.
func (s *Server) loadServerManage(c echo.Context) (database.Server, serverAccess, bool) {
	srv, access, ok := s.loadServerAccess(c)
	if !ok {
		return database.Server{}, serverAccess{}, false
	}
	if !access.canManage() {
		_ = c.JSON(http.StatusForbidden, map[string]string{
			"error": "hanya owner atau admin yang bisa melakukan ini",
		})
		return database.Server{}, serverAccess{}, false
	}
	return srv, access, true
}

// --- Subuser API ---

type subuserView struct {
	UserID      int64     `json:"user_id"`
	Email       string    `json:"email"`
	Permissions []string  `json:"permissions"`
	CreatedAt   time.Time `json:"created_at"`
}

func viewSubuser(sub database.Subuser) subuserView {
	perms, _ := normalizePermissions(sub.Permissions)
	return subuserView{
		UserID:      sub.UserID,
		Email:       sub.Email,
		Permissions: perms,
		CreatedAt:   sub.CreatedAt,
	}
}

// listSubusersHandler: owner/admin see every subuser, a subuser sees
// only their own row. my_permissions and can_manage describe the caller.
func (s *Server) listSubusersHandler(c echo.Context) error {
	srv, access, ok := s.loadServerAccess(c)
	if !ok {
		return nil
	}
	views := []subuserView{}
	if access.canManage() {
		subusers, err := s.db.ListSubusers(srv.ID)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat subuser"})
		}
		for _, sub := range subusers {
			views = append(views, viewSubuser(sub))
		}
	} else if sub, err := s.db.GetSubuser(srv.ID, currentUser(c).ID); err == nil {
		views = append(views, viewSubuser(sub))
	}
	return c.JSON(http.StatusOK, map[string]any{
		"subusers":       views,
		"my_permissions": access.Permissions,
		"can_manage":     access.canManage(),
	})
}

type createSubuserRequest struct {
	Email       string   `json:"email"`
	Permissions []string `json:"permissions"`
}

func (s *Server) createSubuserHandler(c echo.Context) error {
	srv, _, ok := s.loadServerManage(c)
	if !ok {
		return nil
	}
	var req createSubuserRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
	}
	perms, err := normalizePermissions(req.Permissions)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
	email := normalizeEmail(req.Email)
	if email == "" {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "email wajib diisi"})
	}
	target, err := s.db.GetUserByEmail(email)
	if errors.Is(err, database.ErrNotFound) {
		return c.JSON(http.StatusBadRequest,
			map[string]string{"error": "user dengan email itu belum terdaftar"})
	}
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat user"})
	}
	if target.ID == srv.UserID {
		return c.JSON(http.StatusBadRequest,
			map[string]string{"error": "owner server tidak bisa jadi subuser"})
	}
	sub, err := s.db.CreateSubuser(srv.ID, target.ID, perms)
	if errors.Is(err, database.ErrSubuserExists) {
		return c.JSON(http.StatusConflict,
			map[string]string{"error": "user itu sudah jadi subuser server ini"})
	}
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal menambah subuser"})
	}
	s.logActivity(currentUser(c), actSubuserAdd,
		fmt.Sprintf("%s ditambah jadi subuser server %q", target.Email, srv.Name))
	return c.JSON(http.StatusCreated, map[string]any{"subuser": viewSubuser(sub)})
}

type patchSubuserRequest struct {
	Permissions *[]string `json:"permissions"`
}

func (s *Server) patchSubuserHandler(c echo.Context) error {
	srv, _, ok := s.loadServerManage(c)
	if !ok {
		return nil
	}
	userID, err := strconv.ParseInt(c.Param("userId"), 10, 64)
	if err != nil || userID <= 0 {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "subuser tidak ditemukan"})
	}
	var req patchSubuserRequest
	if err := c.Bind(&req); err != nil || req.Permissions == nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "permissions wajib diisi"})
	}
	perms, err := normalizePermissions(*req.Permissions)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
	sub, err := s.db.UpdateSubuserPermissions(srv.ID, userID, perms)
	if errors.Is(err, database.ErrNotFound) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "subuser tidak ditemukan"})
	}
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memperbarui subuser"})
	}
	return c.JSON(http.StatusOK, map[string]any{"subuser": viewSubuser(sub)})
}

func (s *Server) deleteSubuserHandler(c echo.Context) error {
	srv, _, ok := s.loadServerManage(c)
	if !ok {
		return nil
	}
	userID, err := strconv.ParseInt(c.Param("userId"), 10, 64)
	if err != nil || userID <= 0 {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "subuser tidak ditemukan"})
	}
	// Snapshot the email for the activity detail before the row goes.
	removedEmail := ""
	if sub, err := s.db.GetSubuser(srv.ID, userID); err == nil {
		removedEmail = sub.Email
	}
	if err := s.db.DeleteSubuser(srv.ID, userID); errors.Is(err, database.ErrNotFound) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "subuser tidak ditemukan"})
	} else if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal menghapus subuser"})
	}
	s.logActivity(currentUser(c), actSubuserRemove,
		fmt.Sprintf("%s dihapus dari subuser server %q", removedEmail, srv.Name))
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}
