package runtime

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jochris/gorvix/backend/internal/runuser"
)

var ErrProcessMismatch = errors.New("proses lama tidak ditemukan atau tidak cocok")

type procIdentity struct {
	state     string
	pgid      int
	startTick uint64
}

func readIdentity(pid int) (procIdentity, bool) {
	raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return procIdentity{}, false
	}
	s := string(raw)
	idx := strings.LastIndex(s, ")")
	if idx < 0 {
		return procIdentity{}, false
	}
	fields := strings.Fields(s[idx+1:])
	if len(fields) < 20 {
		return procIdentity{}, false
	}
	pgid, err := strconv.Atoi(fields[2])
	if err != nil {
		return procIdentity{}, false
	}
	startTick, _ := strconv.ParseUint(fields[19], 10, 64)
	return procIdentity{state: fields[0], pgid: pgid, startTick: startTick}, true
}

func samePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(a); err == nil {
		a = resolved
	}
	if resolved, err := filepath.EvalSymlinks(b); err == nil {
		b = resolved
	}
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return absA == absB
}

func processMatches(spec Spec, pid int) bool {
	if runuser.PanelIsRoot() {
		uid, ok := runuser.ProcessUID(pid)
		if !ok {
			return false
		}
		if uid != runuser.Nobody().UID && !isProotProcess(spec, pid) {
			return false
		}
	}
	return processMatchesAnyUser(spec, pid)
}

func processMatchesAnyUser(spec Spec, pid int) bool {
	if pid <= 1 || pid == os.Getpid() {
		return false
	}
	identity, ok := readIdentity(pid)
	if !ok || identity.state == "Z" || identity.state == "X" || identity.state == "x" {
		return false
	}
	if identity.pgid != pid {
		return false
	}
	if err := syscall.Kill(pid, 0); err != nil && !errors.Is(err, syscall.EPERM) {
		return false
	}
	cwd, cwdErr := os.Readlink(filepath.Join("/proc", strconv.Itoa(pid), "cwd"))
	if cwdErr == nil && !samePath(cwd, spec.Workdir) {
		return false
	}
	environ, envErr := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "environ"))
	if envErr == nil {
		want := "GORVIX_SERVER_ID=" + spec.ID
		for _, entry := range strings.Split(string(environ), "\x00") {
			if entry == want {
				return cwdErr == nil
			}
		}
		return false
	}
	cmdline, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cmdline"))
	if err != nil {
		return false
	}
	joined := strings.ReplaceAll(strings.Trim(string(cmdline), "\x00"), "\x00", " ")
	return strings.Contains(joined, "gorvix-server-"+spec.ID)
}

func processStartedAt(pid int) time.Time {
	identity, ok := readIdentity(pid)
	if !ok || identity.startTick == 0 {
		return time.Now()
	}
	raw, err := os.ReadFile("/proc/stat")
	if err != nil {
		return time.Now()
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(line, "btime ") {
			continue
		}
		boot, err := strconv.ParseInt(strings.Fields(line)[1], 10, 64)
		if err != nil {
			return time.Now()
		}
		started := time.Unix(boot, 0).Add(time.Duration(identity.startTick) * time.Second / 100)
		if started.After(time.Now()) {
			return time.Now()
		}
		return started
	}
	return time.Now()
}

func (m *Manager) PID(id string) (int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.procs[id]
	if !ok {
		return 0, false
	}
	return p.pid, true
}

func (m *Manager) CanCommand(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.procs[id]
	return ok && p.stdin != nil
}

