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
//   - GORVIX_IMAGES_DIR     default "../images" (gorvix/images/, sibling of backend/)
//   - GORVIX_DATA_DIR       default "../data" (server working dirs live under data/servers/)
func FromEnv() Config {
	return Config{
		Addr:          envOr("GORVIX_ADDR", ":8080"),
		DBPath:        envOr("GORVIX_DB", "../data/gorvix.db"),
		AdminEmail:    envOr("GORVIX_ADMIN_EMAIL", "admin@gorvix.local"),
		AdminPassword: envOr("GORVIX_ADMIN_PASSWORD", "gorvix-admin"),
		ImagesDir:     envOr("GORVIX_IMAGES_DIR", "../images"),
		DataDir:       envOr("GORVIX_DATA_DIR", "../data"),
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
