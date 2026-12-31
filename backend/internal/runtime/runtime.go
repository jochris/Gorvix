package runtime

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jochris/gorvix/backend/internal/runuser"
)

var ErrDockerUnavailable = errors.New("Docker tidak tersedia di host ini")

var ErrAlreadyRunning = errors.New("server sudah berjalan")

var ErrNotRunning = errors.New("server tidak berjalan, command tidak bisa dikirim")

var ErrStdinUnavailable = errors.New("stdin server tidak tersedia, restart server dulu biar bisa terima command")

type Spec struct {
	ID              string
	Name            string
	Image           string
	Workdir         string
	StartupCommand  string
	Env             map[string]string
	MemoryLimitMB   int
	CPULimitPercent int
	Port            int
	ExistingPID     int
}

type Usage struct {
	PID            int     `json:"pid"`
	MemoryMB       float64 `json:"memory_mb"`
	CPUPercent     float64 `json:"cpu_percent"`
	UptimeSeconds  int64   `json:"uptime_seconds"`
	NetworkRxBytes uint64  `json:"network_rx_bytes"`
	NetworkTxBytes uint64  `json:"network_tx_bytes"`
}

type ExitFunc func(id string, pid int, err error, intentional bool)

type LineFunc func(id, stream, text string)

type proc struct {
	cmd         *exec.Cmd
	pid         int
	startedAt   time.Time
	intentional bool
	reattached  bool
	done        chan struct{}
	logFile     *os.File
	logMu       sync.Mutex
	stdin       io.WriteCloser
	stdinMu     sync.Mutex
	scanWG      sync.WaitGroup
	lastCPU     uint64
	lastSample  time.Time
	cpuPercent  float64
}

type Manager struct {
	mu       sync.Mutex
	procs    map[string]*proc
	starting map[string]bool
	onExit   ExitFunc
	onLine   LineFunc
}

func NewManager(onExit ExitFunc, onLine LineFunc) *Manager {
	return &Manager{procs: map[string]*proc{}, starting: map[string]bool{}, onExit: onExit, onLine: onLine}
}

func (m *Manager) Running(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.procs[id]
	return ok
}

func (m *Manager) emit(id string, p *proc, stream, text string) {
	if p.logFile != nil {
		p.logMu.Lock()
		fmt.Fprintln(p.logFile, text)
		p.logMu.Unlock()
	}
	if m.onLine != nil {
		m.onLine(id, stream, text)
	}
}

