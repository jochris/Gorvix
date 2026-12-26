package server

import (
	"io"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/jochris/gorvix/backend/internal/webui"

	"github.com/labstack/echo/v4"
)

const noStoreCacheControl = "no-store, no-cache, must-revalidate, max-age=0"

const immutableCacheControl = "public, max-age=31536000, immutable"

var hashedAssetPattern = regexp.MustCompile(`-[A-Za-z0-9_-]{8,}\.[^.]+$`)

func setNoStoreHeaders(header http.Header) {
	header.Set(echo.HeaderCacheControl, noStoreCacheControl)
	header.Set("Pragma", "no-cache")
	header.Set("Expires", "0")
}

func noStoreMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		setNoStoreHeaders(c.Response().Header())
		return next(c)
	}
}

func isHashedAsset(name string) bool {
	return strings.HasPrefix(name, "assets/") && hashedAssetPattern.MatchString(path.Base(name))
}

func (s *Server) serveWebUI(c echo.Context) error {
	urlPath := c.Request().URL.Path
	if urlPath == "/api" || strings.HasPrefix(urlPath, "/api/") {
		setNoStoreHeaders(c.Response().Header())
		return c.JSON(http.StatusNotFound, map[string]string{"error": "tidak ditemukan"})
	}
	files := webui.FS()
	name := strings.TrimPrefix(path.Clean("/"+urlPath), "/")
	if name != "" && name != "." && name != "index.html" {
		if f, err := files.Open(name); err == nil {
			info, statErr := f.Stat()
			if statErr == nil && info.Mode().IsRegular() {
				defer f.Close()
				return serveEmbedded(c, name, f)
			}
			f.Close()
		}
		if strings.HasPrefix(name, "assets/") {
			setNoStoreHeaders(c.Response().Header())
			return c.NoContent(http.StatusNotFound)
		}
	}
	index, err := files.Open("index.html")
	if err != nil {
		setNoStoreHeaders(c.Response().Header())
		return c.NoContent(http.StatusNotFound)
	}
	defer index.Close()
	body, err := io.ReadAll(index)
	if err != nil {
		setNoStoreHeaders(c.Response().Header())
		return c.NoContent(http.StatusInternalServerError)
	}
	return serveIndex(c, body)
}

func serveEmbedded(c echo.Context, name string, f fs.File) error {
	header := c.Response().Header()
	if isHashedAsset(name) {
		header.Set(echo.HeaderCacheControl, immutableCacheControl)
		header.Del("Pragma")
		header.Del("Expires")
	} else {
		setNoStoreHeaders(header)
	}
	if seeker, ok := f.(io.ReadSeeker); ok {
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
