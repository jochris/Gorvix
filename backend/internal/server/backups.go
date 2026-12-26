package server

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jochris/gorvix/backend/internal/database"
	"github.com/jochris/gorvix/backend/internal/files"

	"github.com/labstack/echo/v4"
)

const maxBackupsPerServer = 10

const maxRestoreBytes = 32 << 30

var (
	errBackupNotFound = errors.New("backup tidak ditemukan")
	errBackupExists   = errors.New("backup dengan nama itu sudah ada")
	errBackupLimit    = fmt.Errorf(
		"batas backup tercapai: maksimal %d backup per server, hapus backup lama dulu",
		maxBackupsPerServer)
	errBackupNameInvalid = errors.New(
		"nama backup tidak valid: pakai huruf, angka, titik, strip, atau underscore saja")
	errBackupRunning = errors.New("server harus berhenti dulu sebelum restore backup")
	errBackupArchive = errors.New("arsip backup tidak aman atau rusak")
)

type backupInfo struct {
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Server) backupDir(serverID string) string {
	return filepath.Join(s.cfg.DataDir, "backups", serverID)
}

func validateBackupName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 || strings.HasPrefix(name, ".") {
		return "", errBackupNameInvalid
	}
	for _, r := range name {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' ||
			r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_'
		if !ok {
			return "", errBackupNameInvalid
		}
	}
	if strings.Contains(name, "..") {
		return "", errBackupNameInvalid
	}
	if !strings.HasSuffix(name, ".tar.gz") {
		name += ".tar.gz"
	}
	if strings.TrimSuffix(name, ".tar.gz") == "" {
		return "", errBackupNameInvalid
	}
	return name, nil
}

func (s *Server) backupPath(serverID, name string) (string, error) {
	if name != strings.TrimSpace(name) || !strings.HasSuffix(name, ".tar.gz") {
		return "", errBackupNameInvalid
	}
	clean, err := validateBackupName(name)
	if err != nil || clean != name {
		return "", errBackupNameInvalid
	}
	return filepath.Join(s.backupDir(serverID), name), nil
}

func (s *Server) listBackups(serverID string) ([]backupInfo, error) {
	entries, err := os.ReadDir(s.backupDir(serverID))
	if errors.Is(err, fs.ErrNotExist) {
		return []backupInfo{}, nil
	}
	if err != nil {
		return nil, err
	}
	backups := []backupInfo{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".tar.gz") {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		backups = append(backups, backupInfo{
			Name: entry.Name(), Size: info.Size(), CreatedAt: info.ModTime(),
		})
	}
	sort.Slice(backups, func(i, j int) bool {
		if !backups[i].CreatedAt.Equal(backups[j].CreatedAt) {
			return backups[i].CreatedAt.After(backups[j].CreatedAt)
		}
		return backups[i].Name > backups[j].Name
	})
	return backups, nil
}

