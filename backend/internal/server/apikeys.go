package server

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jochris/gorvix/backend/internal/auth"
	"github.com/jochris/gorvix/backend/internal/database"

	"github.com/labstack/echo/v4"
)

// apiKeyPrefix marks Gorvix API keys; the full key is gvx_ plus 32
// random bytes, base64url encoded. Only its SHA256 hash is stored.
const apiKeyPrefix = "gvx_"

// apiKeyDisplayPrefixLen is how much of the key is kept for display,
// e.g. "gvx_AbCd1234".
const apiKeyDisplayPrefixLen = 12

func generateAPIKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return apiKeyPrefix + base64.RawURLEncoding.EncodeToString(b), nil
}

func (s *Server) listAPIKeysHandler(c echo.Context) error {
	keys, err := s.db.ListAPIKeys(currentUser(c).ID)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat API key"})
	}
	return c.JSON(http.StatusOK, map[string]any{"api_keys": keys})
}

type createAPIKeyRequest struct {
	Name string `json:"name"`
}

// createAPIKeyHandler mints a key for the session user. The full key is
// returned exactly once, in this response; afterwards only its prefix
// and hash exist.
func (s *Server) createAPIKeyHandler(c echo.Context) error {
	var req createAPIKeyRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "nama API key wajib diisi"})
	}
	if len(name) > 100 {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "nama API key maksimal 100 karakter"})
	}
	key, err := generateAPIKey()
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal membuat API key"})
	}
	created, err := s.db.CreateAPIKey(database.APIKey{
		UserID:  currentUser(c).ID,
		Name:    name,
		KeyHash: auth.HashToken(key),
		Prefix:  key[:apiKeyDisplayPrefixLen],
	})
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal membuat API key"})
	}
	// Name + display prefix only; the key itself is never logged.
	s.logActivity(currentUser(c), actAPIKeyCreate,
		"API key "+created.Name+" ("+created.Prefix+"…) dibuat")
	return c.JSON(http.StatusCreated, map[string]any{"api_key": created, "key": key})
}

func (s *Server) deleteAPIKeyHandler(c echo.Context) error {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "API key tidak ditemukan"})
	}
	// Snapshot name/prefix for the activity detail before deleting.
	detail := "API key dicabut"
	if keys, err := s.db.ListAPIKeys(currentUser(c).ID); err == nil {
		for _, k := range keys {
			if k.ID == id {
				detail = "API key " + k.Name + " (" + k.Prefix + "…) dicabut"
			}
		}
	}
	deleted, err := s.db.DeleteAPIKey(currentUser(c).ID, id)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal menghapus API key"})
	}
	if !deleted {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "API key tidak ditemukan"})
	}
	s.logActivity(currentUser(c), actAPIKeyRevoke, detail)
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// bearerKey extracts an "Authorization: Bearer <key>" API key, if present.
func bearerKey(c echo.Context) (string, bool) {
	header := c.Request().Header.Get(echo.HeaderAuthorization)
	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}
	key := strings.TrimSpace(parts[1])
	return key, key != ""
}

// authenticateBearer resolves a bearer API key to its owner. It returns
// database.ErrNotFound for unknown/revoked keys.
func (s *Server) authenticateBearer(key string) (database.User, error) {
	if !strings.HasPrefix(key, apiKeyPrefix) {
		return database.User{}, database.ErrNotFound
	}
	return s.db.GetAPIKeyUser(auth.HashToken(key))
}

var errSessionOnly = errors.New(
	"endpoint ini hanya bisa diakses lewat session login, bukan API key")
