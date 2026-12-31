package server

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/jochris/gorvix/backend/internal/console"
	"github.com/jochris/gorvix/backend/internal/database"
	"github.com/jochris/gorvix/backend/internal/runtime"

	"github.com/labstack/echo/v4"
)

type serverView struct {
	database.Server
	Usage       *runtime.Usage `json:"usage,omitempty"`
	AccessRole  string         `json:"access_role"`
	Permissions []string       `json:"permissions"`
}

func (s *Server) syncDockerStatus(srv database.Server) database.Server {
	if srv.RuntimeMode != "docker" || srv.Status != database.StatusRunning {
		return srv
	}
	if runtime.DockerAvailable() && !runtime.DockerRunning(srv.ID) {
		_ = s.db.SetServerState(srv.ID, database.StatusStopped, 0)
		srv.Status = database.StatusStopped
		srv.PID = 0
	}
	return srv
}

func (s *Server) viewFor(user database.User, srv database.Server) serverView {
	srv = s.syncDockerStatus(srv)
	v := serverView{Server: srv, Permissions: []string{}}
	if access, ok, err := s.accessFor(user, srv); err == nil && ok {
		v.AccessRole = access.Role
		v.Permissions = access.Permissions
	}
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

func (s *Server) listServers(c echo.Context) error {
	servers, err := s.db.ListServersForUser(currentUser(c))
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat server"})
	}
	views := make([]serverView, 0, len(servers))
	for _, srv := range servers {
		views = append(views, s.viewFor(currentUser(c), srv))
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
	OwnerID         *int64            `json:"owner_id"`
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
	s.quotaMu.Lock()
	defer s.quotaMu.Unlock()
	owner := currentUser(c)
	if !isAdmin(owner) && req.OwnerID != nil && *req.OwnerID != owner.ID {
		return c.JSON(http.StatusForbidden,
			map[string]string{"error": "kamu hanya bisa membuat server untuk akunmu sendiri"})
	}
	if isAdmin(owner) && req.OwnerID != nil {
		target, err := s.db.GetUserByID(*req.OwnerID)
		if errors.Is(err, database.ErrNotFound) {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "owner tidak ditemukan"})
		}
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat owner"})
		}
		owner = target
	}
	e, err := s.getEggByName(req.Egg)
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
	if msg, err := s.checkQuota(owner, 1, memory, cpu, ""); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memeriksa kuota"})
	} else if msg != "" {
		return c.JSON(http.StatusForbidden, map[string]string{"error": msg})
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
		ID: id, UserID: owner.ID, Name: req.Name, Egg: e.Name, RuntimeMode: mode,
		Status: database.StatusStopped, StartupCommand: startup, Env: env,
		MemoryLimitMB: memory, CPULimitPercent: cpu, Port: port, Workdir: workdir,
	}
	if err := os.MkdirAll(workdir, 0o755); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal membuat folder server"})
	}
	if err := s.db.CreateServer(srv); err != nil {
		_ = os.RemoveAll(workdir)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal membuat server"})
	}
	created, _ := s.db.GetServer(id)
	detail := fmt.Sprintf("server %q dibuat (egg %s)", created.Name, created.Egg)
	if owner.ID != currentUser(c).ID {
		detail += " untuk " + owner.Email
	}
	s.logActivity(currentUser(c), actServerCreate, detail)
	return c.JSON(http.StatusCreated, map[string]any{"server": s.viewFor(currentUser(c), created)})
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

func (s *Server) checkQuota(owner database.User, addServers, memoryMB, cpuPercent int, excludeServerID string) (string, error) {
	count, usedMemory, usedCPU, err := s.db.OwnerUsage(owner.ID, excludeServerID)
	if err != nil {
		return "", err
	}
	over := func(limit, total int) bool {
		if limit == 0 && isAdmin(owner) {
			return false
		}
		return total > limit
	}
	if addServers > 0 && over(owner.MaxServers, count+addServers) {
		return fmt.Sprintf("kuota server terlampaui: maksimal %d server", owner.MaxServers), nil
	}
	if over(owner.MaxMemoryMB, usedMemory+memoryMB) {
		return fmt.Sprintf("kuota RAM terlampaui: maksimal %d MB", owner.MaxMemoryMB), nil
	}
	if over(owner.MaxCPUPercent, usedCPU+cpuPercent) {
		return fmt.Sprintf("kuota CPU terlampaui: maksimal %d%%", owner.MaxCPUPercent), nil
	}
	return "", nil
}

