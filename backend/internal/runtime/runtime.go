// Package runtime runs servers, either as plain OS processes (mode
// "process", for hosts without Docker such as Android or a laptop) or as
// Docker containers (mode "docker").
//
// Process mode limits are best-effort and honest: RAM is enforced by a
// monitor that kills the process group when RSS stays over the limit, and
// a CPU limit below 100% lowers scheduling priority via nice. There is no
// hard CPU cap without cgroups; docker mode gets real --memory/--cpus.
package runtime

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// ErrDockerUnavailable is returned when docker mode is used without Docker.
var ErrDockerUnavailable = errors.New("Docker tidak tersedia di host ini")

// ErrAlreadyRunning is returned when starting a running server.
var ErrAlreadyRunning = errors.New("server sudah berjalan")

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

type proc struct {
	cmd         *exec.Cmd
	pid         int
	startedAt   time.Time
	intentional bool
	logFile     *os.File
	lastCPU     uint64 // utime+stime ticks at last sample
	lastSample  time.Time
	cpuPercent  float64
}

// Manager tracks running process-mode servers.
type Manager struct {
	mu     sync.Mutex
	procs  map[string]*proc
	onExit ExitFunc
}

// NewManager builds a Manager. onExit may be nil.
func NewManager(onExit ExitFunc) *Manager {
	return &Manager{procs: map[string]*proc{}, onExit: onExit}
}

// Running reports whether a process-mode server is currently tracked.
func (m *Manager) Running(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.procs[id]
	return ok
}

// StartProcess launches the startup command via sh in the working dir.
// Output is appended to <workdir>/.gorvix.log for the console stage.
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
	fmt.Fprintf(logFile, "\n[gorvix] start %s: %s\n", time.Now().Format(time.RFC3339), spec.StartupCommand)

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
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Env = buildEnv(spec)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := cmd.Start(); err != nil {
		logFile.Close()
		return 0, fmt.Errorf("runtime: start: %w", err)
	}
	p := &proc{cmd: cmd, pid: cmd.Process.Pid, startedAt: time.Now(), logFile: logFile}

	m.mu.Lock()
	m.procs[spec.ID] = p
	m.mu.Unlock()

	go m.watch(spec, p)
	return p.pid, nil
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
			fmt.Fprintf(p.logFile, "[gorvix] exit %s: %v\n", time.Now().Format(time.RFC3339), err)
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
					fmt.Fprintf(p.logFile, "[gorvix] RAM %.0f MB melewati limit %d MB, server dimatikan\n",
						usage.MemoryMB, spec.MemoryLimitMB)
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
