package server

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/jochris/gorvix/backend/internal/console"
	"github.com/jochris/gorvix/backend/internal/database"
	"github.com/jochris/gorvix/backend/internal/egg"
	"github.com/jochris/gorvix/backend/internal/runtime"

	"github.com/labstack/echo/v4"
)

// serverView is a server row plus live usage when running.
type serverView struct {
	database.Server
	Usage *runtime.Usage `json:"usage,omitempty"`
}

func (s *Server) view(srv database.Server) serverView {
	v := serverView{Server: srv}
	if srv.Status == database.StatusRunning {
		var u runtime.Usage
		var ok bool
		if srv.RuntimeMode == "docker" {
			u, ok = runtime.DockerUsage(srv.ID)
		} else {
			u, ok = s.runtime.Usage(srv.ID)
		}
		if ok {
			v.Usage = &u
		}
	}
	return v
}

func (s *Server) runtimeInfo(c echo.Context) error {
	return c.JSON(http.StatusOK, map[string]any{
		"docker_available":  runtime.DockerAvailable(),
		"process_available": true,
	})
}

func (s *Server) getEgg(c echo.Context) error {
	e, err := egg.Get(s.cfg.ImagesDir, c.Param("name"))
	if errors.Is(err, egg.ErrNotFound) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "egg tidak ditemukan"})
	}
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat egg"})
	}
	return c.JSON(http.StatusOK, map[string]any{"egg": e})
}

func (s *Server) listServers(c echo.Context) error {
	servers, err := s.db.ListServers()
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat server"})
	}
	views := make([]serverView, 0, len(servers))
	for _, srv := range servers {
		views = append(views, s.view(srv))
	}
	return c.JSON(http.StatusOK, map[string]any{"servers": views})
}

type createServerRequest struct {
	Name            string            `json:"name"`
	Egg             string            `json:"egg"`
	RuntimeMode     string            `json:"runtime_mode"`
	StartupCommand  string            `json:"startup_command"`
	Env             map[string]string `json:"env"`
	MemoryLimitMB   int               `json:"memory_limit_mb"`
	CPULimitPercent int               `json:"cpu_limit_percent"`
	Port            int               `json:"port"`
}

func (s *Server) createServer(c echo.Context) error {
	var req createServerRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "nama server wajib diisi"})
	}
	e, err := egg.Get(s.cfg.ImagesDir, req.Egg)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "egg tidak ditemukan"})
	}
	mode := req.RuntimeMode
	if mode == "" {
		mode = "process"
	}
	if mode != "process" && mode != "docker" {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "runtime_mode harus process atau docker"})
	}
	startup := strings.TrimSpace(req.StartupCommand)
	if startup == "" {
		startup = e.StartupCommand
	}
	memory := req.MemoryLimitMB
	if memory <= 0 {
		memory = 512
	}
	cpu := req.CPULimitPercent
	if cpu <= 0 {
		cpu = 100
	}
	port := req.Port
	if port < 0 || port > 65535 {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "port tidak valid"})
	}
	if port == 0 {
		port, err = s.allocatePort()
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal mengalokasikan port"})
		}
	} else if used, _ := s.db.PortInUse(port); used {
		return c.JSON(http.StatusConflict, map[string]string{"error": "port sudah dipakai server lain"})
	}

	id := newServerID()
	env := map[string]string{}
	for k, v := range e.Env {
		env[k] = v
	}
	for k, v := range req.Env {
		env[k] = v
	}
	workdir := filepath.Join(s.cfg.DataDir, "servers", id)
	if abs, err := filepath.Abs(workdir); err == nil {
		workdir = abs
	}
	srv := database.Server{
		ID: id, Name: req.Name, Egg: e.Name, RuntimeMode: mode,
		Status: database.StatusStopped, StartupCommand: startup, Env: env,
		MemoryLimitMB: memory, CPULimitPercent: cpu, Port: port, Workdir: workdir,
	}
	if err := os.MkdirAll(workdir, 0o755); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal membuat folder server"})
	}
	if err := s.db.CreateServer(srv); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal membuat server"})
	}
	created, _ := s.db.GetServer(id)
	return c.JSON(http.StatusCreated, map[string]any{"server": s.view(created)})
}

func (s *Server) allocatePort() (int, error) {
	for port := 20000; port < 21000; port++ {
		used, err := s.db.PortInUse(port)
		if err != nil {
			return 0, err
		}
		if !used {
			return port, nil
		}
	}
	return 0, errors.New("no free port")
}