type patchServerRequest struct {
	Name            *string `json:"name"`
	StartupCommand  *string `json:"startup_command"`
	MemoryLimitMB   *int    `json:"memory_limit_mb"`
	CPULimitPercent *int    `json:"cpu_limit_percent"`
}

func (s *Server) patchServer(c echo.Context) error {
	srv, _, ok := s.loadServerManage(c)
	if !ok {
		return nil
	}
	var req patchServerRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
	}
	if req.Name == nil && req.StartupCommand == nil &&
		req.MemoryLimitMB == nil && req.CPULimitPercent == nil {
		return c.JSON(http.StatusBadRequest,
			map[string]string{"error": "tidak ada perubahan yang dikirim"})
	}
	name, startup := srv.Name, srv.StartupCommand
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
		if name == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "nama server wajib diisi"})
		}
	}
	if req.StartupCommand != nil {
		startup = strings.TrimSpace(*req.StartupCommand)
		if startup == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "startup command wajib diisi"})
		}
	}
	memory, cpu := srv.MemoryLimitMB, srv.CPULimitPercent
	if req.MemoryLimitMB != nil {
		if *req.MemoryLimitMB <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "memory_limit_mb harus lebih dari 0"})
		}
		memory = *req.MemoryLimitMB
	}
	if req.CPULimitPercent != nil {
		if *req.CPULimitPercent <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "cpu_limit_percent harus lebih dari 0"})
		}
		cpu = *req.CPULimitPercent
	}
	s.quotaMu.Lock()
	defer s.quotaMu.Unlock()
	fresh, err := s.db.GetServer(srv.ID)
	if err != nil {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "server tidak ditemukan"})
	}
	if user := currentUser(c); !isAdmin(user) && fresh.UserID != user.ID {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "server tidak ditemukan"})
	}
	if req.Name == nil {
		name = fresh.Name
	}
	if req.StartupCommand == nil {
		startup = fresh.StartupCommand
	}
	if req.MemoryLimitMB == nil {
		memory = fresh.MemoryLimitMB
	}
	if req.CPULimitPercent == nil {
		cpu = fresh.CPULimitPercent
	}
	if owner, err := s.db.GetUserByID(fresh.UserID); err == nil {
		if msg, err := s.checkQuota(owner, 0, memory, cpu, fresh.ID); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memeriksa kuota"})
		} else if msg != "" {
			return c.JSON(http.StatusForbidden, map[string]string{"error": msg})
		}
	} else if !errors.Is(err, database.ErrNotFound) {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memuat owner"})
	}
	if err := s.db.UpdateServerSettings(fresh.ID, name, startup, memory, cpu); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal memperbarui pengaturan server"})
	}
	updated, _ := s.db.GetServer(fresh.ID)
	s.logActivity(currentUser(c), actServerUpdate,
		fmt.Sprintf("pengaturan server %q diperbarui", updated.Name))
	return c.JSON(http.StatusOK, map[string]any{"server": s.viewFor(currentUser(c), updated)})
}

func (s *Server) getServer(c echo.Context) error {
	srv, ok := s.loadServer(c)
	if !ok {
		return nil
	}
	return c.JSON(http.StatusOK, map[string]any{"server": s.viewFor(currentUser(c), srv)})
}

