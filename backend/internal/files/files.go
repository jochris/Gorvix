// Package files provides per-server file management inside one server's
// workdir. Every path is resolved and checked so nothing can escape the
// workdir: no "..", no absolute paths, no symlinks pointing outside.
package files

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Limits for tahap 4.
const (
	// MaxTextBytes caps files read/written through the text editor.
	MaxTextBytes = 1 << 20 // 1 MB
	// MaxUploadBytes caps a single uploaded file.
	MaxUploadBytes = 100 << 20 // 100 MB
)

// ProtectedName is Gorvix's own log file at the workdir root. It is hidden
// from listings and cannot be read, edited, renamed, or deleted here.
const ProtectedName = ".gorvix.log"

var (
	ErrInvalidPath = errors.New("path tidak valid")
	ErrProtected   = errors.New("file internal Gorvix tidak bisa diubah dari file manager")
	ErrNotFound    = errors.New("file atau folder tidak ditemukan")
	ErrExists      = errors.New("sudah ada file atau folder dengan nama itu")
	ErrIsDir       = errors.New("itu folder, bukan file")
	ErrNotDir      = errors.New("itu file, bukan folder")
	ErrBinary      = errors.New("file binary, tidak bisa dibuka sebagai teks")
	ErrTooLarge    = errors.New("file terlalu besar")
)

// Entry is a file or directory inside a server's workdir.
type Entry struct {
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	IsDir   bool      `json:"is_dir"`
	IsLink  bool      `json:"is_symlink,omitempty"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mod_time"`
}

// Manager operates on files under Root (one server's workdir).
type Manager struct {
	Root string
}

// cleanRel validates a client-supplied relative path and returns it in
// slash form ("" means the workdir root).
func cleanRel(p string) (string, error) {
	if strings.ContainsRune(p, 0) || strings.Contains(p, "\\") {
		return "", ErrInvalidPath
	}
	p = strings.TrimSpace(p)
	if p == "" || p == "." || p == "/" {
		return "", nil
	}
	if path.IsAbs(p) || filepath.IsAbs(p) {
		return "", ErrInvalidPath
	}
	clean := path.Clean(p)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", ErrInvalidPath
	}
	if clean == "." {
		return "", nil
	}
	return clean, nil
}

func isProtected(rel string) bool {
	return rel == ProtectedName
}

// rootAbs returns the symlink-resolved absolute workdir.
func (m *Manager) rootAbs() (string, error) {
	abs, err := filepath.Abs(m.Root)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved, nil
	}
	return abs, nil
}

func inside(root, target string) bool {
	return target == root || strings.HasPrefix(target, root+string(filepath.Separator))
}

// resolve maps a client path to an absolute path guaranteed inside Root.
// For existing targets the final symlink target must stay inside. For new
// targets the nearest existing ancestor must stay inside.
func (m *Manager) resolve(p string) (rel, abs string, err error) {
	rel, err = cleanRel(p)
	if err != nil {
		return "", "", err
	}
	if isProtected(rel) {
		return "", "", ErrProtected
	}
	root, err := m.rootAbs()
	if err != nil {
		return "", "", err
	}
	abs = filepath.Join(root, filepath.FromSlash(rel))
	if !inside(root, abs) {
		return "", "", ErrInvalidPath
	}
	// Walk up to the nearest existing ancestor and check where symlinks
	// actually lead.
	probe := abs
	for {
		if _, statErr := os.Lstat(probe); statErr == nil {
			resolved, evalErr := filepath.EvalSymlinks(probe)
			if evalErr != nil {
				// Dangling symlink: refuse to operate through it.
				return "", "", ErrInvalidPath
			}
			if !inside(root, resolved) {
				return "", "", ErrInvalidPath
			}
			break
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return "", "", ErrInvalidPath
		}
		probe = parent
	}
	return rel, abs, nil
}

