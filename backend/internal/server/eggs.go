package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"

	"github.com/jochris/gorvix/backend/internal/database"
	"github.com/jochris/gorvix/backend/internal/egg"

	"github.com/labstack/echo/v4"
)

func customEggView(e database.CustomEgg) egg.Egg {
	env := e.Env
	if env == nil {
		env = map[string]string{}
	}
	return egg.Egg{
		Name:           e.Name,
		Image:          e.Image,
		Description:    e.Description,
		StartupCommand: e.StartupCommand,
		Env:            env,
		Source:         "custom",
		Custom:         true,
	}
}

func (s *Server) allEggs() ([]egg.Egg, error) {
	builtin, err := egg.List(s.cfg.ImagesDir)
	if err != nil {
		return nil, err
	}
	custom, err := s.db.ListCustomEggs()
	if err != nil {
		return nil, err
	}
	byName := map[string]egg.Egg{}
	for _, e := range builtin {
		byName[e.Name] = e
	}
	for _, e := range custom {
		byName[e.Name] = customEggView(e)
	}
	eggs := make([]egg.Egg, 0, len(byName))
	for _, e := range byName {
		eggs = append(eggs, e)
	}
	sort.Slice(eggs, func(i, j int) bool { return eggs[i].Name < eggs[j].Name })
	return eggs, nil
}

func (s *Server) getEggByName(name string) (egg.Egg, error) {
	if custom, err := s.db.GetCustomEgg(name); err == nil {
		return customEggView(custom), nil
	} else if !errors.Is(err, database.ErrNotFound) {
		return egg.Egg{}, err
	}
	return egg.Get(s.cfg.ImagesDir, name)
}

func (s *Server) listEggs(c echo.Context) error {
	eggs, err := s.allEggs()
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat egg"})
	}
	return c.JSON(http.StatusOK, map[string]any{"eggs": eggs})
}

func (s *Server) getEgg(c echo.Context) error {
	e, err := s.getEggByName(c.Param("name"))
	if errors.Is(err, egg.ErrNotFound) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "egg tidak ditemukan"})
	}
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat egg"})
	}
	return c.JSON(http.StatusOK, map[string]any{"egg": e})
}