func (s *Server) deleteServer(c echo.Context) error {
	srv, _, ok := s.loadServerManage(c)
	if !ok {
		return nil
	}
	_ = s.stopServer(srv)
	if err := s.db.DeleteServer(srv.ID); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "gagal menghapus server"})
	}
	_ = os.RemoveAll(srv.Workdir)
	_ = os.RemoveAll(s.backupDir(srv.ID))
	_ = os.RemoveAll(s.serverDatabaseDir(srv.ID))
	s.logActivity(currentUser(c), actServerDelete,
		fmt.Sprintf("server %q dihapus", srv.Name))
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) specFor(srv database.Server) runtime.Spec {
	image := ""
	if e, err := s.getEggByName(srv.Egg); err == nil {
		image = e.Image
	}
	return runtime.Spec{
		ID: srv.ID, Name: srv.Name, Image: image, Workdir: srv.Workdir,
		StartupCommand: srv.StartupCommand, Env: srv.Env,
		MemoryLimitMB: srv.MemoryLimitMB, CPULimitPercent: srv.CPULimitPercent,
		Port: srv.Port, ExistingPID: srv.PID,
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
	if errors.Is(err, runtime.ErrAlreadyRunning) && pid > 0 {
		_ = s.db.SetServerState(srv.ID, database.StatusRunning, pid)
		return err
	}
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
		if !s.runtime.Running(srv.ID) && srv.PID > 0 {
			_ = s.runtime.Reattach(s.specFor(srv), srv.PID)
		}
		_ = s.runtime.StopProcess(srv.ID)
	}
	return s.db.SetServerState(srv.ID, database.StatusStopped, 0)
}

func (s *Server) killServer(srv database.Server) error {
	if srv.RuntimeMode == "docker" {
		if err := runtime.KillDocker(srv.ID); err != nil && !errors.Is(err, runtime.ErrDockerUnavailable) {
			return err
		}
		s.console.Broadcast(srv.ID, console.Line{
			Stream: "system", Text: "[gorvix] server dihentikan paksa (docker)",
		})
	} else {
		if !s.runtime.Running(srv.ID) && srv.PID > 0 {
			_ = s.runtime.Reattach(s.specFor(srv), srv.PID)
		}
		_ = s.runtime.KillProcess(srv.ID)
	}
	return s.db.SetServerState(srv.ID, database.StatusStopped, 0)
}

func (s *Server) serverAction(action string) echo.HandlerFunc {
	perm := map[string]string{
		"start": permPowerStart, "stop": permPowerStop, "restart": permPowerRestart, "kill": permPowerStop,
	}[action]
	return func(c echo.Context) error {
		srv, _, ok := s.loadServerPerm(c, perm)
		if !ok {
			return nil
		}
		var err error

		switch action {
		case "start":
			srv = s.syncDockerStatus(srv)
			if srv.RuntimeMode == "docker" && runtime.DockerRunning(srv.ID) {
				_ = s.db.SetServerState(srv.ID, database.StatusRunning, 0)
				return c.JSON(http.StatusConflict, map[string]string{"error": "server sudah berjalan"})
			}
			if srv.RuntimeMode != "docker" && (srv.Status == database.StatusRunning || s.runtime.Running(srv.ID)) {
				if pid, ok := s.runtime.PID(srv.ID); ok {
					_ = s.db.SetServerState(srv.ID, database.StatusRunning, pid)
				}
				return c.JSON(http.StatusConflict, map[string]string{"error": "server sudah berjalan"})
			}
			err = s.startServer(srv)
		case "stop":
			err = s.stopServer(srv)
		case "kill":
			err = s.killServer(srv)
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
		act := map[string]string{
			"start": actServerStart, "stop": actServerStop, "restart": actServerRestart, "kill": actServerKill,
		}[action]
		verb := map[string]string{
			"start": "dinyalakan", "stop": "dimatikan", "restart": "di-restart", "kill": "dimatikan paksa",
		}[action]
		s.logActivity(currentUser(c), act,
			fmt.Sprintf("server %q %s", srv.Name, verb))
		return c.JSON(http.StatusOK, map[string]any{"server": s.viewFor(currentUser(c), updated)})
	}
}

func (s *Server) onProcessExit(id string, pid int, err error, intentional bool) {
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

func (s *Server) reconcile() {
	servers, err := s.db.ListServers()
	if err != nil {
		return
	}
	for _, srv := range servers {
		if srv.Status != database.StatusRunning {
			continue
		}
		if srv.RuntimeMode == "docker" {
			if runtime.DockerRunning(srv.ID) {
				continue
			}
			_ = s.db.SetServerState(srv.ID, database.StatusStopped, 0)
			continue
		}
		if srv.PID > 0 {
			if err := s.runtime.Reattach(s.specFor(srv), srv.PID); err == nil ||
				errors.Is(err, runtime.ErrAlreadyRunning) {
				continue
			}
		}
		_ = s.db.SetServerState(srv.ID, database.StatusStopped, 0)
	}
}