// validateName checks a single new file/folder name.
func validateName(name string) error {
	if name == "" || name == "." || name == ".." ||
		strings.ContainsAny(name, "/\\") || strings.ContainsRune(name, 0) {
		return ErrInvalidPath
	}
	if len(name) > 255 {
		return ErrInvalidPath
	}
	return nil
}

// List returns entries in dir ("" = root), folders first then by name.
// The protected log file is hidden.
func (m *Manager) List(dir string) (string, []Entry, error) {
	rel, abs, err := m.resolve(dir)
	if err != nil {
		return "", nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil, ErrNotFound
		}
		return "", nil, err
	}
	if !info.IsDir() {
		return "", nil, ErrNotDir
	}
	items, err := os.ReadDir(abs)
	if err != nil {
		return "", nil, err
	}
	entries := make([]Entry, 0, len(items))
	for _, item := range items {
		name := item.Name()
		if rel == "" && name == ProtectedName {
			continue
		}
		entryPath := name
		if rel != "" {
			entryPath = rel + "/" + name
		}
		e := Entry{Name: name, Path: entryPath, IsDir: item.IsDir()}
		if item.Type()&os.ModeSymlink != 0 {
			e.IsLink = true
			// A symlink to a folder inside the workdir lists as folder;
			// one escaping the workdir stays a plain link entry and any
			// operation on it is rejected by resolve.
			if _, _, err := m.resolve(entryPath); err == nil {
				if target, err := os.Stat(filepath.Join(abs, name)); err == nil {
					e.IsDir = target.IsDir()
					e.Size = target.Size()
					e.ModTime = target.ModTime()
				}
			}
		} else if info, err := item.Info(); err == nil {
			e.Size = info.Size()
			e.ModTime = info.ModTime()
		}
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	return rel, entries, nil
}

// ReadText returns a text file's content, capped at MaxTextBytes.
func (m *Manager) ReadText(p string) (string, error) {
	_, abs, err := m.resolve(p)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return "", ErrNotFound
		}
		return "", err
	}
	if info.IsDir() {
		return "", ErrIsDir
	}
	if info.Size() > MaxTextBytes {
		return "", fmt.Errorf("%w: maksimal %d MB untuk editor, download saja filenya", ErrTooLarge, MaxTextBytes>>20)
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", err
	}
	if !isText(data) {
		return "", ErrBinary
	}
	return string(data), nil
}

func isText(data []byte) bool {
	sample := data
	if len(sample) > 8192 {
		sample = sample[:8192]
	}
	for _, b := range sample {
		if b == 0 {
			return false
		}
	}
	return utf8.Valid(data)
}

// WriteText saves editor content atomically (temp file + rename).
func (m *Manager) WriteText(p, content string) error {
	if len(content) > MaxTextBytes {
		return fmt.Errorf("%w: maksimal %d MB untuk editor", ErrTooLarge, MaxTextBytes>>20)
	}
	rel, abs, err := m.resolve(p)
	if err != nil {
		return err
	}
	if rel == "" {
		return ErrInvalidPath
	}
	if err := validateName(path.Base(rel)); err != nil {
		return err
	}
	if info, err := os.Stat(abs); err == nil && info.IsDir() {
		return ErrIsDir
	}
	parent := filepath.Dir(abs)
	if info, err := os.Stat(parent); err != nil || !info.IsDir() {
		return ErrNotFound
	}
	tmp, err := os.CreateTemp(parent, ".gorvix-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, abs)
}

// Create makes a new empty file or folder. It refuses to overwrite.
func (m *Manager) Create(p string, isDir bool) error {
	rel, abs, err := m.resolve(p)
	if err != nil {
		return err
	}
	if rel == "" {
		return ErrInvalidPath
	}
	if err := validateName(path.Base(rel)); err != nil {
		return err
	}
	if _, err := os.Lstat(abs); err == nil {
		return ErrExists
	}
	parent := filepath.Dir(abs)
	if info, err := os.Stat(parent); err != nil || !info.IsDir() {
		return ErrNotFound
	}
	if isDir {
		return os.Mkdir(abs, 0o755)
	}
	f, err := os.OpenFile(abs, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return ErrExists
		}
		return err
	}
	return f.Close()
}

