// Package server wires the HTTP API (Echo) for Gorvix.
package server

import (
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/jochris/gorvix/backend/internal/auth"
	"github.com/jochris/gorvix/backend/internal/config"
	"github.com/jochris/gorvix/backend/internal/console"
	"github.com/jochris/gorvix/backend/internal/database"
	"github.com/jochris/gorvix/backend/internal/runtime"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

// Version is the backend version reported by GET /api/health.
const Version = "0.8.3"

const userContextKey = "gorvix_user"

// authMethodContextKey records how the caller authenticated:
// "session" (login cookie) or "api_key" (Authorization: Bearer).
const authMethodContextKey = "gorvix_auth_method"

// Server is the Gorvix HTTP API.
type Server struct {
	cfg     config.Config
	db      *database.DB
	echo    *echo.Echo
	runtime *runtime.Manager
	console *console.Hub
	// quotaMu serializes quota check + write so concurrent creates or
	// limit edits cannot both slip past an owner's quota.
	quotaMu sync.Mutex
	// backupMu serializes backup create/restore/delete so a restore
	// swap never races another backup operation.
	backupMu sync.Mutex
	// scheduleMu serializes scheduler passes so a schedule never runs
	// twice in the same minute.
	scheduleMu sync.Mutex
	// databaseMu serializes per-server database create/delete so the
	// limit and duplicate checks cannot race file creation.
	databaseMu sync.Mutex
}

// New builds a Server with all routes registered.
func New(cfg config.Config, db *database.DB) *Server {
	if cfg.DataDir == "" {
		cfg.DataDir = "../data"
	}
	s := &Server{cfg: cfg, db: db, echo: echo.New(), console: console.NewHub()}
	s.runtime = runtime.NewManager(s.onProcessExit, func(id, stream, text string) {
		s.console.Broadcast(id, console.Line{Stream: stream, Text: text})
	})
	s.reconcile()
	s.echo.HideBanner = true
	s.echo.Use(middleware.Recover())
	s.echo.Use(middleware.Logger())
	// Dev frontend (Vite) with credentials for the session cookie.
	s.echo.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins:     []string{"http://localhost:5173", "http://127.0.0.1:5173"},
		AllowMethods:     []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions},
		AllowHeaders:     []string{echo.HeaderContentType, echo.HeaderAuthorization},
		AllowCredentials: true,
	}))

	api := s.echo.Group("/api")
	api.GET("/health", s.health)
	api.POST("/auth/login", s.login)
	api.POST("/auth/logout", s.logout)
	api.GET("/auth/me", s.me, s.requireAuth)
	// Sensitive account endpoints are session-only: an API key must not
	// change the account or mint/revoke keys. requireAdmin (the /users
	// routes below) is session-only too.
	api.PUT("/auth/email", s.changeEmail, s.requireSession)
	api.PUT("/auth/password", s.changePassword, s.requireSession)
	api.GET("/auth/api-keys", s.listAPIKeysHandler, s.requireSession)
	api.POST("/auth/api-keys", s.createAPIKeyHandler, s.requireSession)
	api.DELETE("/auth/api-keys/:id", s.deleteAPIKeyHandler, s.requireSession)
	api.GET("/users", s.listUsers, s.requireAdmin)
	api.POST("/users", s.createUser, s.requireAdmin)
	api.PATCH("/users/:id", s.patchUser, s.requireAdmin)
	api.POST("/users/:id/reset-password", s.resetUserPassword, s.requireAdmin)
	api.DELETE("/users/:id", s.deleteUser, s.requireAdmin)
	api.GET("/eggs", s.listEggs, s.requireAuth)
	api.GET("/eggs/:name", s.getEgg, s.requireAuth)
	// Egg import/export/delete are admin + session only.
	api.POST("/eggs/import", s.importEggHandler, s.requireAdmin)
	api.GET("/eggs/:name/export", s.exportEggHandler, s.requireAdmin)
	api.DELETE("/eggs/:name", s.deleteEggHandler, s.requireAdmin)
	api.GET("/runtime", s.runtimeInfo, s.requireAuth)
	api.GET("/servers", s.listServers, s.requireAuth)
	api.POST("/servers", s.createServer, s.requireAuth)
	api.GET("/servers/:id", s.getServer, s.requireAuth)
	api.PATCH("/servers/:id", s.patchServer, s.requireAuth)
	api.DELETE("/servers/:id", s.deleteServer, s.requireAuth)
	api.POST("/servers/:id/start", s.serverAction("start"), s.requireAuth)
	api.POST("/servers/:id/stop", s.serverAction("stop"), s.requireAuth)
	api.POST("/servers/:id/restart", s.serverAction("restart"), s.requireAuth)
	api.GET("/servers/:id/console", s.serverConsole, s.requireAuth)
	api.GET("/servers/:id/files", s.listFiles, s.requireAuth)
	api.POST("/servers/:id/files", s.createFile, s.requireAuth)
	api.DELETE("/servers/:id/files", s.deleteFile, s.requireAuth)
	api.GET("/servers/:id/files/content", s.readFile, s.requireAuth)
	api.PUT("/servers/:id/files/content", s.writeFile, s.requireAuth)
	api.POST("/servers/:id/files/rename", s.renameFile, s.requireAuth)
	api.POST("/servers/:id/files/upload", s.uploadFiles, s.requireAuth)
	api.GET("/servers/:id/files/download", s.downloadFile, s.requireAuth)
	api.POST("/servers/:id/files/extract", s.extractFile, s.requireAuth)
	api.POST("/servers/:id/files/compress", s.compressFile, s.requireAuth)
	api.POST("/servers/:id/files/delete", s.deleteFiles, s.requireAuth)
	api.POST("/servers/:id/console/command", s.consoleCommandHandler, s.requireAuth)
	api.GET("/servers/:id/backups", s.listBackupsHandler, s.requireAuth)
	api.POST("/servers/:id/backups", s.createBackupHandler, s.requireAuth)
	api.GET("/servers/:id/backups/:name/download", s.downloadBackupHandler, s.requireAuth)
	api.POST("/servers/:id/backups/:name/restore", s.restoreBackupHandler, s.requireAuth)
	api.DELETE("/servers/:id/backups/:name", s.deleteBackupHandler, s.requireAuth)
	api.GET("/servers/:id/schedules", s.listSchedulesHandler, s.requireAuth)
	api.POST("/servers/:id/schedules", s.createScheduleHandler, s.requireAuth)
	api.PATCH("/servers/:id/schedules/:sid", s.patchScheduleHandler, s.requireAuth)
	api.DELETE("/servers/:id/schedules/:sid", s.deleteScheduleHandler, s.requireAuth)
	api.GET("/servers/:id/subusers", s.listSubusersHandler, s.requireAuth)
	api.POST("/servers/:id/subusers", s.createSubuserHandler, s.requireAuth)
	api.PATCH("/servers/:id/subusers/:userId", s.patchSubuserHandler, s.requireAuth)
	api.DELETE("/servers/:id/subusers/:userId", s.deleteSubuserHandler, s.requireAuth)
	api.GET("/servers/:id/databases", s.listServerDatabasesHandler, s.requireAuth)
	api.POST("/servers/:id/databases", s.createServerDatabaseHandler, s.requireAuth)
	api.GET("/servers/:id/databases/:dbId/download", s.downloadServerDatabaseHandler, s.requireAuth)
	api.DELETE("/servers/:id/databases/:dbId", s.deleteServerDatabaseHandler, s.requireAuth)
	api.POST("/servers/:id/clone", s.cloneServerHandler, s.requireAuth)
	api.GET("/activity", s.listActivityHandler, s.requireAuth)
	// Everything outside /api is the embedded frontend (SPA fallback
	// included); one binary, one port. Registered last so API routes
	// win, and serveWebUI still answers unknown /api paths as JSON.
	s.echo.GET("/*", s.serveWebUI)
	s.echo.HEAD("/*", s.serveWebUI)
	return s
}

