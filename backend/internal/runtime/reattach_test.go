package runtime

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/jochris/gorvix/backend/internal/runuser"
)

func spawnOrphan(t *testing.T, workdir, serverID string) *exec.Cmd {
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

func TestReattachMatchingProcess(t *testing.T) {
	workdir := t.TempDir()
	orphan := spawnOrphan(t, workdir, "srv1")
	lines := make(chan string, 16)
	exits := make(chan int, 1)
	m := NewManager(func(id string, pid int, err error, intentional bool) {
		exits <- pid
	}, func(id, stream, text string) {
		lines <- text
	})
	spec := Spec{ID: "srv1", Workdir: workdir, StartupCommand: "sleep 30", MemoryLimitMB: 512}
	if err := m.Reattach(spec, orphan.Process.Pid); err != nil {
		t.Fatalf("reattach: %v", err)
	}
	if !m.Running("srv1") {
		t.Fatal("reattached process not running")
	}
	if usage, ok := m.Usage("srv1"); !ok || usage.PID != orphan.Process.Pid {
		t.Fatalf("usage: %+v ok=%v", usage, ok)
	}
	if m.CanCommand("srv1") {
		t.Fatal("reattached process must not claim stdin")
	}
	if err := m.SendCommand("srv1", "halo"); !errors.Is(err, ErrStdinUnavailable) {
		t.Fatalf("send command: %v", err)
	}
	spec.ExistingPID = orphan.Process.Pid
	if pid, err := m.StartProcess(spec); pid != orphan.Process.Pid ||
		!errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("double start guard: pid=%d err=%v", pid, err)
	}
	f, err := os.OpenFile(filepath.Join(workdir, ".gorvix.log"),
		os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("baris dari proses lama\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	deadline := time.After(3 * time.Second)
	found := false
	for !found {
		select {
		case line := <-lines:
			found = line == "baris dari proses lama"
		case <-deadline:
			t.Fatal("log tail line not received")
		}
	}
	if err := syscall.Kill(-orphan.Process.Pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	select {
	case pid := <-exits:
		if pid != orphan.Process.Pid {
			t.Fatalf("exit pid=%d", pid)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("exit not detected")
	}
	if m.Running("srv1") {
		t.Fatal("process still tracked after exit")
	}
}

func TestReattachMismatchAndDead(t *testing.T) {
	workdir := t.TempDir()
	orphan := spawnOrphan(t, workdir, "lain")
	m := NewManager(nil, nil)
	spec := Spec{ID: "srv1", Workdir: workdir, StartupCommand: "sleep 30"}
	if err := m.Reattach(spec, orphan.Process.Pid); !errors.Is(err, ErrProcessMismatch) {
		t.Fatalf("mismatch reattach: %v", err)
	}
	if err := syscall.Kill(orphan.Process.Pid, 0); err != nil {
		t.Fatalf("mismatched process was touched: %v", err)
	}
	dead := spawnOrphan(t, workdir, "srv1")
	deadPID := dead.Process.Pid
	_ = syscall.Kill(-deadPID, syscall.SIGKILL)
	_ = dead.Wait()
	if err := m.Reattach(spec, deadPID); !errors.Is(err, ErrProcessMismatch) {
		t.Fatalf("dead reattach: %v", err)
	}
}
