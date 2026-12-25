package server

import (
	"errors"
	"net/http"
	"net/mail"
	"strconv"
	"strings"

	"github.com/jochris/gorvix/backend/internal/auth"
	"github.com/jochris/gorvix/backend/internal/database"

	"github.com/labstack/echo/v4"
)

// Default quota for a regular user created without explicit limits.
const (
	defaultMaxServers    = 3
	defaultMaxMemoryMB   = 1024
	defaultMaxCPUPercent = 200
	minPasswordLength    = 8
)

// currentUser returns the authenticated user set by requireAuth.
func currentUser(c echo.Context) database.User {
	user, _ := c.Get(userContextKey).(database.User)
	return user
}

func isAdmin(user database.User) bool { return user.Role == database.RoleAdmin }

// requireAdmin is a session-only check plus an admin-role check (403
// for regular users, and for API keys even when the owner is an admin).
func (s *Server) requireAdmin(next echo.HandlerFunc) echo.HandlerFunc {
	return s.requireSession(func(c echo.Context) error {
		if !isAdmin(currentUser(c)) {
			return c.JSON(http.StatusForbidden,
				map[string]string{"error": "hanya admin yang bisa mengakses ini"})
		}
		return next(c)
	})
}

// normalizeEmail trims and lowercases; validEmail checks the format.
func normalizeEmail(email string) string { return database.NormalizeEmail(email) }

func validEmail(email string) bool {
	if email == "" || len(email) > 254 || strings.ContainsAny(email, " \t\r\n") {
		return false
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return false
	}
	at := strings.LastIndex(email, "@")
	return at > 0 && at < len(email)-1 && strings.Contains(email[at+1:], ".")
}

func (s *Server) listUsers(c echo.Context) error {
	users, err := s.db.ListUsersWithUsage()
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat user"})
	}
	return c.JSON(http.StatusOK, map[string]any{"users": users})
}

type createUserRequest struct {
	Email         string `json:"email"`
	Password      string `json:"password"`
	Role          string `json:"role"`
	MaxServers    *int   `json:"max_servers"`
	MaxMemoryMB   *int   `json:"max_memory_mb"`
	MaxCPUPercent *int   `json:"max_cpu_percent"`
}

func (s *Server) createUser(c echo.Context) error {
	var req createUserRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
	}
	email := normalizeEmail(req.Email)
	if !validEmail(email) {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "format email tidak valid"})
	}
	if len(req.Password) < minPasswordLength {
		return c.JSON(http.StatusBadRequest,
			map[string]string{"error": "password minimal 8 karakter"})
	}
	role := strings.TrimSpace(req.Role)
	if role == "" {
		role = database.RoleUser
	}
	if role != database.RoleAdmin && role != database.RoleUser {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "role harus admin atau user"})
	}
	// Absent limits get role defaults; an explicit 0 stays 0.
	limits := map[string]*int{
		"max_servers":     req.MaxServers,
		"max_memory_mb":   req.MaxMemoryMB,
		"max_cpu_percent": req.MaxCPUPercent,
	}
	for name, value := range limits {
		if value != nil && *value < 0 {
			return c.JSON(http.StatusBadRequest,
				map[string]string{"error": name + " tidak boleh negatif"})
		}
	}
	pick := func(value *int, userDefault int) int {
		if value != nil {
			return *value
		}
		if role == database.RoleAdmin {
			return 0
		}
		return userDefault
	}
	if _, err := s.db.GetUserByEmail(email); err == nil {
		return c.JSON(http.StatusConflict, map[string]string{"error": "email sudah dipakai user lain"})
	} else if !errors.Is(err, database.ErrNotFound) {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memeriksa email"})
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal membuat user"})
	}
	created, err := s.db.CreateUser(database.User{
		Email:         email,
		PasswordHash:  hash,
		Role:          role,
		MaxServers:    pick(req.MaxServers, defaultMaxServers),
		MaxMemoryMB:   pick(req.MaxMemoryMB, defaultMaxMemoryMB),
		MaxCPUPercent: pick(req.MaxCPUPercent, defaultMaxCPUPercent),
	})
	if errors.Is(err, database.ErrEmailTaken) {
		return c.JSON(http.StatusConflict, map[string]string{"error": "email sudah dipakai user lain"})
	}
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal membuat user"})
	}
	s.logActivity(currentUser(c), actUserCreate,
		"user "+created.Email+" dibuat (role "+created.Role+")")
	return c.JSON(http.StatusCreated, map[string]any{"user": s.userView(created)})
}

