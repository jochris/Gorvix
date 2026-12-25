package config

import (
	"os"
	"path/filepath"
	"testing"
)

func mkdirAll(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestImagesDirEnvWins(t *testing.T) {
	t.Setenv("GORVIX_IMAGES_DIR", "/somewhere/else")
	root := t.TempDir()
	mkdirAll(t, filepath.Join(root, "images"))
	t.Chdir(root)

	if got := FromEnv().ImagesDir; got != "/somewhere/else" {
		t.Fatalf("ImagesDir = %q, want env value", got)
	}
}

func TestImagesDirBesideBinary(t *testing.T) {
	t.Setenv("GORVIX_IMAGES_DIR", "")
	root := t.TempDir()
	mkdirAll(t, filepath.Join(root, "images"))
	mkdirAll(t, filepath.Join(root, "nested", "images"))
	t.Chdir(filepath.Join(root, "nested"))

	if got := FromEnv().ImagesDir; got != "./images" {
		t.Fatalf("ImagesDir = %q, want ./images", got)
	}
}

func TestImagesDirSiblingOfBackend(t *testing.T) {
	t.Setenv("GORVIX_IMAGES_DIR", "")
	root := t.TempDir()
	mkdirAll(t, filepath.Join(root, "images"))
	mkdirAll(t, filepath.Join(root, "backend"))
	t.Chdir(filepath.Join(root, "backend"))

	if got := FromEnv().ImagesDir; got != "../images" {
		t.Fatalf("ImagesDir = %q, want ../images", got)
	}
}

func TestImagesDirNeitherExists(t *testing.T) {
	t.Setenv("GORVIX_IMAGES_DIR", "")
	root := t.TempDir()
	mkdirAll(t, filepath.Join(root, "backend"))
	t.Chdir(filepath.Join(root, "backend"))

	if got := FromEnv().ImagesDir; got != "./images" {
		t.Fatalf("ImagesDir = %q, want ./images default", got)
	}
}