var (
	eggNamePattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,63}$`)
	envKeyPattern   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	pteroVarPattern = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)
)

func slugifyEggName(name string) string {
	var b strings.Builder
	lastDash := true
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
			lastDash = false
		default:
			if !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

type eggImport struct {
	Name           string            `json:"name"`
	Description    string            `json:"description"`
	Image          string            `json:"image"`
	DockerImage    string            `json:"docker_image"`
	DockerImages   map[string]string `json:"docker_images"`
	Startup        string            `json:"startup"`
	StartupCommand string            `json:"startup_command"`
	Env            map[string]string `json:"env"`
	Variables      []struct {
		EnvVariable  string          `json:"env_variable"`
		DefaultValue json.RawMessage `json:"default_value"`
	} `json:"variables"`
}

func parseEggImport(raw []byte) (database.CustomEgg, error) {
	var in eggImport
	if err := json.Unmarshal(raw, &in); err != nil {
		return database.CustomEgg{}, errors.New("JSON egg tidak valid: " + err.Error())
	}
	pterodactyl := len(in.DockerImages) > 0 || in.DockerImage != "" || in.Variables != nil

	name := slugifyEggName(in.Name)
	if !eggNamePattern.MatchString(name) {
		return database.CustomEgg{}, fmt.Errorf(
			"nama egg tidak valid: %q (harus slug huruf kecil/angka/-/_ , 2-64 karakter, diawali huruf atau angka)", in.Name)
	}
	startup := strings.TrimSpace(in.StartupCommand)
	if startup == "" {
		startup = strings.TrimSpace(in.Startup)
	}
	if startup == "" {
		return database.CustomEgg{}, errors.New("startup command wajib diisi (startup atau startup_command)")
	}

	out := database.CustomEgg{
		Name:        name,
		Description: strings.TrimSpace(in.Description),
		Env:         map[string]string{},
	}
	if pterodactyl {
		out.Source = "pterodactyl"
		out.Image = strings.TrimSpace(in.DockerImage)
		if out.Image == "" {
			labels := make([]string, 0, len(in.DockerImages))
			for label := range in.DockerImages {
				labels = append(labels, label)
			}
			sort.Strings(labels)
			for _, label := range labels {
				if img := strings.TrimSpace(in.DockerImages[label]); img != "" {
					out.Image = img
					break
				}
			}
		}
		out.StartupCommand = pteroVarPattern.ReplaceAllString(startup, "${$1}")
		for _, v := range in.Variables {
			key := strings.TrimSpace(v.EnvVariable)
			if key == "" {
				continue
			}
			if !envKeyPattern.MatchString(key) {
				return database.CustomEgg{}, fmt.Errorf("nama env tidak valid: %q", key)
			}
			out.Env[key] = pteroDefaultValue(v.DefaultValue)
		}
	} else {
		out.Source = "gorvix"
		out.Image = strings.TrimSpace(in.Image)
		out.StartupCommand = startup
		for key, value := range in.Env {
			if !envKeyPattern.MatchString(key) {
				return database.CustomEgg{}, fmt.Errorf("nama env tidak valid: %q", key)
			}
			out.Env[key] = value
		}
	}
	return out, nil
}

func pteroDefaultValue(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	return strings.TrimSpace(string(raw))
}

func (s *Server) importEggHandler(c echo.Context) error {
	raw, err := io.ReadAll(io.LimitReader(c.Request().Body, 1<<20))
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "gagal membaca body request"})
	}
	custom, err := parseEggImport(raw)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
	if _, err := egg.Get(s.cfg.ImagesDir, custom.Name); err == nil {
		return c.JSON(http.StatusConflict,
			map[string]string{"error": "nama egg sudah dipakai egg bawaan"})
	}
	created, err := s.db.CreateCustomEgg(custom)
	if errors.Is(err, database.ErrCustomEggExists) {
		return c.JSON(http.StatusConflict,
			map[string]string{"error": "nama egg sudah dipakai egg custom lain"})
	}
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal menyimpan egg"})
	}
	return c.JSON(http.StatusCreated, map[string]any{"egg": customEggView(created)})
}

func (s *Server) deleteEggHandler(c echo.Context) error {
	name := c.Param("name")
	err := s.db.DeleteCustomEgg(name)
	if err == nil {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	}
	if !errors.Is(err, database.ErrNotFound) {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal menghapus egg"})
	}
	if _, err := egg.Get(s.cfg.ImagesDir, name); err == nil {
		return c.JSON(http.StatusForbidden,
			map[string]string{"error": "egg bawaan tidak bisa dihapus"})
	}
	return c.JSON(http.StatusNotFound, map[string]string{"error": "egg tidak ditemukan"})
}

func (s *Server) exportEggHandler(c echo.Context) error {
	e, err := s.getEggByName(c.Param("name"))
	if errors.Is(err, egg.ErrNotFound) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "egg tidak ditemukan"})
	}
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat egg"})
	}
	env := e.Env
	if env == nil {
		env = map[string]string{}
	}
	body, err := json.MarshalIndent(map[string]any{
		"name":            e.Name,
		"description":     e.Description,
		"image":           e.Image,
		"startup_command": e.StartupCommand,
		"env":             env,
	}, "", "  ")
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal membuat export egg"})
	}
	header := c.Response().Header()
	header.Set(echo.HeaderContentType, "application/json")
	header.Set(echo.HeaderContentDisposition,
		fmt.Sprintf("attachment; filename=%q", e.Name+".json"))
	return c.Blob(http.StatusOK, "application/json", append(body, '\n'))
}