func (m *Manager) Reattach(spec Spec, pid int) error {
	m.mu.Lock()
	if _, ok := m.procs[spec.ID]; ok || m.starting[spec.ID] {
		m.mu.Unlock()
		return ErrAlreadyRunning
	}
	m.mu.Unlock()
	matched := false
	for attempt := 0; attempt < 20; attempt++ {
		if runuser.PanelIsRoot() && processMatchesAnyUser(spec, pid) && !isProotProcess(spec, pid) {
			if uid, ok := runuser.ProcessUID(pid); ok && uid == 0 {
				terminateProcessGroup(pid)
				return ErrProcessMismatch
			}
		}
		if processMatches(spec, pid) {
			matched = true
			break
		}
		if _, alive := readIdentity(pid); !alive {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !matched {
		return ErrProcessMismatch
	}
	var logFile *os.File
	if f, err := os.OpenFile(filepath.Join(spec.Workdir, ".gorvix.log"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
		logFile = f
	}
	p := &proc{
		pid:        pid,
		startedAt:  processStartedAt(pid),
		reattached: true,
		logFile:    logFile,
		done:       make(chan struct{}),
	}
	m.mu.Lock()
	if _, ok := m.procs[spec.ID]; ok || m.starting[spec.ID] {
		m.mu.Unlock()
		if logFile != nil {
			logFile.Close()
		}
		return ErrAlreadyRunning
	}
	m.procs[spec.ID] = p
	m.mu.Unlock()
	m.emit(spec.ID, p, "system",
		fmt.Sprintf("[gorvix] panel restart, proses lama pid %d terhubung lagi, log lama tetap tampil, stdin tidak tersedia sampai server di-restart", pid))
	var offset int64
	if info, err := os.Stat(filepath.Join(spec.Workdir, ".gorvix.log")); err == nil {
		offset = info.Size()
	}
	go m.tailLog(spec, p, offset)
	go m.watchReattached(spec, p)
	return nil
}

func (m *Manager) tailLog(spec Spec, p *proc, offset int64) {
	path := filepath.Join(spec.Workdir, ".gorvix.log")
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	var pending string
	buf := make([]byte, 32<<10)
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-p.done:
			return
		case <-ticker.C:
		}
		info, err := f.Stat()
		if err != nil {
			continue
		}
		if info.Size() < offset {
			offset = 0
			pending = ""
		}
		for offset < info.Size() {
			n, err := f.ReadAt(buf, offset)
			if n <= 0 {
				break
			}
			offset += int64(n)
			pending += string(buf[:n])
			for {
				idx := strings.IndexByte(pending, '\n')
				if idx < 0 {
					break
				}
				line := strings.TrimSuffix(pending[:idx], "\r")
				pending = pending[idx+1:]
				if m.onLine != nil {
					m.onLine(spec.ID, "stdout", line)
				}
			}
			if err != nil {
				break
			}
		}
	}
}

func (m *Manager) watchReattached(spec Spec, p *proc) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	overLimit := 0
	samples := 0
	for range ticker.C {
		if !processMatches(spec, p.pid) {
			m.finishReattached(spec, p)
			return
		}
		samples++
		if spec.MemoryLimitMB <= 0 || samples%4 != 0 {
			continue
		}
		usage := sampleGroup(p.pid)
		if usage.MemoryMB > float64(spec.MemoryLimitMB) {
			overLimit++
			if overLimit >= 2 {
				m.emit(spec.ID, p, "system",
					fmt.Sprintf("[gorvix] RAM %.0f MB melewati limit %d MB, server dimatikan",
						usage.MemoryMB, spec.MemoryLimitMB))
				_ = syscall.Kill(-p.pid, syscall.SIGKILL)
			}
		} else {
			overLimit = 0
		}
	}
}

func (m *Manager) finishReattached(spec Spec, p *proc) {
	m.mu.Lock()
	if m.procs[spec.ID] != p {
		m.mu.Unlock()
		return
	}
	delete(m.procs, spec.ID)
	intentional := p.intentional
	m.mu.Unlock()
	time.Sleep(400 * time.Millisecond)
	close(p.done)
	m.emit(spec.ID, p, "system",
		fmt.Sprintf("[gorvix] exit %s: proses lama berakhir", time.Now().Format(time.RFC3339)))
	if p.logFile != nil {
		p.logFile.Close()
	}
	if m.onExit != nil {
		var err error
		if !intentional {
			err = errors.New("proses lama berakhir")
		}
		m.onExit(spec.ID, p.pid, err, intentional)
	}
}

func terminateProcessGroup(pid int) {
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if identity, alive := readIdentity(pid); !alive || identity.state == "Z" {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	for i := 0; i < 50; i++ {
		if identity, alive := readIdentity(pid); !alive || identity.state == "Z" {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}
