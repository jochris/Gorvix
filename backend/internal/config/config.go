// Package config loads Gorvix configuration from environment variables.
package config

import "os"

// Config holds runtime configuration for the Gorvix backend.
type Config struct {
	Addr          string
	DBPath        string
	AdminEmail    string
	AdminPassword string
	ImagesDir     string
	DataDir       string
}

// FromEnv reads configuration from the environment, applying dev defaults.
//
// Defaults assume the binary is run from backend/ (e.g. `go run ./cmd/gorvix`):
//   - GORVIX_ADDR           default ":8080"
//   - GORVIX_DB             default "../data/gorvix.db" (gorvix/data/, sibling of backend/)
//   - GORVIX_ADMIN_EMAIL    default "admin@gorvix.local"
//   - GORVIX_ADMIN_PASSWORD default "gorvix-admin" (dev only, change in production)
//   - GORVIX_IMAGES_DIR     default: "./images" when it exists (binary in the
//     install root, images/ beside it), else "../images" when that exists
//     (binary run from backend/), else "./images"
//   - GORVIX_DATA_DIR       default "../data" (server working dirs live under data/servers/)
func FromEnv() Config {
	return Config{
		Addr:          envOr("GORVIX_ADDR", ":8080"),
		DBPath:        envOr("GORVIX_DB", "../data/gorvix.db"),
		AdminEmail:    envOr("GORVIX_ADMIN_EMAIL", "admin@gorvix.local"),
		AdminPassword: envOr("GORVIX_ADMIN_PASSWORD", "gorvix-admin"),
		ImagesDir:     imagesDir(),
		DataDir:       envOr("GORVIX_DATA_DIR", "../data"),
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// imagesDir returns GORVIX_IMAGES_DIR when set. Otherwise it probes
// "./images" first (installed binary sitting next to images/), then
// "../images" (dev run from backend/), and defaults to "./images" when
// neither exists.
func imagesDir() string {
	if v := os.Getenv("GORVIX_IMAGES_DIR"); v != "" {
		return v
	}
	for _, candidate := range []string{"./images", "../images"} {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	return "./images"
}
