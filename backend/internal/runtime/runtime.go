// Package runtime runs servers, either as plain OS processes (mode
// "process", for hosts without Docker such as Android or a laptop) or as
// Docker containers (mode "docker").
//
// Process mode limits are best-effort and honest: RAM is enforced by a
// monitor that kills the process group when RSS stays over the limit, and
// a CPU limit below 100% lowers scheduling priority via nice. There is no
// hard CPU cap without cgroups; docker mode gets real --memory/--cpus.
//
// Process mode output is captured line by line: every line is appended to
// <workdir>/.gorvix.log and handed to the manager's LineFunc for the live
// console. The process stdin pipe is kept so console commands can be
// written to it; a process started by an older backend (or before a
// backend restart) has no pipe here and cannot receive commands.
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
)

// ErrDockerUnavailable is returned when docker mode is used without Docker.
var ErrDockerUnavailable = errors.New("Docker tidak tersedia di host ini")

// ErrAlreadyRunning is returned when starting a running server.
var ErrAlreadyRunning = errors.New("server sudah berjalan")

// ErrNotRunning is returned when a console command targets a stopped server.
var ErrNotRunning = errors.New("server tidak berjalan, command tidak bisa dikirim")

// ErrStdinUnavailable is returned when the running server has no stdin
// pipe in this backend, e.g. it was started before a backend restart.
var ErrStdinUnavailable = errors.New("stdin server tidak tersedia, restart server dulu biar bisa terima command")

// Spec describes a server instance to run.
type Spec struct {
	ID              string
	Name            string
	Image           string // docker image (docker mode)
	Workdir         string
	StartupCommand  string
	Env             map[string]string
	MemoryLimitMB   int
	CPULimitPercent int
	Port            int
}

// Usage is a point-in-time resource sample.
type Usage struct {
	PID           int     `json:"pid"`
	MemoryMB      float64 `json:"memory_mb"`
	CPUPercent    float64 `json:"cpu_percent"`
	UptimeSeconds int64   `json:"uptime_seconds"`
}

// ExitFunc is called when a process-mode server exits on its own or after
// stop. intentional is true when Gorvix stopped it.
type ExitFunc func(id string, pid int, err error, intentional bool)

// LineFunc receives every output line of a process-mode server.
// stream is "stdout", "stderr", or "system" (Gorvix's own messages).
type LineFunc func(id, stream, text string)

type proc struct {
	cmd         *exec.Cmd
	pid         int
	startedAt   time.Time
	intentional bool
	logFile     *os.File
	logMu       sync.Mutex
	stdin       io.WriteCloser
	stdinMu     sync.Mutex
	scanWG      sync.WaitGroup
	lastCPU     uint64 // utime+stime ticks at last sample
	lastSample  time.Time
	cpuPercent  float64
}

// Manager tracks running process-mode servers.
type Manager struct {
	mu     sync.Mutex
	procs  map[string]*proc
	onExit ExitFunc
	onLine LineFunc
}

// NewManager builds a Manager. onExit and onLine may be nil.
func NewManager(onExit ExitFunc, onLine LineFunc) *Manager {
	return &Manager{procs: map[string]*proc{}, onExit: onExit, onLine: onLine}
}

// Running reports whether a process-mode server is currently tracked.
func (m *Manager) Running(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.procs[id]
	return ok
}

// emit appends one line to the log file and forwards it to the console.
func (m *Manager) emit(id string, p *proc, stream, text string) {
	p.logMu.Lock()
	fmt.Fprintln(p.logFile, text)
	p.logMu.Unlock()
	if m.onLine != nil {
		m.onLine(id, stream, text)
	}
}

// StartProcess launches the startup command via sh in the working dir.
// Output lines go to <workdir>/.gorvix.log and the live console; the
// stdin pipe is kept for console commands.
func (m *Manager) StartProcess(spec Spec) (int, error) {
	m.mu.Lock()
	if _, ok := m.procs[spec.ID]; ok {
		m.mu.Unlock()
		return 0, ErrAlreadyRunning
	}
	m.mu.Unlock()

	if err := os.MkdirAll(spec.Workdir, 0o755); err != nil {
		return 0, fmt.Errorf("runtime: create workdir: %w", err)
	}
	logFile, err := os.OpenFile(filepath.Join(spec.Workdir, ".gorvix.log"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, fmt.Errorf("runtime: open log: %w", err)
	}
	p := &proc{startedAt: time.Now(), logFile: logFile}
	m.emit(spec.ID, p, "system",
		fmt.Sprintf("[gorvix] start %s: %s", time.Now().Format(time.RFC3339), spec.StartupCommand))

	args := []string{"-c", spec.StartupCommand}
	name := "sh"
	if spec.CPULimitPercent > 0 && spec.CPULimitPercent < 100 {
		if nice, err := exec.LookPath("nice"); err == nil {
			name = nice
			args = append([]string{"-n", "10", "sh"}, args...)
		}
	}
	cmd := exec.Command(name, args...)
	cmd.Dir = spec.Workdir
	cmd.Env = buildEnv(spec)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		logFile.Close()
		return 0, fmt.Errorf("runtime: stdin pipe: %w", err)
	}
	// Our own pipes (not StdoutPipe) so cmd.Wait returns when the process
	// exits even if a grandchild keeps stdout open.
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

// scanLines forwards pipe output line by line until EOF. A final partial
// line without a newline is delivered when the pipe closes.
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

// SendCommand writes one command line to a running server's stdin.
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

func buildEnv(spec Spec) []string {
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

// watch waits for exit and enforces the RAM limit while running.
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
			// Give the output scanners a moment to flush final lines
			// into the log before the exit line; a grandchild holding
			// stdout open must not stall exit handling.
			drained := make(chan struct{})
			go func() { p.scanWG.Wait(); close(drained) }()
			select {
			case <-drained:
			case <-time.After(500 * time.Millisecond):
			}
			m.emit(spec.ID, p, "system",
				fmt.Sprintf("[gorvix] exit %s: %v", time.Now().Format(time.RFC3339), err))
			p.logFile.Close()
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

// StopProcess sends SIGTERM to the process group, then SIGKILL after 5s.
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

// Usage samples CPU/RAM of the process group from /proc.
func (m *Manager) Usage(id string) (Usage, bool) {
	m.mu.Lock()
	p, ok := m.procs[id]
	m.mu.Unlock()
	if !ok {
		return Usage{}, false
	}
	u := sampleGroup(p.pid)
	u.PID = p.pid
	u.UptimeSeconds = int64(time.Since(p.startedAt).Seconds())

	m.mu.Lock()
	now := time.Now()
	if !p.lastSample.IsZero() {
		elapsed := now.Sub(p.lastSample).Seconds()
		if elapsed > 0 {
			// 100 ticks/sec (USER_HZ) on Linux.
			p.cpuPercent = float64(u.cpuTicks-p.lastCPU) / 100.0 / elapsed * 100.0
		}
	}
	p.lastCPU = u.cpuTicks
	p.lastSample = now
	u.CPUPercent = p.cpuPercent
	m.mu.Unlock()
	return u.Usage, true
}
