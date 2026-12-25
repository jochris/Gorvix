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

// customEggView converts a stored custom egg to the shared egg shape.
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

// allEggs returns builtin + custom eggs merged and sorted by name. A
// custom egg shadows a builtin folder that appears later with the
// same name (import refuses collisions, so this is only a safety net).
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

// getEggByName resolves one egg, custom or builtin, or egg.ErrNotFound.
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

// --- Egg import / export / delete (admin, session only) ---

var (
	eggNamePattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,63}$`)
	envKeyPattern   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	pteroVarPattern = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)
)

// slugifyEggName lowercases a display name and folds every run of
// non-slug characters into a single dash ("Node.js Egg" -> "node-js-egg").
func slugifyEggName(name string) string {
	var b strings.Builder
	lastDash := true // also trims leading dashes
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

// eggImport is the union of the Gorvix and Pterodactyl egg JSON
// shapes; unknown fields (Pterodactyl exports carry many) are ignored.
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

// parseEggImport validates raw egg JSON and maps it to a CustomEgg.
// The error message is user-facing Indonesian, ready for a 400.
func parseEggImport(raw []byte) (database.CustomEgg, error) {
	var in eggImport
	if err := json.Unmarshal(raw, &in); err != nil {
		return database.CustomEgg{}, errors.New("JSON egg tidak valid: " + err.Error())
	}
	// Pterodactyl exports carry docker_images/docker_image and/or a
	// variables array; anything else is read as the Gorvix format.
	pterodactyl := len(in.DockerImages) > 0 || in.DockerImage != "" || in.Variables != nil

	// Real Pterodactyl egg names carry spaces and capitals ("Node.js
	// Egg"); slugify instead of rejecting them.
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
			// docker_images maps a label to an image; pick
			// deterministically by sorted label.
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
		// {{VAR}} placeholders become shell-style ${VAR}.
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

// pteroDefaultValue flattens a Pterodactyl variable default (string,
// number, bool, or null) to the env string value.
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

// exportEggHandler downloads one egg as Gorvix-format JSON, ready to
// re-import (here or on another Gorvix).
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
