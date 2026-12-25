package server

import (
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/jochris/gorvix/backend/internal/webui"

	"github.com/labstack/echo/v4"
)

// serveWebUI is the catch-all for everything outside /api: it serves
// the embedded frontend build, falling back to index.html for SPA
// routes. Unknown /api paths stay JSON 404s so API clients never get
// HTML back, and a missing file under assets/ (Vite's hashed output)
// is a plain 404 instead of a misleading index.html.
func (s *Server) serveWebUI(c echo.Context) error {
	urlPath := c.Request().URL.Path
	if urlPath == "/api" || strings.HasPrefix(urlPath, "/api/") {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "tidak ditemukan"})
	}
	files := webui.FS()
	name := strings.TrimPrefix(path.Clean("/"+urlPath), "/")
	if name != "" && name != "." {
		if f, err := files.Open(name); err == nil {
			info, statErr := f.Stat()
			if statErr == nil && info.Mode().IsRegular() {
				defer f.Close()
				return serveEmbedded(c, name, f)
			}
			f.Close()
		}
		if strings.HasPrefix(name, "assets/") {
			return c.NoContent(http.StatusNotFound)
		}
	}
	// SPA fallback (also covers "/").
	index, err := files.Open("index.html")
	if err != nil {
		return c.NoContent(http.StatusNotFound)
	}
	defer index.Close()
	return serveEmbedded(c, "index.html", index)
}

// serveEmbedded streams one embedded file. Vite assets are
// content-hashed, so they cache forever; index.html (and anything
// else) must revalidate so a new deploy shows up immediately.
func serveEmbedded(c echo.Context, name string, f fs.File) error {
	header := c.Response().Header()
	if strings.HasPrefix(name, "assets/") {
		header.Set(echo.HeaderCacheControl, "public, max-age=31536000, immutable")
	} else {
		header.Set(echo.HeaderCacheControl, "no-cache")
	}
	if seeker, ok := f.(io.ReadSeeker); ok {
		// Zero modtime: no Last-Modified, conditional requests are
		// skipped and Cache-Control above governs freshness.
		http.ServeContent(c.Response(), c.Request(), name, time.Time{}, seeker)
		return nil
	}
	return c.Stream(http.StatusOK, contentType(name), f)
}

func contentType(name string) string {
	switch path.Ext(name) {
	case ".html":
		return "text/html; charset=utf-8"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".json":
		return "application/json"
	case ".svg":
		return "image/svg+xml"
	case ".woff2":
		return "font/woff2"
	case ".woff":
		return "font/woff"
	case ".png":
		return "image/png"
	case ".ico":
		return "image/x-icon"
	default:
		return "application/octet-stream"
	}
}
