package server

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/jochris/gorvix/backend/internal/config"
	"github.com/jochris/gorvix/backend/internal/database"
	"github.com/jochris/gorvix/backend/internal/runtime"
	"github.com/jochris/gorvix/backend/internal/runuser"
)

func spawnPanelOrphan(t *testing.T, workdir, serverID string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("sh", "-c", "sleep 30", "gorvix-server-"+serverID)
	cmd.Dir = workdir
	cmd.Env = append(os.Environ(), "GORVIX_SERVER_ID="+serverID)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if runuser.PanelIsRoot() {
		_ = runuser.PrepareAncestors(workdir)
		_ = runuser.PrepareTree(workdir)
		cmd.SysProcAttr.Credential = runuser.Credential()
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Wait()
	})
	return cmd
}

func TestPanelRestartReattachesRunningServer(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{
		Addr:          ":0",
		DBPath:        filepath.Join(dir, "gorvix.db"),
		AdminEmail:    "admin@gorvix.local",
		AdminPassword: "gorvix-admin",
		ImagesDir:     filepath.Join(dir, "images"),
		DataDir:       filepath.Join(dir, "data"),
	}
	db, err := database.Open(cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.SeedAdmin(cfg.AdminEmail, cfg.AdminPassword); err != nil {
		t.Fatal(err)
	}
	admin, err := db.GetUserByEmail(cfg.AdminEmail)
	if err != nil {
		t.Fatal(err)
	}
	workdir := filepath.Join(dir, "data", "servers", "srv1")
	if err := os.MkdirAll(workdir, 0o755); err != nil {
		t.Fatal(err)
	}
	orphan := spawnPanelOrphan(t, workdir, "srv1")
	srv := database.Server{
		ID: "srv1", UserID: admin.ID, Name: "wa bot", Egg: "whatsapp-bot",
		RuntimeMode: "process", Status: database.StatusRunning,
		StartupCommand: "sleep 30", Env: map[string]string{},
		MemoryLimitMB: 512, CPULimitPercent: 100, Port: 20001,
		Workdir: workdir, PID: orphan.Process.Pid,
	}
	if err := db.CreateServer(srv); err != nil {
		t.Fatal(err)
	}
	deadWorkdir := filepath.Join(dir, "data", "servers", "srv2")
	if err := os.MkdirAll(deadWorkdir, 0o755); err != nil {
		t.Fatal(err)
	}
	dead := spawnPanelOrphan(t, deadWorkdir, "srv2")
	deadPID := dead.Process.Pid
	_ = syscall.Kill(-deadPID, syscall.SIGKILL)
	_ = dead.Wait()
	if err := db.CreateServer(database.Server{
		ID: "srv2", UserID: admin.ID, Name: "mati", Egg: "base",
		RuntimeMode: "process", Status: database.StatusRunning,
		StartupCommand: "sleep 30", Env: map[string]string{},
		MemoryLimitMB: 512, CPULimitPercent: 100, Port: 20002,
		Workdir: deadWorkdir, PID: deadPID,
	}); err != nil {
		t.Fatal(err)
	}

	panel := New(cfg, db)
	after, err := db.GetServer("srv1")
	if err != nil {
		t.Fatal(err)
	}
	if after.Status != database.StatusRunning || after.PID != orphan.Process.Pid {
		t.Fatalf("after restart: status=%s pid=%d", after.Status, after.PID)
	}
	if !panel.runtime.Running("srv1") || panel.runtime.CanCommand("srv1") {
		t.Fatal("reattached runtime state wrong")
	}
	if view := panel.viewFor(admin, after); view.Usage == nil ||
		view.Usage.PID != orphan.Process.Pid {
		t.Fatalf("usage view: %+v", view.Usage)
	}
	if err := panel.startServer(after); !errors.Is(err, runtime.ErrAlreadyRunning) {
		t.Fatalf("double start: %v", err)
	}
	if pid, ok := panel.runtime.PID("srv1"); !ok || pid != orphan.Process.Pid {
		t.Fatalf("tracked pid changed: %d ok=%v", pid, ok)
	}
	deadAfter, err := db.GetServer("srv2")
	if err != nil {
		t.Fatal(err)
	}
	if deadAfter.Status != database.StatusStopped || deadAfter.PID != 0 {
		t.Fatalf("dead server: status=%s pid=%d", deadAfter.Status, deadAfter.PID)
	}
	if err := panel.stopServer(after); err != nil {
		t.Fatal(err)
	}
	waited := make(chan error, 1)
	go func() { waited <- orphan.Wait() }()
	select {
	case <-waited:
	case <-time.After(3 * time.Second):
		t.Fatal("orphan still alive after stop")
	}
	stopped, err := db.GetServer("srv1")
	if err != nil {
		t.Fatal(err)
	}
	if stopped.Status != database.StatusStopped || stopped.PID != 0 {
		t.Fatalf("stopped server: status=%s pid=%d", stopped.Status, stopped.PID)
	}
}
