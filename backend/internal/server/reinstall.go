package server

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/jochris/gorvix/backend/internal/database"
	"github.com/jochris/gorvix/backend/internal/runtime"

	"github.com/labstack/echo/v4"
)

type reinstallServerRequest struct {
	Egg       string `json:"egg"`
	WipeFiles bool   `json:"wipe_files"`
}

func (s *Server) reinstallServer(c echo.Context) error {
	srv, _, ok := s.loadServerManage(c)
	if !ok {
		return nil
	}
	var req reinstallServerRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
	}
	req.Egg = strings.TrimSpace(req.Egg)
	if req.Egg == "" {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "egg wajib dipilih"})
	}
	e, err := s.getEggByName(req.Egg)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "egg tidak ditemukan"})
	}
	srv = s.syncDockerStatus(srv)
	running := srv.Status == database.StatusRunning || s.runtime.Running(srv.ID)
	if srv.RuntimeMode == "docker" && runtime.DockerRunning(srv.ID) {
		running = true
	}
	if running {
		return c.JSON(http.StatusConflict,
			map[string]string{"error": "server harus berhenti dulu sebelum reinstall"})
	}
	if srv.RuntimeMode == "docker" {
		if err := runtime.RemoveDocker(srv.ID); err != nil &&
			!errors.Is(err, runtime.ErrDockerUnavailable) {
			return c.JSON(http.StatusInternalServerError,
				map[string]string{"error": "gagal membuang container lama"})
		}
	}
	if req.WipeFiles {
		if err := wipeServerFiles(srv.Workdir); err != nil {
			return c.JSON(http.StatusInternalServerError,
				map[string]string{"error": "gagal menghapus file server"})
		}
	} else if err := os.MkdirAll(srv.Workdir, 0o755); err != nil {
		return c.JSON(http.StatusInternalServerError,
			map[string]string{"error": "gagal menyiapkan folder server"})
	}
	env := map[string]string{}
	for k, v := range e.Env {
		env[k] = v
	}
	oldEgg := srv.Egg
	if err := s.db.UpdateServerEgg(srv.ID, e.Name, e.StartupCommand, env); err != nil {
		return c.JSON(http.StatusInternalServerError,
			map[string]string{"error": "gagal reinstall server"})
	}
	updated, _ := s.db.GetServer(srv.ID)
	fileNote := "file disimpan"
	if req.WipeFiles {
		fileNote = "file dihapus bersih"
	}
	s.logActivity(currentUser(c), actServerReinstall,
		fmt.Sprintf("server %q di-reinstall dari egg %s ke egg %s, %s",
			updated.Name, oldEgg, e.Name, fileNote))
	return c.JSON(http.StatusOK, map[string]any{"server": s.viewFor(currentUser(c), updated)})
}

func wipeServerFiles(workdir string) error {
	abs, err := filepath.Abs(workdir)
	if err != nil {
		return err
	}
	if abs == string(filepath.Separator) || filepath.Base(filepath.Dir(abs)) != "servers" {
		return errors.New("folder server tidak aman")
	}
	entries, err := os.ReadDir(abs)
	if errors.Is(err, os.ErrNotExist) {
		return os.MkdirAll(abs, 0o755)
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(abs, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}