func (s *Server) createBackup(srv database.Server, name string) (backupInfo, error) {
	s.backupMu.Lock()
	defer s.backupMu.Unlock()

	existing, err := s.listBackups(srv.ID)
	if err != nil {
		return backupInfo{}, fmt.Errorf("gagal membaca folder backup: %w", err)
	}
	if len(existing) >= maxBackupsPerServer {
		return backupInfo{}, errBackupLimit
	}

	explicit := strings.TrimSpace(name) != ""
	fileName := ""
	if explicit {
		fileName, err = validateBackupName(name)
		if err != nil {
			return backupInfo{}, err
		}
		for _, b := range existing {
			if b.Name == fileName {
				return backupInfo{}, errBackupExists
			}
		}
	} else {
		base := "backup-" + time.Now().Format("20060102-150405")
		fileName = base + ".tar.gz"
		for i := 2; ; i++ {
			taken := false
			for _, b := range existing {
				if b.Name == fileName {
					taken = true
					break
				}
			}
			if !taken {
				break
			}
			fileName = fmt.Sprintf("%s-%d.tar.gz", base, i)
		}
	}

	dir := s.backupDir(srv.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return backupInfo{}, fmt.Errorf("gagal membuat folder backup: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".gorvix-backup-*")
	if err != nil {
		return backupInfo{}, fmt.Errorf("gagal membuat file backup: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := writeBackupArchive(tmp, srv.Workdir); err != nil {
		tmp.Close()
		return backupInfo{}, err
	}
	if err := tmp.Close(); err != nil {
		return backupInfo{}, fmt.Errorf("gagal menulis backup: %w", err)
	}
	finalPath := filepath.Join(dir, fileName)
	if explicit {
		if err := os.Link(tmpName, finalPath); err != nil {
			if errors.Is(err, fs.ErrExist) {
				return backupInfo{}, errBackupExists
			}
			return backupInfo{}, fmt.Errorf("gagal menyimpan backup: %w", err)
		}
	} else if err := os.Rename(tmpName, finalPath); err != nil {
		return backupInfo{}, fmt.Errorf("gagal menyimpan backup: %w", err)
	}
	info, err := os.Stat(finalPath)
	if err != nil {
		return backupInfo{}, fmt.Errorf("gagal membaca backup: %w", err)
	}
	return backupInfo{Name: fileName, Size: info.Size(), CreatedAt: info.ModTime()}, nil
}

func writeBackupArchive(w io.Writer, workdir string) error {
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	err := filepath.WalkDir(workdir, func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(workdir, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if rel == files.ProtectedName || rel == ".gorvix-tmp" {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		switch {
		case entry.IsDir():
			return tw.WriteHeader(&tar.Header{
				Name: name + "/", Typeflag: tar.TypeDir,
				Mode: int64(info.Mode().Perm()), ModTime: info.ModTime(),
			})
		case info.Mode().IsRegular():
			if err := tw.WriteHeader(&tar.Header{
				Name: name, Typeflag: tar.TypeReg, Size: info.Size(),
				Mode: int64(info.Mode().Perm()), ModTime: info.ModTime(),
			}); err != nil {
				return err
			}
			f, err := os.Open(p)
			if err != nil {
				return err
			}
			written, copyErr := io.Copy(tw, io.LimitReader(f, info.Size()))
			f.Close()
			if copyErr != nil {
				return copyErr
			}
			if written < info.Size() {
				if _, err := tw.Write(make([]byte, info.Size()-written)); err != nil {
					return err
				}
			}
			return nil
		default:
			return nil
		}
	})
	if err != nil {
		return fmt.Errorf("gagal membuat arsip backup: %w", err)
	}
	if err := tw.Close(); err != nil {
		return fmt.Errorf("gagal membuat arsip backup: %w", err)
	}
	if err := gz.Close(); err != nil {
		return fmt.Errorf("gagal membuat arsip backup: %w", err)
	}
	return nil
}

func validateArchiveEntries(archivePath string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("%w: bukan file tar.gz yang valid", errBackupArchive)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var total int64
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w: arsip rusak (%v)", errBackupArchive, err)
		}
		if err := validateArchiveEntry(header); err != nil {
			return err
		}
		if header.Typeflag == tar.TypeReg || header.Typeflag == tar.TypeRegA {
			if header.Size < 0 {
				return fmt.Errorf("%w: ukuran entri %q tidak valid", errBackupArchive, header.Name)
			}
			total += header.Size
			if total > maxRestoreBytes {
				return fmt.Errorf("%w: isi arsip terlalu besar untuk direstore", errBackupArchive)
			}
		}
	}
}

func validateArchiveEntry(header *tar.Header) error {
	name := header.Name
	reject := func(reason string) error {
		return fmt.Errorf("%w: entri %q %s", errBackupArchive, name, reason)
	}
	if name == "" || strings.Contains(name, "\\") || strings.ContainsRune(name, 0) {
		return reject("namanya tidak valid")
	}
	if path.IsAbs(name) {
		return reject("path-nya absolut")
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." {
			return reject("mengandung traversal ..")
		}
	}
	clean := path.Clean(name)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return reject("keluar dari folder server")
	}
	switch header.Typeflag {
	case tar.TypeReg, tar.TypeRegA, tar.TypeDir:
		return nil
	case tar.TypeSymlink, tar.TypeLink:
		return reject("adalah symlink/hardlink, tidak diizinkan di backup")
	default:
		return reject("bukan file atau folder biasa")
	}
}

