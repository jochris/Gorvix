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

var allPermissions = []string{
	permConsoleView, permConsoleCommand,
	permPowerStart, permPowerStop, permPowerRestart,
	permFilesRead, permFilesWrite,
	permBackup, permSchedule, permDatabase,
}

const (
	accessAdmin   = "admin"
	accessOwner   = "owner"
	accessSubuser = "subuser"
)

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

func (a serverAccess) canManage() bool {
	return a.Role == accessAdmin || a.Role == accessOwner
}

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

func (s *Server) loadServer(c echo.Context) (database.Server, bool) {
	srv, _, ok := s.loadServerAccess(c)
	return srv, ok
}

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
