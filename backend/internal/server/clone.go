package server

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/jochris/gorvix/backend/internal/database"

	"github.com/labstack/echo/v4"
)

type cloneServerRequest struct {
	Name string `json:"name"`
}

func (s *Server) cloneServerHandler(c echo.Context) error {
	src, _, ok := s.loadServerManage(c)
	if !ok {
		return nil
	}
	var req cloneServerRequest
	if c.Request().ContentLength != 0 {
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
		}
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = src.Name + " salinan"
	}

	s.quotaMu.Lock()
	defer s.quotaMu.Unlock()

	fresh, err := s.db.GetServer(src.ID)
	if err != nil {
		return serverNotFound(c)
	}
	if user := currentUser(c); !isAdmin(user) && fresh.UserID != user.ID {
		return serverNotFound(c)
	}
	src = fresh

	owner, err := s.db.GetUserByID(src.UserID)
	if errors.Is(err, database.ErrNotFound) {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "owner server tidak ditemukan"})
	}
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat owner"})
	}
	if msg, err := s.checkQuota(owner, 1, src.MemoryLimitMB, src.CPULimitPercent, ""); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memeriksa kuota"})
	} else if msg != "" {
		return c.JSON(http.StatusForbidden, map[string]string{"error": msg})
	}
	port, err := s.allocatePort()
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal mengalokasikan port"})
	}

	id := newServerID()
	for {
		if _, err := s.db.GetServer(id); errors.Is(err, database.ErrNotFound) {
			break
		} else if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal membuat server"})
		}
		id = newServerID()
	}
	workdir := filepath.Join(s.cfg.DataDir, "servers", id)
	if abs, err := filepath.Abs(workdir); err == nil {
		workdir = abs
	}
	env := make(map[string]string, len(src.Env))
	for k, v := range src.Env {
		env[k] = v
	}
	clone := database.Server{
		ID: id, UserID: src.UserID, Name: name, Egg: src.Egg,
		RuntimeMode: src.RuntimeMode, Status: database.StatusStopped,
		StartupCommand: src.StartupCommand, Env: env,
		MemoryLimitMB: src.MemoryLimitMB, CPULimitPercent: src.CPULimitPercent,
		Port: port, Workdir: workdir,
	}
	if err := copyWorkdir(src.Workdir, workdir); err != nil {
		_ = os.RemoveAll(workdir)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal menyalin folder server"})
	}
	if err := s.db.CreateServer(clone); err != nil {
		_ = os.RemoveAll(workdir)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal membuat server"})
	}
	created, _ := s.db.GetServer(id)
	s.logActivity(currentUser(c), actServerClone,
		fmt.Sprintf("server %q disalin jadi %q", src.Name, created.Name))
	return c.JSON(http.StatusCreated, map[string]any{"server": s.viewFor(currentUser(c), created)})
}

func copyWorkdir(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(src); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if rel == ".gorvix.log" || rel == ".gorvix-tmp" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			return os.MkdirAll(target, info.Mode().Perm())
		}
		if !d.Type().IsRegular() {
			return nil
		}
		return copyFile(path, target)
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
