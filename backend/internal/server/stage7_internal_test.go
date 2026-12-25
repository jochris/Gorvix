package server

import (
	"path/filepath"
	"testing"

	"github.com/jochris/gorvix/backend/internal/config"
	"github.com/jochris/gorvix/backend/internal/database"
)

// A custom egg's image must reach the runtime spec (docker mode),
// exactly like a builtin egg's.
func TestSpecForCustomEggImage(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{
		DBPath:    filepath.Join(dir, "gorvix.db"),
		ImagesDir: filepath.Join(dir, "images"),
		DataDir:   filepath.Join(dir, "data"),
	}
	db, err := database.Open(cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.CreateCustomEgg(database.CustomEgg{
		Name: "custom-img", Image: "example/custom:1",
		StartupCommand: "sleep 30", Source: "gorvix",
	}); err != nil {
		t.Fatal(err)
	}
	s := New(cfg, db)
	spec := s.specFor(database.Server{ID: "abc", Egg: "custom-img"})
	if spec.Image != "example/custom:1" {
		t.Fatalf("spec image: %q", spec.Image)
	}
}
