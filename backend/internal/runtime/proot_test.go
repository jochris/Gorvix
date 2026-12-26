package runtime

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jochris/gorvix/backend/internal/runuser"
)

func TestProotArgsNeverBindOwnerPaths(t *testing.T) {
	spec := Spec{ID: "srv1", Workdir: "/root/data/servers/srv1"}
	joined := strings.Join(prootArgs(spec, jailRoot(spec)), " ")
	for _, forbidden := range []string{"-b /root:", "-b /root ", "/root/gorvix", "/root/data:"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("owner path bound in args: %s", joined)
		}
	}
	for _, want := range []string{
		"/root/data/servers/srv1:/home/server",
		"-w /home/server",
		"-b /usr:/usr",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in args: %s", want, joined)
		}
	}
}

func TestProotJailHidesOwnerProjects(t *testing.T) {
	if _, ok := prootBinary(); !ok {
		t.Skip("proot tidak tersedia")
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
	if err := os.WriteFile(filepath.Join(workdir, "upload.txt"), []byte("isi upload"), 0o644); err != nil {
		t.Fatal(err)
	}
	lines := make(chan string, 128)
	m := NewManager(nil, func(id, stream, text string) {
		if stream != "system" {
			lines <- text
		}
	})
	startup := "pwd; echo HOME=$HOME; id -u; cat upload.txt; echo; " +
		"echo ls-root-start; ls /root; echo ls-root-end; " +
		"echo ls-parent-start; ls ..; echo ls-parent-end; " +
		"cat " + filepath.Join(secretDir, "rahasia.txt") + " >/dev/null 2>&1; echo cat-secret:$?; " +
		"ls /proc; echo proc-end; " +
		"touch dibuat.txt && echo touch-ok; " +
		"read baris; echo stdin:$baris; sleep 30"
	spec := Spec{ID: "srv1", Name: "tes", Workdir: workdir, StartupCommand: startup, MemoryLimitMB: 512}
	pid, err := m.StartProcess(spec)
	if err != nil {
		t.Fatal(err)
	}
	identity := runuser.Nobody()
	joined := collectLines(t, lines, []string{
		"/home/server",
		"HOME=/home/server",
		strconv.Itoa(identity.UID),
		"isi upload",
		"ls-root-end",
		"ls-parent-end",
		"cat-secret:1",
		"proc-end",
		"touch-ok",
	})
	if strings.Contains(joined, "project-rahasia") || strings.Contains(joined, "rahasia.txt") {
		t.Fatalf("owner project leaked:\n%s", joined)
	}
	statDeadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(workdir, "dibuat.txt")); err == nil {
			break
		} else if time.Now().After(statDeadline) {
			t.Fatal(err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if usage, ok := m.Usage("srv1"); !ok || usage.PID != pid || usage.MemoryMB <= 0 {
		t.Fatalf("usage: %+v ok=%v", usage, ok)
	}
	if err := m.SendCommand("srv1", "halo"); err != nil {
		t.Fatal(err)
	}
	collectLines(t, lines, []string{"stdin:halo"})
	reattached := NewManager(nil, nil)
	if err := reattached.Reattach(spec, pid); err != nil {
		t.Fatalf("reattach proot process: %v", err)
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
}
