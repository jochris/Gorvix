// Package files will provide per-server file management (tahap 4).
// Tahap 1 only defines the basic types.
package files

import (
	"errors"
	"time"
)

// ErrNotImplemented is returned by file operations in tahap 2.
var ErrNotImplemented = errors.New("files: not implemented (tahap 4)")

// Entry is a file or directory inside a server's data directory.
type Entry struct {
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	IsDir   bool      `json:"is_dir"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mod_time"`
}

// Manager operates on files under Root (one server's data directory).
type Manager struct {
	Root string
}

// List returns the entries in dir relative to Root.
func (m *Manager) List(dir string) ([]Entry, error) { return nil, ErrNotImplemented }

// Read returns the contents of a file relative to Root.
func (m *Manager) Read(path string) ([]byte, error) { return nil, ErrNotImplemented }

// Write stores data at path relative to Root.
func (m *Manager) Write(path string, data []byte) error { return ErrNotImplemented }

// Remove deletes a file or directory relative to Root.
func (m *Manager) Remove(path string) error { return ErrNotImplemented }