func (s *Server) restoreBackup(srv database.Server, name string) error {
	s.backupMu.Lock()
	defer s.backupMu.Unlock()

	archivePath, err := s.backupPath(srv.ID, name)
	if err != nil {
		return err
	}
	if _, err := os.Stat(archivePath); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return errBackupNotFound
		}
		return fmt.Errorf("gagal membaca backup: %w", err)
	}
	current, err := s.db.GetServer(srv.ID)
	if err != nil {
		return errors.New("server tidak ditemukan")
	}
	if current.Status == database.StatusRunning || s.runtime.Running(srv.ID) {
		return errBackupRunning
	}
	if err := validateArchiveEntries(archivePath); err != nil {
		return err
	}

	workdir := srv.Workdir
	parent := filepath.Dir(workdir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("gagal menyiapkan folder server: %w", err)
	}
	extracted, err := os.MkdirTemp(parent, ".gorvix-restore-*")
	if err != nil {
		return fmt.Errorf("gagal menyiapkan restore: %w", err)
	}
	defer os.RemoveAll(extracted)
	if err := os.Chmod(extracted, 0o755); err != nil {
		return fmt.Errorf("gagal menyiapkan restore: %w", err)
	}
	if err := extractArchive(archivePath, extracted); err != nil {
		return err
	}
	if logData, err := os.ReadFile(filepath.Join(workdir, files.ProtectedName)); err == nil {
		if err := os.WriteFile(filepath.Join(extracted, files.ProtectedName), logData, 0o644); err != nil {
			return fmt.Errorf("gagal menjaga log server: %w", err)
		}
	}

	oldPath := ""
	if _, err := os.Lstat(workdir); err == nil {
		oldPath = extracted + "-old"
		if err := os.Rename(workdir, oldPath); err != nil {
			return fmt.Errorf("gagal menukar folder server: %w", err)
		}
	}
	if err := os.Rename(extracted, workdir); err != nil {
		if oldPath != "" {
			_ = os.Rename(oldPath, workdir)
		}
		return fmt.Errorf("gagal menukar folder server: %w", err)
	}
	if oldPath != "" {
		_ = os.RemoveAll(oldPath)
	}
	return nil
}

func extractArchive(archivePath, dest string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("%w: bukan file tar.gz yang valid", errBackupArchive)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	type dirMode struct {
		path string
		mode fs.FileMode
	}
	var dirModes []dirMode
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			for i := len(dirModes) - 1; i >= 0; i-- {
				_ = os.Chmod(dirModes[i].path, dirModes[i].mode)
			}
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w: arsip rusak (%v)", errBackupArchive, err)
		}
		if err := validateArchiveEntry(header); err != nil {
			return err
		}
		clean := path.Clean(header.Name)
		if clean == "." {
			continue
		}
		if clean == files.ProtectedName {
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(clean))
		if target != dest && !strings.HasPrefix(target, dest+string(filepath.Separator)) {
			return fmt.Errorf("%w: entri %q keluar dari folder server", errBackupArchive, header.Name)
		}
		mode := fs.FileMode(header.Mode).Perm()
		switch header.Typeflag {
		case tar.TypeDir:
			if mode == 0 {
				mode = 0o755
			}
			if err := os.MkdirAll(target, 0o755); err != nil {
				return fmt.Errorf("gagal mengekstrak backup: %w", err)
			}
			dirModes = append(dirModes, dirMode{target, mode})
		case tar.TypeReg, tar.TypeRegA:
			if mode == 0 {
				mode = 0o644
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return fmt.Errorf("gagal mengekstrak backup: %w", err)
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
			if err != nil {
				return fmt.Errorf("gagal mengekstrak backup: %w", err)
			}
			_, copyErr := io.Copy(out, io.LimitReader(tr, maxRestoreBytes))
			closeErr := out.Close()
			if copyErr != nil {
				return fmt.Errorf("gagal mengekstrak backup: %w", copyErr)
			}
			if closeErr != nil {
				return fmt.Errorf("gagal mengekstrak backup: %w", closeErr)
			}
			_ = os.Chmod(target, mode)
			if !header.ModTime.IsZero() {
				_ = os.Chtimes(target, header.ModTime, header.ModTime)
			}
		}
	}
}