// Rename moves/renames within the workdir. Destination must not exist.
func (m *Manager) Rename(from, to string) error {
	fromRel, fromAbs, err := m.resolve(from)
	if err != nil {
		return err
	}
	toRel, toAbs, err := m.resolve(to)
	if err != nil {
		return err
	}
	if fromRel == "" || toRel == "" {
		return ErrInvalidPath
	}
	if err := validateName(path.Base(toRel)); err != nil {
		return err
	}
	if _, err := os.Lstat(fromAbs); err != nil {
		return ErrNotFound
	}
	if _, err := os.Lstat(toAbs); err == nil {
		return ErrExists
	}
	// A folder cannot be moved into itself.
	if strings.HasPrefix(toRel, fromRel+"/") {
		return ErrInvalidPath
	}
	parent := filepath.Dir(toAbs)
	if info, err := os.Stat(parent); err != nil || !info.IsDir() {
		return ErrNotFound
	}
	return os.Rename(fromAbs, toAbs)
}

// Remove deletes a file or folder recursively. The root itself is refused.
func (m *Manager) Remove(p string) error {
	rel, abs, err := m.resolve(p)
	if err != nil {
		return err
	}
	if rel == "" {
		return ErrInvalidPath
	}
	if _, err := os.Lstat(abs); err != nil {
		return ErrNotFound
	}
	return os.RemoveAll(abs)
}

// Upload streams r into dir/name, capped at MaxUploadBytes, replacing any
// existing file with the same name. Returns bytes written.
func (m *Manager) Upload(dir, name string, r io.Reader) (int64, error) {
	if err := validateName(name); err != nil {
		return 0, err
	}
	dirRel, dirAbs, err := m.resolve(dir)
	if err != nil {
		return 0, err
	}
	if dirRel == "" && name == ProtectedName {
		return 0, ErrProtected
	}
	if info, err := os.Stat(dirAbs); err != nil || !info.IsDir() {
		return 0, ErrNotFound
	}
	// Re-resolve the full target so a symlinked existing file escaping the
	// workdir is rejected instead of followed.
	targetRel := name
	if dirRel != "" {
		targetRel = dirRel + "/" + name
	}
	_, targetAbs, err := m.resolve(targetRel)
	if err != nil {
		return 0, err
	}
	if info, err := os.Stat(targetAbs); err == nil && info.IsDir() {
		return 0, ErrIsDir
	}
	tmp, err := os.CreateTemp(dirAbs, ".gorvix-upload-*")
	if err != nil {
		return 0, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	written, err := io.Copy(tmp, io.LimitReader(r, MaxUploadBytes+1))
	if err != nil {
		tmp.Close()
		return 0, err
	}
	if err := tmp.Close(); err != nil {
		return 0, err
	}
	if written > MaxUploadBytes {
		return 0, fmt.Errorf("%w: maksimal %d MB per file", ErrTooLarge, MaxUploadBytes>>20)
	}
	if err := os.Rename(tmpName, targetAbs); err != nil {
		return 0, err
	}
	return written, nil
}

// OpenDownload opens a file for streaming download.
func (m *Manager) OpenDownload(p string) (*os.File, Entry, error) {
	rel, abs, err := m.resolve(p)
	if err != nil {
		return nil, Entry{}, err
	}
	if rel == "" {
		return nil, Entry{}, ErrInvalidPath
	}
	info, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, Entry{}, ErrNotFound
		}
		return nil, Entry{}, err
	}
	if info.IsDir() {
		return nil, Entry{}, ErrIsDir
	}
	f, err := os.Open(abs)
	if err != nil {
		return nil, Entry{}, err
	}
	return f, Entry{
		Name: path.Base(rel), Path: rel, Size: info.Size(), ModTime: info.ModTime(),
	}, nil
}
