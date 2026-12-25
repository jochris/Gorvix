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
	"github.com/jochris/gorvix/backend/internal/egg"
	"github.com/jochris/gorvix/backend/internal/runtime"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

// Version is the backend version reported by GET /api/health.
const Version = "0.5.0"

const userContextKey = "gorvix_user"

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
	api.PUT("/auth/email", s.changeEmail, s.requireAuth)
	api.PUT("/auth/password", s.changePassword, s.requireAuth)
	api.GET("/users", s.listUsers, s.requireAdmin)
	api.POST("/users", s.createUser, s.requireAdmin)
	api.PATCH("/users/:id", s.patchUser, s.requireAdmin)
	api.POST("/users/:id/reset-password", s.resetUserPassword, s.requireAdmin)
	api.DELETE("/users/:id", s.deleteUser, s.requireAdmin)
	api.GET("/eggs", s.listEggs, s.requireAuth)
	api.GET("/eggs/:name", s.getEgg, s.requireAuth)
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
	return s
}

// Handler returns the HTTP handler (for tests).
func (s *Server) Handler() http.Handler { return s.echo }

// Start listens on cfg.Addr.
func (s *Server) Start() error { return s.echo.Start(s.cfg.Addr) }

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

func (s *Server) listEggs(c echo.Context) error {
	eggs, err := egg.List(s.cfg.ImagesDir)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to list eggs"})
	}
	return c.JSON(http.StatusOK, map[string]any{"eggs": eggs})
}

// requireAuth rejects requests without a valid session cookie with 401 JSON.
func (s *Server) requireAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		cookie, err := c.Cookie(auth.CookieName)
		if err != nil || cookie.Value == "" {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		}
		user, err := s.db.GetSessionUser(auth.HashToken(cookie.Value))
		if err != nil {
			if errors.Is(err, database.ErrNotFound) {
				return c.JSON(http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			}
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load session"})
		}
		c.Set(userContextKey, user)
		return next(c)
	}
}
