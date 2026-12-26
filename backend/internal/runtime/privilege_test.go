package runtime

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jochris/gorvix/backend/internal/files"
	"github.com/jochris/gorvix/backend/internal/runuser"
)

func collectLines(t *testing.T, lines <-chan string, want []string) string {
	t.Helper()
	var got []string
	deadline := time.After(10 * time.Second)
	for {
		joined := strings.Join(got, "\n")
		complete := true
		for _, text := range want {
			if !strings.Contains(joined, text) {
				complete = false
			}
		}
		if complete {
			return joined
		}
		select {
		case line := <-lines:
			got = append(got, line)
		case <-deadline:
			t.Fatalf("lines missing %q, got:\n%s", want, joined)
		}
	}
}

func TestRootPanelDropsServerToNobody(t *testing.T) {
	if !runuser.PanelIsRoot() {
		t.Skip("panel bukan root")
	}
	if _, ok := prootBinary(); ok {
		t.Skip("proot tersedia, isolasi diuji di TestProotJailHidesOwnerProjects")
	}
	base := t.TempDir()
	secretDir := filepath.Join(base, "project-rahasia")
	if err := os.MkdirAll(secretDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(secretDir, "rahasia.txt"), []byte("rahasia"), 0o644); err != nil {
		t.Fatal(err)
	}
	workdir := filepath.Join(base, "data", "servers", "srv1")
	if err := os.MkdirAll(workdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workdir, "upload.txt"), []byte("isi upload"), 0o600); err != nil {
		t.Fatal(err)
	}
	lines := make(chan string, 64)
	m := NewManager(nil, func(id, stream, text string) { lines <- text })
	startup := "id -u; echo HOME=$HOME; echo USER=$USER; cat upload.txt; echo; " +
		"ls .. >/dev/null 2>&1; echo ls-parent:$?; " +
		"ls /root >/dev/null 2>&1; echo ls-root:$?; " +
		"cat ../../../project-rahasia/rahasia.txt >/dev/null 2>&1; echo cat-secret:$?; " +
		"touch dibuat.txt; stat -c %a dibuat.txt; sleep 30"
	spec := Spec{ID: "srv1", Name: "tes", Workdir: workdir, StartupCommand: startup, MemoryLimitMB: 512}
	pid, err := m.StartProcess(spec)
	if err != nil {
		t.Fatal(err)
	}
	identity := runuser.Nobody()
	joined := collectLines(t, lines, []string{
		strconv.Itoa(identity.UID),
		"HOME=" + workdir,
		"USER=" + identity.Username,
		"isi upload",
		"ls-parent:2",
		"ls-root:2",
		"cat-secret:1",
		"640",
	})
	if strings.Contains(joined, "\n0\n") {
		t.Fatalf("process still root:\n%s", joined)
	}
	if uid, ok := runuser.ProcessUID(pid); !ok || uid != identity.UID {
		t.Fatalf("pid uid=%d ok=%v want %d", uid, ok, identity.UID)
	}
	info, err := os.Stat(workdir)
	if err != nil {
		t.Fatal(err)
	}
	stat := info.Sys().(*syscall.Stat_t)
	if int(stat.Uid) != identity.UID || info.Mode().Perm() != 0o700 {
		t.Fatalf("workdir uid=%d mode=%o", stat.Uid, info.Mode().Perm())
	}
	if usage, ok := m.Usage("srv1"); !ok || usage.PID != pid {
		t.Fatalf("usage: %+v ok=%v", usage, ok)
	}
	manager := &files.Manager{Root: workdir}
	if _, err := manager.Upload("", "upload-baru.txt", strings.NewReader("baru")); err != nil {
		t.Fatal(err)
	}
	uploaded, err := os.Stat(filepath.Join(workdir, "upload-baru.txt"))
	if err != nil {
		t.Fatal(err)
	}
	uploadedStat := uploaded.Sys().(*syscall.Stat_t)
	if int(uploadedStat.Uid) != identity.UID {
		t.Fatalf("uploaded uid=%d", uploadedStat.Uid)
	}
	reattached := NewManager(nil, nil)
	if err := reattached.Reattach(spec, pid); err != nil {
		t.Fatalf("reattach nobody process: %v", err)
	}
	if err := reattached.StopProcess("srv1"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for m.Running("srv1") && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if m.Running("srv1") {
		t.Fatal("process still tracked after stop")
	}
	pid, err = m.StartProcess(spec)
	if err != nil {
		t.Fatalf("restart: %v", err)
	}
	if uid, ok := runuser.ProcessUID(pid); !ok || uid != identity.UID {
		t.Fatalf("restart uid=%d ok=%v", uid, ok)
	}
	if err := m.StopProcess("srv1"); err != nil {
		t.Fatal(err)
	}
}

func TestRootOrphanIsReplacedByNobodyProcess(t *testing.T) {
	if !runuser.PanelIsRoot() {
		t.Skip("panel bukan root")
	}
	workdir := t.TempDir()
	cmd := exec.Command("sh", "-c", "sleep 30", "gorvix-server-srv1")
	cmd.Dir = workdir
	cmd.Env = append(os.Environ(), "GORVIX_SERVER_ID=srv1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	oldPID := cmd.Process.Pid
	m := NewManager(nil, nil)
	spec := Spec{
		ID: "srv1", Workdir: workdir, StartupCommand: "sleep 30",
		ExistingPID: oldPID, MemoryLimitMB: 512,
	}
	pid, err := m.StartProcess(spec)
	if err != nil && !errors.Is(err, ErrAlreadyRunning) {
		t.Fatal(err)
	}
	if err != nil {
		t.Fatalf("root orphan was reattached instead of replaced: %v", err)
	}
	if pid == oldPID {
		t.Fatal("root orphan pid reused as tracked process")
	}
	if _, useProot := prootBinary(); useProot {
		if !isProotProcess(spec, pid) {
			t.Fatal("new process is not inside proot jail")
		}
	} else if uid, ok := runuser.ProcessUID(pid); !ok || uid != runuser.Nobody().UID {
		t.Fatalf("new uid=%d ok=%v", uid, ok)
	}
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	select {
	case <-waited:
	case <-time.After(3 * time.Second):
		t.Fatal("root orphan still alive")
	}
	if err := m.StopProcess("srv1"); err != nil {
		t.Fatal(err)
	}
}