func (m *Manager) StartProcess(spec Spec) (int, error) {
	m.mu.Lock()
	if tracked, ok := m.procs[spec.ID]; ok {
		m.mu.Unlock()
		return tracked.pid, ErrAlreadyRunning
	}
	if m.starting[spec.ID] {
		m.mu.Unlock()
		return 0, ErrAlreadyRunning
	}
	m.mu.Unlock()
	if spec.ExistingPID > 0 {
		if err := m.Reattach(spec, spec.ExistingPID); err == nil {
			return spec.ExistingPID, ErrAlreadyRunning
		} else if errors.Is(err, ErrAlreadyRunning) {
			return spec.ExistingPID, err
		}
	}
	m.mu.Lock()
	if _, ok := m.procs[spec.ID]; ok || m.starting[spec.ID] {
		m.mu.Unlock()
		return 0, ErrAlreadyRunning
	}
	m.starting[spec.ID] = true
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.starting, spec.ID)
		m.mu.Unlock()
	}()

	if err := os.MkdirAll(spec.Workdir, 0o755); err != nil {
		return 0, fmt.Errorf("runtime: create workdir: %w", err)
	}
	prootPath, useProot := prootBinary()
	var jail string
	if useProot {
		tmpDir := filepath.Join(spec.Workdir, ".gorvix-tmp")
		if err := os.MkdirAll(tmpDir, 0o700); err != nil {
			return 0, fmt.Errorf("runtime: create tmp dir: %w", err)
		}
		var err error
		jail, err = prepareJail(spec)
		if err != nil {
			return 0, err
		}
	} else if runuser.PanelIsRoot() {
		if err := runuser.PrepareAncestors(spec.Workdir); err != nil {
			return 0, fmt.Errorf("runtime: secure parent directories: %w", err)
		}
		if err := runuser.PrepareTree(spec.Workdir); err != nil {
			return 0, fmt.Errorf("runtime: secure workdir: %w", err)
		}
		tmpDir := filepath.Join(spec.Workdir, ".gorvix-tmp")
		if err := os.MkdirAll(tmpDir, 0o700); err != nil {
			return 0, fmt.Errorf("runtime: create tmp dir: %w", err)
		}
		if err := runuser.PreparePath(tmpDir); err != nil {
			return 0, fmt.Errorf("runtime: secure tmp dir: %w", err)
		}
	}
	logFile, err := os.OpenFile(filepath.Join(spec.Workdir, ".gorvix.log"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, fmt.Errorf("runtime: open log: %w", err)
	}
	p := &proc{startedAt: time.Now(), logFile: logFile, done: make(chan struct{})}
	m.emit(spec.ID, p, "system",
		fmt.Sprintf("[gorvix] start %s: %s", time.Now().Format(time.RFC3339), spec.StartupCommand))

	wrapper := "exec sh -c \"$0\" \"gorvix-server-" + spec.ID + "\""
	if runuser.PanelIsRoot() {
		wrapper = "umask 027; " + wrapper
	}
	args := []string{"-c", wrapper, spec.StartupCommand}
	name := "sh"
	if useProot {
		args = append(append(prootArgs(spec, jail), "/bin/sh"), args...)
		name = prootPath
	}
	if spec.CPULimitPercent > 0 && spec.CPULimitPercent < 100 {
		if nice, err := exec.LookPath("nice"); err == nil {
			args = append([]string{"-n", "10", name}, args...)
			name = nice
		}
	}
	cmd := exec.Command(name, args...)
	cmd.Dir = spec.Workdir
	cmd.Env = buildEnv(spec, useProot)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if runuser.PanelIsRoot() && !useProot {
		cmd.SysProcAttr.Credential = runuser.Credential()
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		logFile.Close()
		return 0, fmt.Errorf("runtime: stdin pipe: %w", err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		logFile.Close()
		return 0, fmt.Errorf("runtime: stdout pipe: %w", err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		outR.Close()
		outW.Close()
		logFile.Close()
		return 0, fmt.Errorf("runtime: stderr pipe: %w", err)
	}
	cmd.Stdout = outW
	cmd.Stderr = errW

	if err := cmd.Start(); err != nil {
		outR.Close()
		outW.Close()
		errR.Close()
		errW.Close()
		logFile.Close()
		return 0, fmt.Errorf("runtime: start: %w", err)
	}
	outW.Close()
	errW.Close()
	p.cmd = cmd
	p.pid = cmd.Process.Pid
	p.stdin = stdin

	m.mu.Lock()
	m.procs[spec.ID] = p
	m.mu.Unlock()

	p.scanWG.Add(2)
	go m.scanLines(spec.ID, p, outR, "stdout")
	go m.scanLines(spec.ID, p, errR, "stderr")
	go m.watch(spec, p)
	return p.pid, nil
}

func (m *Manager) scanLines(id string, p *proc, r io.ReadCloser, stream string) {
	defer p.scanWG.Done()
	defer r.Close()
	reader := bufio.NewReaderSize(r, 32<<10)
	for {
		line, err := reader.ReadString('\n')
		if line != "" {
			m.emit(id, p, stream, strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r"))
		}
		if err != nil {
			return
		}
	}
}

func (m *Manager) SendCommand(id, text string) error {
	m.mu.Lock()
	p, ok := m.procs[id]
	m.mu.Unlock()
	if !ok {
		return ErrNotRunning
	}
	if p.stdin == nil {
		return ErrStdinUnavailable
	}
	p.stdinMu.Lock()
	defer p.stdinMu.Unlock()
	if _, err := io.WriteString(p.stdin, text+"\n"); err != nil {
		return ErrStdinUnavailable
	}
	return nil
}

func buildEnv(spec Spec, useProot bool) []string {
	if !runuser.PanelIsRoot() {
		env := os.Environ()
		for k, v := range spec.Env {
			env = append(env, k+"="+v)
		}
		if spec.Port > 0 {
			env = append(env,
				fmt.Sprintf("PORT=%d", spec.Port),
				fmt.Sprintf("SERVER_PORT=%d", spec.Port),
			)
		}
		env = append(env, "GORVIX_SERVER_ID="+spec.ID, "GORVIX_SERVER_NAME="+spec.Name)
		return env
	}
	path := os.Getenv("PATH")
	if useProot {
		kept := []string{}
		for _, dir := range strings.Split(path, ":") {
			for _, prefix := range []string{"/usr/", "/bin", "/sbin"} {
				if dir == prefix || strings.HasPrefix(dir, prefix+"/") {
					kept = append(kept, dir)
					break
				}
			}
		}
		path = strings.Join(kept, ":")
	}
	if path == "" {
		path = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
	}
	env := []string{"PATH=" + path}
	for _, key := range []string{"LANG", "LC_ALL", "TZ"} {
		if value := os.Getenv(key); value != "" {
			env = append(env, key+"="+value)
		}
	}
	for k, v := range spec.Env {
		switch k {
		case "HOME", "USER", "LOGNAME", "SHELL", "TMPDIR", "PATH":
			continue
		}
		env = append(env, k+"="+v)
	}
	if spec.Port > 0 {
		env = append(env,
			fmt.Sprintf("PORT=%d", spec.Port),
			fmt.Sprintf("SERVER_PORT=%d", spec.Port),
		)
	}
	identity := runuser.Nobody()
	home := spec.Workdir
	tmpDir := filepath.Join(spec.Workdir, ".gorvix-tmp")
	if useProot {
		home = "/home/server"
		tmpDir = "/tmp"
	}
	env = append(env,
		"HOME="+home,
		"USER="+identity.Username,
		"LOGNAME="+identity.Username,
		"SHELL=/bin/sh",
		"TMPDIR="+tmpDir,
		"GORVIX_SERVER_ID="+spec.ID,
		"GORVIX_SERVER_NAME="+spec.Name,
	)
	return env
}

func (m *Manager) watch(spec Spec, p *proc) {
	done := make(chan error, 1)
	go func() { done <- p.cmd.Wait() }()

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	overLimit := 0
	for {
		select {
		case err := <-done:
			m.mu.Lock()
			delete(m.procs, spec.ID)
			intentional := p.intentional
			m.mu.Unlock()
			if p.stdin != nil {
				p.stdin.Close()
			}
			drained := make(chan struct{})
			go func() { p.scanWG.Wait(); close(drained) }()
			select {
			case <-drained:
			case <-time.After(500 * time.Millisecond):
			}
			m.emit(spec.ID, p, "system",
				fmt.Sprintf("[gorvix] exit %s: %v", time.Now().Format(time.RFC3339), err))
			close(p.done)
			if p.logFile != nil {
				p.logFile.Close()
			}
			if m.onExit != nil {
				m.onExit(spec.ID, p.pid, err, intentional)
			}
			return
		case <-ticker.C:
			if spec.MemoryLimitMB <= 0 {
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
}

func (m *Manager) StopProcess(id string) error {
	m.mu.Lock()
	p, ok := m.procs[id]
	if ok {
		p.intentional = true
	}
	m.mu.Unlock()
	if !ok {
		return nil
	}
	_ = syscall.Kill(-p.pid, syscall.SIGTERM)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !m.Running(id) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = syscall.Kill(-p.pid, syscall.SIGKILL)
	for i := 0; i < 50 && m.Running(id); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	return nil
}

func (m *Manager) KillProcess(id string) error {
	m.mu.Lock()
	p, ok := m.procs[id]
	if ok {
		p.intentional = true
	}
	m.mu.Unlock()
	if !ok {
		return nil
	}
	_ = syscall.Kill(-p.pid, syscall.SIGKILL)
	for i := 0; i < 50 && m.Running(id); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	return nil
}

func (m *Manager) Usage(id string) (Usage, bool) {
	m.mu.Lock()
	p, ok := m.procs[id]
	m.mu.Unlock()
	if !ok {
		return Usage{}, false
	}
	u := sampleGroup(p.pid)
	u.PID = p.pid
	u.NetworkRxBytes, u.NetworkTxBytes = networkTotals()
	u.UptimeSeconds = int64(time.Since(p.startedAt).Seconds())

	m.mu.Lock()
	now := time.Now()
	if !p.lastSample.IsZero() {
		elapsed := now.Sub(p.lastSample).Seconds()
		if elapsed > 0 {
			p.cpuPercent = float64(u.cpuTicks-p.lastCPU) / 100.0 / elapsed * 100.0
		}
	}
	p.lastCPU = u.cpuTicks
	p.lastSample = now
	u.CPUPercent = p.cpuPercent
	m.mu.Unlock()
	return u.Usage, true
}
