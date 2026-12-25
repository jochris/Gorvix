package server

import (
	"log"
	"net/http"
	"strconv"

	"github.com/jochris/gorvix/backend/internal/database"

	"github.com/labstack/echo/v4"
)

// Activity action strings (tahap 8). The frontend maps these to
// friendly labels; detail carries the specifics (server name, target
// email, backup name) and never passwords or API keys.
const (
	actLogin             = "auth.login"
	actServerCreate      = "server.create"
	actServerDelete      = "server.delete"
	actServerStart       = "server.start"
	actServerStop        = "server.stop"
	actServerRestart     = "server.restart"
	actServerClone       = "server.clone"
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

// logActivity records one activity row for user. It is best-effort: a
// failed insert is logged server-side and never fails the request that
// triggered it.
func (s *Server) logActivity(user database.User, action, detail string) {
	if err := s.db.RecordActivity(user, action, detail); err != nil {
		log.Printf("gorvix: activity %s by %s: %v", action, user.Email, err)
	}
}

const (
	activityDefaultLimit = 100
	activityMaxLimit     = 200
)

// listActivityHandler serves GET /api/activity: admins see everyone's
// activity, regular users only their own. ?limit= defaults to 100 and
// is capped at 200; an invalid or non-positive limit falls back to the
// default. Newest first.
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
		userID = 0 // every user
	}
	entries, err := s.db.ListActivity(userID, limit)
	if err != nil {
		return c.JSON(http.StatusInternalServerError,
			map[string]string{"error": "gagal memuat activity"})
	}
	return c.JSON(http.StatusOK, map[string]any{"activity": entries})
}