func newServerID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Server) getServer(c echo.Context) error {
	srv, err := s.db.GetServer(c.Param("id"))
	if errors.Is(err, database.ErrNotFound) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "server tidak ditemukan"})
	}
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat server"})
	}
	return c.JSON(http.StatusOK, map[string]any{"server": s.view(srv)})
}

func (s *Server) deleteServer(c echo.Context) error {
	srv, err := s.db.GetServer(c.Param("id"))
	if errors.Is(err, database.ErrNotFound) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "server tidak ditemukan"})
	}
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat server"})
	}
	_ = s.stopServer(srv)
	if err := s.db.DeleteServer(srv.ID); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal menghapus server"})
	}
	_ = os.RemoveAll(srv.Workdir)
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) specFor(srv database.Server) runtime.Spec {
	image := ""
	if e, err := egg.Get(s.cfg.ImagesDir, srv.Egg); err == nil {
		image = e.Image
	}
	return runtime.Spec{
		ID: srv.ID, Name: srv.Name, Image: image, Workdir: srv.Workdir,
		StartupCommand: srv.StartupCommand, Env: srv.Env,
		MemoryLimitMB: srv.MemoryLimitMB, CPULimitPercent: srv.CPULimitPercent,
		Port: srv.Port,
	}
}

func (s *Server) startServer(srv database.Server) error {
	if srv.RuntimeMode == "docker" {
		if err := runtime.StartDocker(s.specFor(srv)); err != nil {
			return err
		}
		s.console.Broadcast(srv.ID, console.Line{
			Stream: "system", Text: "[gorvix] server dimulai (docker)",
		})
		return s.db.SetServerState(srv.ID, database.StatusRunning, 0)
	}
	pid, err := s.runtime.StartProcess(s.specFor(srv))
	if err != nil {
		return err
	}
	return s.db.SetServerState(srv.ID, database.StatusRunning, pid)
}

func (s *Server) stopServer(srv database.Server) error {
	if srv.RuntimeMode == "docker" {
		if err := runtime.StopDocker(srv.ID); err != nil && !errors.Is(err, runtime.ErrDockerUnavailable) {
			return err
		}
		s.console.Broadcast(srv.ID, console.Line{
			Stream: "system", Text: "[gorvix] server dihentikan (docker)",
		})
	} else {
		_ = s.runtime.StopProcess(srv.ID)
	}
	return s.db.SetServerState(srv.ID, database.StatusStopped, 0)
}

func (s *Server) serverAction(action string) echo.HandlerFunc {
	return func(c echo.Context) error {
		srv, err := s.db.GetServer(c.Param("id"))
		if errors.Is(err, database.ErrNotFound) {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "server tidak ditemukan"})
		}
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat server"})
		}

		switch action {
		case "start":
			if srv.Status == database.StatusRunning {
				return c.JSON(http.StatusConflict, map[string]string{"error": "server sudah berjalan"})
			}
			err = s.startServer(srv)
		case "stop":
			err = s.stopServer(srv)
		case "restart":
			if err := s.stopServer(srv); err != nil {
				return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			}
			srv.Status = database.StatusStopped
			err = s.startServer(srv)
		}
		if errors.Is(err, runtime.ErrDockerUnavailable) {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		}
		if errors.Is(err, runtime.ErrAlreadyRunning) {
			return c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
		}
		if err != nil {
			_ = s.db.SetServerState(srv.ID, database.StatusError, 0)
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		updated, _ := s.db.GetServer(srv.ID)
		return c.JSON(http.StatusOK, map[string]any{"server": s.view(updated)})
	}
}

// onProcessExit syncs DB status when a process-mode server dies.
func (s *Server) onProcessExit(id string, pid int, err error, intentional bool) {
	// A fast restart may already have stored a new pid; the old process
	// exiting must not overwrite the new run's status.
	if srv, getErr := s.db.GetServer(id); getErr == nil &&
		srv.Status == database.StatusRunning && srv.PID != 0 && srv.PID != pid {
		return
	}
	status := database.StatusStopped
	if err != nil && !intentional {
		status = database.StatusError
	}
	_ = s.db.SetServerState(id, status, 0)
}

// reconcile marks servers left "running" by a previous backend as stopped
// (process mode) unless their container is actually up (docker mode).
func (s *Server) reconcile() {
	servers, err := s.db.ListServers()
	if err != nil {
		return
	}
	for _, srv := range servers {
		if srv.Status != database.StatusRunning {
			continue
		}
		if srv.RuntimeMode == "docker" && runtime.DockerRunning(srv.ID) {
			continue
		}
		_ = s.db.SetServerState(srv.ID, database.StatusStopped, 0)
	}
}