func backupError(c echo.Context, err error) error {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, errBackupNotFound):
		status = http.StatusNotFound
	case errors.Is(err, errBackupNameInvalid), errors.Is(err, errBackupArchive):
		status = http.StatusBadRequest
	case errors.Is(err, errBackupExists), errors.Is(err, errBackupLimit),
		errors.Is(err, errBackupRunning):
		status = http.StatusConflict
	}
	return c.JSON(status, map[string]string{"error": err.Error()})
}

func (s *Server) listBackupsHandler(c echo.Context) error {
	srv, _, ok := s.loadServerPerm(c, permBackup)
	if !ok {
		return nil
	}
	backups, err := s.listBackups(srv.ID)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat backup"})
	}
	return c.JSON(http.StatusOK, map[string]any{"backups": backups})
}

type createBackupRequest struct {
	Name string `json:"name"`
}

func (s *Server) createBackupHandler(c echo.Context) error {
	srv, _, ok := s.loadServerPerm(c, permBackup)
	if !ok {
		return nil
	}
	var req createBackupRequest
	if c.Request().ContentLength != 0 {
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
		}
	}
	backup, err := s.createBackup(srv, req.Name)
	if err != nil {
		return backupError(c, err)
	}
	s.logActivity(currentUser(c), actBackupCreate,
		fmt.Sprintf("backup %s dibuat untuk server %q", backup.Name, srv.Name))
	return c.JSON(http.StatusCreated, map[string]any{"backup": backup})
}

func (s *Server) downloadBackupHandler(c echo.Context) error {
	srv, _, ok := s.loadServerPerm(c, permBackup)
	if !ok {
		return nil
	}
	name := c.Param("name")
	archivePath, err := s.backupPath(srv.ID, name)
	if err != nil {
		return backupError(c, err)
	}
	info, err := os.Stat(archivePath)
	if err != nil || !info.Mode().IsRegular() {
		return backupError(c, errBackupNotFound)
	}
	c.Response().Header().Set(echo.HeaderContentType, "application/gzip")
	return c.Attachment(archivePath, name)
}

func (s *Server) restoreBackupHandler(c echo.Context) error {
	srv, _, ok := s.loadServerPerm(c, permBackup)
	if !ok {
		return nil
	}
	if err := s.restoreBackup(srv, c.Param("name")); err != nil {
		return backupError(c, err)
	}
	s.logActivity(currentUser(c), actBackupRestore,
		fmt.Sprintf("backup %s di-restore ke server %q", c.Param("name"), srv.Name))
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) deleteBackupHandler(c echo.Context) error {
	srv, _, ok := s.loadServerPerm(c, permBackup)
	if !ok {
		return nil
	}
	archivePath, err := s.backupPath(srv.ID, c.Param("name"))
	if err != nil {
		return backupError(c, err)
	}
	s.backupMu.Lock()
	defer s.backupMu.Unlock()
	if err := os.Remove(archivePath); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return backupError(c, errBackupNotFound)
		}
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal menghapus backup"})
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}
