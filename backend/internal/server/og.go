package server

import (
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
)

type routeMeta struct {
	title       string
	description string
	path        string
}

var managedMetaPattern = regexp.MustCompile(`(?is)<title>.*?</title>|<meta\s+[^>]*(?:name|property)\s*=\s*"(?:description|og:[^"]+|twitter:[^"]+)"[^>]*>`)

func metaForRoute(urlPath string) routeMeta {
	parts := strings.FieldsFunc(urlPath, func(r rune) bool { return r == '/' })
	for i, part := range parts {
		if decoded, err := url.PathUnescape(part); err == nil {
			parts[i] = decoded
		}
	}
	switch {
	case len(parts) == 0:
		return routeMeta{
			title:       "Dashboard | Gorvix",
			description: "Ringkasan server, pemakaian RAM dan CPU, dan status panel Gorvix.",
			path:        "/",
		}
	case len(parts) == 1 && parts[0] == "login":
		return routeMeta{
			title:       "Login | Gorvix",
			description: "Masuk ke panel Gorvix buat mengelola server kamu.",
			path:        "/login",
		}
	case len(parts) == 1 && parts[0] == "servers":
		return routeMeta{
			title:       "Servers | Gorvix",
			description: "Lihat dan kelola semua server di panel Gorvix.",
			path:        "/servers",
		}
	case len(parts) >= 2 && parts[0] == "servers":
		tab := "console"
		if len(parts) >= 3 {
			tab = parts[2]
		}
		label, description := serverTabMeta(tab)
		return routeMeta{
			title:       label + " Server | Gorvix",
			description: description,
			path:        "/servers/" + url.PathEscape(parts[1]) + "/" + tab,
		}
	case len(parts) == 1 && parts[0] == "users":
		return routeMeta{
			title:       "Users | Gorvix",
			description: "Kelola user, role, dan kuota server di panel Gorvix.",
			path:        "/users",
		}
	case len(parts) == 1 && parts[0] == "eggs":
		return routeMeta{
			title:       "Eggs | Gorvix",
			description: "Lihat egg bawaan dan egg custom buat membuat server di Gorvix.",
			path:        "/eggs",
		}
	case len(parts) == 1 && parts[0] == "settings":
		return routeMeta{
			title:       "Settings | Gorvix",
			description: "Atur akun dan pengaturan panel Gorvix kamu.",
			path:        "/settings",
		}
	case len(parts) == 2 && parts[0] == "settings" && parts[1] == "api-key":
		return routeMeta{
			title:       "API Key | Gorvix",
			description: "Buat dan kelola API key buat mengakses Gorvix dari luar panel.",
			path:        "/settings/api-key",
		}
	case len(parts) == 2 && parts[0] == "settings" && parts[1] == "activity":
		return routeMeta{
			title:       "Activity | Gorvix",
			description: "Lihat riwayat aktivitas akun dan server di panel Gorvix.",
			path:        "/settings/activity",
		}
	default:
		return routeMeta{
			title:       "Gorvix",
			description: "Panel manajemen server yang ringan dan fleksibel dalam satu aplikasi.",
			path:        "/" + strings.Join(parts, "/"),
		}
	}
}

func serverTabMeta(tab string) (string, string) {
	switch tab {
	case "files":
		return "File", "Kelola file server langsung dari panel Gorvix."
	case "backup":
		return "Backup", "Buat, unduh, dan pulihkan backup server di Gorvix."
	case "schedule":
		return "Schedule", "Atur jadwal otomatis buat server kamu di Gorvix."
	case "database":
		return "Database", "Kelola database server kamu di panel Gorvix."
	case "subuser":
		return "Subuser", "Atur subuser dan izin akses server di Gorvix."
	case "settings":
		return "Settings", "Ubah nama, startup command, dan limit server di Gorvix."
	default:
		return "Console", "Lihat console dan kirim command ke server dari panel Gorvix."
	}
}

func absoluteURL(c echo.Context, path string) string {
	host := c.Request().Host
	if forwarded := c.Request().Header.Get("X-Forwarded-Host"); forwarded != "" {
		host = strings.TrimSpace(strings.Split(forwarded, ",")[0])
	}
	if host == "" || strings.ContainsAny(host, " \t\r\n/\\") {
		return path
	}
	scheme := strings.TrimSpace(strings.Split(c.Request().Header.Get("X-Forwarded-Proto"), ",")[0])
	if scheme != "http" && scheme != "https" {
		scheme = c.Scheme()
	}
	if scheme != "http" && scheme != "https" {
		scheme = "http"
	}
	return (&url.URL{Scheme: scheme, Host: host, Path: path}).String()
}

func injectRouteMeta(index []byte, c echo.Context) []byte {
	meta := metaForRoute(c.Request().URL.Path)
	pageURL := absoluteURL(c, meta.path)
	imageURL := absoluteURL(c, "/og.png")
	escape := html.EscapeString
	tags := strings.Join([]string{
		"<title>" + escape(meta.title) + "</title>",
		`<meta name="description" content="` + escape(meta.description) + `" />`,
		`<meta property="og:type" content="website" />`,
		`<meta property="og:site_name" content="Gorvix" />`,
		`<meta property="og:title" content="` + escape(meta.title) + `" />`,
		`<meta property="og:description" content="` + escape(meta.description) + `" />`,
		`<meta property="og:url" content="` + escape(pageURL) + `" />`,
		`<meta property="og:image" content="` + escape(imageURL) + `" />`,
		`<meta property="og:image:width" content="1280" />`,
		`<meta property="og:image:height" content="640" />`,
		`<meta property="og:image:alt" content="Gorvix" />`,
		`<meta name="twitter:card" content="summary_large_image" />`,
		`<meta name="twitter:title" content="` + escape(meta.title) + `" />`,
		`<meta name="twitter:description" content="` + escape(meta.description) + `" />`,
		`<meta name="twitter:image" content="` + escape(imageURL) + `" />`,
	}, "\n    ")
	cleaned := managedMetaPattern.ReplaceAllString(string(index), "")
	if strings.Contains(cleaned, "</head>") {
		return []byte(strings.Replace(cleaned, "</head>", "    "+tags+"\n  </head>", 1))
	}
	if strings.Contains(cleaned, "<head>") {
		return []byte(strings.Replace(cleaned, "<head>", "<head>\n    "+tags, 1))
	}
	cleaned = regexp.MustCompile(`(?is)^\s*<!doctype[^>]*>`).ReplaceAllString(cleaned, "")
	return []byte("<!doctype html>\n<html lang=\"id\">\n  <head>\n    " + tags + "\n  </head>\n" + strings.TrimSpace(cleaned) + "\n</html>\n")
}

func serveIndex(c echo.Context, index []byte) error {
	body := injectRouteMeta(index, c)
	header := c.Response().Header()
	setNoStoreHeaders(header)
	header.Set(echo.HeaderContentType, "text/html; charset=utf-8")
	header.Set(echo.HeaderContentLength, strconv.Itoa(len(body)))
	if c.Request().Method == http.MethodHead {
		c.Response().WriteHeader(http.StatusOK)
		return nil
	}
	c.Response().WriteHeader(http.StatusOK)
	_, err := c.Response().Write(body)
	return err
}
