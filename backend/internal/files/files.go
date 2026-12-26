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

	"github.com/jochris/gorvix/backend/internal/runuser"
)

const (
	MaxTextBytes   = 1 << 20
	MaxUploadBytes = 100 << 20
)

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

type Entry struct {
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	IsDir   bool      `json:"is_dir"`
	IsLink  bool      `json:"is_symlink,omitempty"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mod_time"`
}

type Manager struct {
	Root string
}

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
	return rel == ProtectedName || rel == ".gorvix-tmp" ||
		strings.HasPrefix(rel, ".gorvix-tmp/")
}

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
	probe := abs
	for {
		if _, statErr := os.Lstat(probe); statErr == nil {
			resolved, evalErr := filepath.EvalSymlinks(probe)
			if evalErr != nil {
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
		if rel == "" && (name == ProtectedName || name == ".gorvix-tmp") {
			continue
		}
		entryPath := name
		if rel != "" {
			entryPath = rel + "/" + name
		}
		e := Entry{Name: name, Path: entryPath, IsDir: item.IsDir()}
		if item.Type()&os.ModeSymlink != 0 {
			e.IsLink = true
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
	if err := os.Rename(tmpName, abs); err != nil {
		return err
	}
	return runuser.PreparePath(abs)
}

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
		if err := os.Mkdir(abs, 0o755); err != nil {
			return err
		}
		return runuser.PreparePath(abs)
	}
	f, err := os.OpenFile(abs, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return ErrExists
		}
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return runuser.PreparePath(abs)
}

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
	if strings.HasPrefix(toRel, fromRel+"/") {
		return ErrInvalidPath
	}
	parent := filepath.Dir(toAbs)
	if info, err := os.Stat(parent); err != nil || !info.IsDir() {
		return ErrNotFound
	}
	return os.Rename(fromAbs, toAbs)
}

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

func (m *Manager) Upload(dir, name string, r io.Reader) (int64, error) {
	if err := validateName(name); err != nil {
		return 0, err
	}
	dirRel, dirAbs, err := m.resolve(dir)
	if err != nil {
		return 0, err
	}
	if dirRel == "" && (name == ProtectedName || name == ".gorvix-tmp") {
		return 0, ErrProtected
	}
	if info, err := os.Stat(dirAbs); err != nil || !info.IsDir() {
		return 0, ErrNotFound
	}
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
	if err := runuser.PreparePath(targetAbs); err != nil {
		return 0, err
	}
	return written, nil
}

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
