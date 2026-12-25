// Package egg discovers eggs (runtime images) from the images directory.
//
// An egg is a subfolder of the images directory that contains a Dockerfile;
// the egg name is the folder name (e.g. images/nodejs/Dockerfile -> "nodejs").
// An optional egg.json in the folder can override the built-in defaults
// (description, image, startup command, env vars).
package egg

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ErrNotFound is returned when an egg does not exist.
var ErrNotFound = errors.New("egg: not found")

// Egg is a single runtime image definition. Source is "builtin" for
// eggs discovered in the images directory and "custom" for eggs an
// admin imported (those are stored in the database, so Path is empty).
type Egg struct {
	Name           string            `json:"name"`
	Path           string            `json:"path"`
	Image          string            `json:"image"`
	Description    string            `json:"description"`
	StartupCommand string            `json:"startup_command"`
	Env            map[string]string `json:"env"`
	Source         string            `json:"source"`
	Custom         bool              `json:"custom"`
}

var defaults = map[string]Egg{
	"base":         {Description: "Base Ubuntu, buat apa aja", StartupCommand: "bash main.sh"},
	"python":       {Description: "Python 3.14", StartupCommand: "python3 main.py"},
	"nodejs":       {Description: "Node.js 26", StartupCommand: "node index.js"},
	"java":         {Description: "Java 25 + Maven + Gradle", StartupCommand: "java -jar server.jar"},
	"go":           {Description: "Go 1.26", StartupCommand: "go run ."},
	"bun":          {Description: "Bun, runtime JS/TS cepat buat bot dan API", StartupCommand: "bun run index.ts", Env: map[string]string{"NODE_ENV": "production"}},
	"whatsapp-bot": {Description: "Bot WhatsApp/Telegram Node.js, siap ffmpeg buat sticker dan media", StartupCommand: "npm start", Env: map[string]string{"NODE_ENV": "production"}},
	"static-web":   {Description: "Website statis, serve folder ini apa adanya", StartupCommand: "python3 -m http.server ${PORT:-8080} --bind 0.0.0.0"},
	"minecraft":    {Description: "Server Minecraft Java, taruh server.jar lalu start", StartupCommand: "java -Xms512M -Xmx${MEMORY:-1G} -jar server.jar nogui", Env: map[string]string{"MEMORY": "1G"}},
}

// List returns the eggs found in dir, sorted by name.
// A missing directory yields an empty list, not an error.
func List(dir string) ([]Egg, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []Egg{}, nil
		}
		return nil, err
	}
	eggs := []Egg{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		e, err := load(dir, entry.Name())
		if err != nil {
			continue
		}
		eggs = append(eggs, e)
	}
	sort.Slice(eggs, func(i, j int) bool { return eggs[i].Name < eggs[j].Name })
	return eggs, nil
}

// Get returns one egg by name, or ErrNotFound.
func Get(dir, name string) (Egg, error) {
	if name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return Egg{}, ErrNotFound
	}
	return load(dir, name)
}

func load(dir, name string) (Egg, error) {
	path := filepath.Join(dir, name)
	info, err := os.Stat(filepath.Join(path, "Dockerfile"))
	if err != nil || info.IsDir() {
		return Egg{}, ErrNotFound
	}
	e := Egg{
		Source:         "builtin",
		Name:           name,
		Path:           path,
		Image:          "ghcr.io/gorvix/" + name + ":latest",
		Description:    "Egg " + name,
		StartupCommand: "bash main.sh",
		Env:            map[string]string{},
	}
	if d, ok := defaults[name]; ok {
		e.Description = d.Description
		e.StartupCommand = d.StartupCommand
		for k, v := range d.Env {
			e.Env[k] = v
		}
	}
	if raw, err := os.ReadFile(filepath.Join(path, "egg.json")); err == nil {
		var override Egg
		if json.Unmarshal(raw, &override) == nil {
			if override.Image != "" {
				e.Image = override.Image
			}
			if override.Description != "" {
				e.Description = override.Description
			}
			if override.StartupCommand != "" {
				e.StartupCommand = override.StartupCommand
			}
			for k, v := range override.Env {
				e.Env[k] = v
			}
		}
	}
	return e, nil
}
