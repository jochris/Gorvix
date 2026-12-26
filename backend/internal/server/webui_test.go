package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/labstack/echo/v4"
)

func TestServeEmbeddedCacheHeaders(t *testing.T) {
	tests := []struct {
		name        string
		file        string
		cache       string
		pragma      string
		expires     string
		contentType string
	}{
		{
			name:        "index",
			file:        "index.html",
			cache:       noStoreCacheControl,
			pragma:      "no-cache",
			expires:     "0",
			contentType: "text/html; charset=utf-8",
		},
		{
			name:        "unhashed file",
			file:        "logo-g.svg",
			cache:       noStoreCacheControl,
			pragma:      "no-cache",
			expires:     "0",
			contentType: "image/svg+xml",
		},
		{
			name:        "unhashed asset",
			file:        "assets/app.js",
			cache:       noStoreCacheControl,
			pragma:      "no-cache",
			expires:     "0",
			contentType: "text/javascript; charset=utf-8",
		},
		{
			name:        "hashed asset",
			file:        "assets/index-CRBVA34q.js",
			cache:       immutableCacheControl,
			contentType: "text/javascript; charset=utf-8",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := fstest.MapFS{
				tt.file: &fstest.MapFile{Data: []byte("gorvix")},
			}
			f, err := files.Open(tt.file)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()

			e := echo.New()
			req := httptest.NewRequest(http.MethodGet, "/"+tt.file, nil)
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)
			if err := serveEmbedded(c, tt.file, f); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusOK {
				t.Fatalf("code=%d", rec.Code)
			}
			if got := rec.Header().Get(echo.HeaderCacheControl); got != tt.cache {
				t.Fatalf("Cache-Control=%q want %q", got, tt.cache)
			}
			if got := rec.Header().Get("Pragma"); got != tt.pragma {
				t.Fatalf("Pragma=%q want %q", got, tt.pragma)
			}
			if got := rec.Header().Get("Expires"); got != tt.expires {
				t.Fatalf("Expires=%q want %q", got, tt.expires)
			}
			if got := rec.Header().Get(echo.HeaderContentType); got != tt.contentType {
				t.Fatalf("Content-Type=%q want %q", got, tt.contentType)
			}
		})
	}
}

func TestNoStoreMiddlewareHeaders(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	handler := noStoreMiddleware(func(c echo.Context) error {
		return c.NoContent(http.StatusOK)
	})
	if err := handler(c); err != nil {
		t.Fatal(err)
	}
	if got := rec.Header().Get(echo.HeaderCacheControl); got != noStoreCacheControl {
		t.Fatalf("Cache-Control=%q want %q", got, noStoreCacheControl)
	}
	if got := rec.Header().Get("Pragma"); got != "no-cache" {
		t.Fatalf("Pragma=%q", got)
	}
	if got := rec.Header().Get("Expires"); got != "0" {
		t.Fatalf("Expires=%q", got)
	}
}

func TestServeWebUIRouteMeta(t *testing.T) {
	tests := []struct {
		path  string
		title string
	}{
		{"/", "Dashboard | Gorvix"},
		{"/login", "Login | Gorvix"},
		{"/servers", "Servers | Gorvix"},
		{"/servers/abc123", "Console Server | Gorvix"},
		{"/servers/abc123/console", "Console Server | Gorvix"},
		{"/servers/abc123/files", "File Server | Gorvix"},
		{"/servers/abc123/backup", "Backup Server | Gorvix"},
		{"/servers/abc123/schedule", "Schedule Server | Gorvix"},
		{"/servers/abc123/database", "Database Server | Gorvix"},
		{"/servers/abc123/subuser", "Subuser Server | Gorvix"},
		{"/servers/abc123/settings", "Settings Server | Gorvix"},
		{"/users", "Users | Gorvix"},
		{"/eggs", "Eggs | Gorvix"},
		{"/settings", "Settings | Gorvix"},
		{"/settings/api-key", "API Key | Gorvix"},
		{"/settings/activity", "Activity | Gorvix"},
	}
	s := &Server{}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			e := echo.New()
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			req.Host = "serv.example.com"
			req.Header.Set("X-Forwarded-Proto", "https")
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)
			if err := s.serveWebUI(c); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusOK {
				t.Fatalf("code=%d", rec.Code)
			}
			body := rec.Body.String()
			for _, want := range []string{
				"<title>" + tt.title + "</title>",
				`<meta name="description"`,
				`<meta property="og:title" content="` + tt.title + `" />`,
				`<meta property="og:description"`,
				`<meta property="og:image" content="https://serv.example.com/og.png" />`,
				`<meta name="twitter:card" content="summary_large_image" />`,
				`<meta name="twitter:image" content="https://serv.example.com/og.png" />`,
			} {
				if !strings.Contains(body, want) {
					t.Fatalf("body missing %q: %s", want, body)
				}
			}
			if strings.Count(body, "<title>") != 1 {
				t.Fatalf("duplicate title: %s", body)
			}
		})
	}
}
