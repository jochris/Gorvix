package server

import (
	"log"
	"net/http"
	"strconv"

	"github.com/jochris/gorvix/backend/internal/database"

	"github.com/labstack/echo/v4"
)

const (
	actLogin             = "auth.login"
	actServerCreate      = "server.create"
	actServerDelete      = "server.delete"
	actServerStart       = "server.start"
	actServerStop        = "server.stop"
	actServerRestart     = "server.restart"
	actServerKill        = "server.kill"
	actServerClone       = "server.clone"
	actServerUpdate      = "server.update"
	actServerReinstall   = "server.reinstall"
	actBackupCreate      = "backup.create"
	actBackupRestore     = "backup.restore"
	actUserCreate        = "user.create"
	actUserUpdate        = "user.update"
	actUserDelete        = "user.delete"
	actUserPasswordReset = "user.password.reset"
	actSubuserAdd        = "subuser.add"
	actSubuserRemove     = "subuser.remove"
	actAPIKeyCreate      = "api.key.create"
	actAPIKeyRevoke      = "api.key.revoke"
)

func (s *Server) logActivity(user database.User, action, detail string) {
	if err := s.db.RecordActivity(user, action, detail); err != nil {
		log.Printf("gorvix: activity %s by %s: %v", action, user.Email, err)
	}
}

const (
	activityDefaultLimit = 100
	activityMaxLimit     = 200
)

func (s *Server) listActivityHandler(c echo.Context) error {
	limit := activityDefaultLimit
	if raw := c.QueryParam("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > activityMaxLimit {
		limit = activityMaxLimit
	}
	user := currentUser(c)
	userID := user.ID
	if isAdmin(user) {
		userID = 0
	}
	entries, err := s.db.ListActivity(userID, limit)
	if err != nil {
		return c.JSON(http.StatusInternalServerError,
			map[string]string{"error": "gagal memuat activity"})
	}
	return c.JSON(http.StatusOK, map[string]any{"activity": entries})
}