// userView attaches current usage to a user for admin responses.
func (s *Server) userView(user database.User) database.UserWithUsage {
	view := database.UserWithUsage{User: user}
	count, memory, cpu, err := s.db.OwnerUsage(user.ID, "")
	if err == nil {
		view.ServerCount = count
		view.AllocatedMemoryMB = memory
		view.AllocatedCPUPercent = cpu
	}
	return view
}

// loadTargetUser parses :id and loads that user, writing the error response
// itself when it cannot.
func (s *Server) loadTargetUser(c echo.Context) (database.User, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		_ = c.JSON(http.StatusNotFound, map[string]string{"error": "user tidak ditemukan"})
		return database.User{}, false
	}
	user, err := s.db.GetUserByID(id)
	if errors.Is(err, database.ErrNotFound) {
		_ = c.JSON(http.StatusNotFound, map[string]string{"error": "user tidak ditemukan"})
		return database.User{}, false
	}
	if err != nil {
		_ = c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat user"})
		return database.User{}, false
	}
	return user, true
}

type patchUserRequest struct {
	Role          *string `json:"role"`
	MaxServers    *int    `json:"max_servers"`
	MaxMemoryMB   *int    `json:"max_memory_mb"`
	MaxCPUPercent *int    `json:"max_cpu_percent"`
}

func (s *Server) patchUser(c echo.Context) error {
	target, ok := s.loadTargetUser(c)
	if !ok {
		return nil
	}
	var req patchUserRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
	}
	role := target.Role
	if req.Role != nil {
		role = strings.TrimSpace(*req.Role)
		if role != database.RoleAdmin && role != database.RoleUser {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "role harus admin atau user"})
		}
	}
	applyLimit := func(current int, value *int, name string) (int, bool) {
		if value == nil {
			return current, true
		}
		if *value < 0 {
			_ = c.JSON(http.StatusBadRequest,
				map[string]string{"error": name + " tidak boleh negatif"})
			return current, false
		}
		return *value, true
	}
	maxServers, ok1 := applyLimit(target.MaxServers, req.MaxServers, "max_servers")
	maxMemory, ok2 := applyLimit(target.MaxMemoryMB, req.MaxMemoryMB, "max_memory_mb")
	maxCPU, ok3 := applyLimit(target.MaxCPUPercent, req.MaxCPUPercent, "max_cpu_percent")
	if !ok1 || !ok2 || !ok3 {
		return nil
	}
	if isAdmin(target) && role != database.RoleAdmin {
		admins, err := s.db.CountAdmins()
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memeriksa admin"})
		}
		if admins <= 1 {
			return c.JSON(http.StatusConflict,
				map[string]string{"error": "admin terakhir tidak bisa diturunkan jadi user"})
		}
	}
	if err := s.db.UpdateUserRoleLimits(target.ID, role, maxServers, maxMemory, maxCPU); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memperbarui user"})
	}
	updated, err := s.db.GetUserByID(target.ID)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat user"})
	}
	s.logActivity(currentUser(c), actUserUpdate,
		"user "+updated.Email+" diubah (role "+updated.Role+")")
	return c.JSON(http.StatusOK, map[string]any{"user": s.userView(updated)})
}

type resetPasswordRequest struct {
	Password string `json:"password"`
}

