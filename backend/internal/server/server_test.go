package server_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jochris/gorvix/backend/internal/auth"
	"github.com/jochris/gorvix/backend/internal/config"
	"github.com/jochris/gorvix/backend/internal/database"
	"github.com/jochris/gorvix/backend/internal/server"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	h, _ := newTestServerDir(t)
	return h
}

// newTestServerDir is newTestServer plus the temp root, so tests can
// inspect data/ (server workdirs, backups) on disk.
func newTestServerDir(t *testing.T) (http.Handler, string) {
	t.Helper()
	dir := t.TempDir()

	imagesDir := filepath.Join(dir, "images")
	if err := os.MkdirAll(filepath.Join(imagesDir, "nodejs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(imagesDir, "nodejs", "Dockerfile"), []byte("FROM node\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Folder without a Dockerfile is not an egg.
	if err := os.MkdirAll(filepath.Join(imagesDir, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Config{
		Addr:          ":0",
		DBPath:        filepath.Join(dir, "gorvix.db"),
		AdminEmail:    "admin@gorvix.local",
		AdminPassword: "gorvix-admin",
		ImagesDir:     imagesDir,
		DataDir:       filepath.Join(dir, "data"),
	}
	db, err := database.Open(cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.SeedAdmin(cfg.AdminEmail, cfg.AdminPassword); err != nil {
		t.Fatal(err)
	}
	return server.New(cfg, db).Handler(), dir
}

func do(t *testing.T, h http.Handler, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.CookieName {
			return c
		}
	}
	t.Fatal("session cookie not set")
	return nil
}

func TestAuthFlow(t *testing.T) {
	h := newTestServer(t)

	// Health is public.
	if rec := do(t, h, http.MethodGet, "/api/health", "", nil); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"status":"ok"`) ||
		!strings.Contains(rec.Body.String(), `"version":"0.6.0"`) {
		t.Fatalf("health: code=%d body=%s", rec.Code, rec.Body)
	}

	// /me without session -> 401 JSON.
	if rec := do(t, h, http.MethodGet, "/api/auth/me", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("me without session: code=%d body=%s", rec.Code, rec.Body)
	}

	// Login with wrong password -> 401.
	if rec := do(t, h, http.MethodPost, "/api/auth/login",
		`{"email":"admin@gorvix.local","password":"wrong"}`, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("login wrong password: code=%d body=%s", rec.Code, rec.Body)
	}

	// Login correct -> 200 + httpOnly session cookie.
	rec := do(t, h, http.MethodPost, "/api/auth/login",
		`{"email":"admin@gorvix.local","password":"gorvix-admin"}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login: code=%d body=%s", rec.Code, rec.Body)
	}
	cookie := sessionCookie(t, rec)
	if cookie.Value == "" || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("bad session cookie: %+v", cookie)
	}

	// /me with session -> 200 with the admin user.
	if rec := do(t, h, http.MethodGet, "/api/auth/me", "", cookie); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"email":"admin@gorvix.local"`) {
		t.Fatalf("me with session: code=%d body=%s", rec.Code, rec.Body)
	}

	// /eggs requires auth and lists only folders with a Dockerfile.
	if rec := do(t, h, http.MethodGet, "/api/eggs", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("eggs without session: code=%d", rec.Code)
	}
	if rec := do(t, h, http.MethodGet, "/api/eggs", "", cookie); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"name":"nodejs"`) ||
		strings.Contains(rec.Body.String(), `"name":"empty"`) {
		t.Fatalf("eggs with session: code=%d body=%s", rec.Code, rec.Body)
	}

	// Logout invalidates the session.
	if rec := do(t, h, http.MethodPost, "/api/auth/logout", "", cookie); rec.Code != http.StatusOK {
		t.Fatalf("logout: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodGet, "/api/auth/me", "", cookie); rec.Code != http.StatusUnauthorized {
		t.Fatalf("me after logout: code=%d body=%s", rec.Code, rec.Body)
	}
}
