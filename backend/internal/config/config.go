package config

import "os"

type Config struct {
	Addr          string
	DBPath        string
	AdminEmail    string
	AdminPassword string
	ImagesDir     string
	DataDir       string
}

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