func (s *Server) resetUserPassword(c echo.Context) error {
	target, ok := s.loadTargetUser(c)
	if !ok {
		return nil
	}
	var req resetPasswordRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
	}
	if len(req.Password) < minPasswordLength {
		return c.JSON(http.StatusBadRequest,
			map[string]string{"error": "password minimal 8 karakter"})
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal mereset password"})
	}
	if err := s.db.UpdateUserPasswordHash(target.ID, hash); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal mereset password"})
	}
	// Every existing session of that user dies with the old password.
	if err := s.db.DeleteUserSessions(target.ID, ""); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal menghapus session user"})
	}
	s.logActivity(currentUser(c), actUserPasswordReset,
		"password user "+target.Email+" direset")
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) deleteUser(c echo.Context) error {
	target, ok := s.loadTargetUser(c)
	if !ok {
		return nil
	}
	if target.ID == currentUser(c).ID {
		return c.JSON(http.StatusConflict,
			map[string]string{"error": "tidak bisa menghapus akun sendiri"})
	}
	count, _, _, err := s.db.OwnerUsage(target.ID, "")
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memeriksa server user"})
	}
	if count > 0 {
		return c.JSON(http.StatusConflict,
			map[string]string{"error": "user masih punya server, hapus atau pindahkan servernya dulu"})
	}
	if isAdmin(target) {
		admins, err := s.db.CountAdmins()
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memeriksa admin"})
		}
		if admins <= 1 {
			return c.JSON(http.StatusConflict,
				map[string]string{"error": "admin terakhir tidak bisa dihapus"})
		}
	}
	if err := s.db.DeleteUser(target.ID); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal menghapus user"})
	}
	s.logActivity(currentUser(c), actUserDelete,
		"user "+target.Email+" dihapus")
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// --- Own account settings ---

type changeEmailRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Server) changeEmail(c echo.Context) error {
	user := currentUser(c)
	var req changeEmailRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
	}
	if !auth.CheckPassword(user.PasswordHash, req.Password) {
		return c.JSON(http.StatusForbidden, map[string]string{"error": "password salah"})
	}
	email := normalizeEmail(req.Email)
	if !validEmail(email) {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "format email tidak valid"})
	}
	if email != normalizeEmail(user.Email) {
		if other, err := s.db.GetUserByEmail(email); err == nil && other.ID != user.ID {
			return c.JSON(http.StatusConflict, map[string]string{"error": "email sudah dipakai user lain"})
		} else if err != nil && !errors.Is(err, database.ErrNotFound) {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memeriksa email"})
		}
		if err := s.db.UpdateUserEmail(user.ID, email); err != nil {
			if errors.Is(err, database.ErrEmailTaken) {
				return c.JSON(http.StatusConflict, map[string]string{"error": "email sudah dipakai user lain"})
			}
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal mengganti email"})
		}
	}
	updated, err := s.db.GetUserByID(user.ID)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat user"})
	}
	return c.JSON(http.StatusOK, map[string]any{"user": updated})
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (s *Server) changePassword(c echo.Context) error {
	user := currentUser(c)
	var req changePasswordRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
	}
	if !auth.CheckPassword(user.PasswordHash, req.CurrentPassword) {
		return c.JSON(http.StatusForbidden, map[string]string{"error": "password lama salah"})
	}
	if len(req.NewPassword) < minPasswordLength {
		return c.JSON(http.StatusBadRequest,
			map[string]string{"error": "password baru minimal 8 karakter"})
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal mengganti password"})
	}
	if err := s.db.UpdateUserPasswordHash(user.ID, hash); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal mengganti password"})
	}
	// Other sessions die; the session making this request stays alive.
	except := ""
	if cookie, err := c.Cookie(auth.CookieName); err == nil {
		except = auth.HashToken(cookie.Value)
	}
	if err := s.db.DeleteUserSessions(user.ID, except); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal menghapus session lain"})
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}