// Handler returns the HTTP handler (for tests).
func (s *Server) Handler() http.Handler { return s.echo }

// Start listens on cfg.Addr and runs the schedule scheduler.
func (s *Server) Start() error {
	go s.schedulerLoop()
	return s.echo.Start(s.cfg.Addr)
}

func (s *Server) health(c echo.Context) error {
	return c.JSON(http.StatusOK, map[string]string{
		"status":  "ok",
		"version": Version,
	})
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Server) login(c echo.Context) error {
	var req loginRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "email and password are required"})
	}
	req.Email = normalizeEmail(req.Email)
	if req.Email == "" || req.Password == "" {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "email and password are required"})
	}
	user, err := s.db.GetUserByEmail(req.Email)
	if err != nil || !auth.CheckPassword(user.PasswordHash, req.Password) {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "invalid credentials"})
	}
	token, err := auth.GenerateToken()
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to create session"})
	}
	expiresAt := time.Now().Add(auth.SessionTTL)
	if err := s.db.CreateSession(auth.HashToken(token), user.ID, expiresAt); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to create session"})
	}
	c.SetCookie(&http.Cookie{
		Name:     auth.CookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(auth.SessionTTL.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	s.logActivity(user, actLogin, "login sebagai "+user.Email)
	return c.JSON(http.StatusOK, map[string]any{"user": user})
}

func (s *Server) logout(c echo.Context) error {
	if cookie, err := c.Cookie(auth.CookieName); err == nil && cookie.Value != "" {
		_ = s.db.DeleteSession(auth.HashToken(cookie.Value))
	}
	c.SetCookie(&http.Cookie{
		Name:     auth.CookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) me(c echo.Context) error {
	return c.JSON(http.StatusOK, map[string]any{"user": currentUser(c)})
}

// sessionUser resolves the login cookie to its user, or ErrNotFound.
func (s *Server) sessionUser(c echo.Context) (database.User, error) {
	cookie, err := c.Cookie(auth.CookieName)
	if err != nil || cookie.Value == "" {
		return database.User{}, database.ErrNotFound
	}
	return s.db.GetSessionUser(auth.HashToken(cookie.Value))
}

func unauthorized(c echo.Context) error {
	return c.JSON(http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
}

// requireAuth accepts either a valid session cookie or an API key via
// Authorization: Bearer. The caller acts as the key's owner, so
// ownership and quota checks apply exactly as with a session. A bearer
// header, when present, is authoritative: an invalid key is a 401 even
// alongside a valid cookie.
func (s *Server) requireAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if key, ok := bearerKey(c); ok {
			user, err := s.authenticateBearer(key)
			if errors.Is(err, database.ErrNotFound) {
				return unauthorized(c)
			}
			if err != nil {
				return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load api key"})
			}
			c.Set(userContextKey, user)
			c.Set(authMethodContextKey, "api_key")
			return next(c)
		}
		user, err := s.sessionUser(c)
		if errors.Is(err, database.ErrNotFound) {
			return unauthorized(c)
		}
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load session"})
		}
		c.Set(userContextKey, user)
		c.Set(authMethodContextKey, "session")
		return next(c)
	}
}

// requireSession is requireAuth for sensitive endpoints (account
// settings, API key management, admin user management): only a login
// session passes. A valid API key gets a clear 403, no credentials 401.
func (s *Server) requireSession(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		user, err := s.sessionUser(c)
		if err == nil {
			c.Set(userContextKey, user)
			c.Set(authMethodContextKey, "session")
			return next(c)
		}
		if !errors.Is(err, database.ErrNotFound) {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load session"})
		}
		if key, ok := bearerKey(c); ok {
			if _, err := s.authenticateBearer(key); err == nil {
				return c.JSON(http.StatusForbidden, map[string]string{"error": errSessionOnly.Error()})
			}
		}
		return unauthorized(c)
	}
}
