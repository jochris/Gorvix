package runtime

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	dockerOnce      sync.Once
	dockerAvailable bool
)

func DockerAvailable() bool {
	if dockerAvailable {
		return true
	}
	dockerOnce.Do(func() {
		path, err := exec.LookPath("docker")
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		dockerAvailable = exec.CommandContext(ctx, path, "info").Run() == nil
	})
	return dockerAvailable
}

func containerName(id string) string { return "gorvix-" + id }

var dockerCmd = func(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("docker %s: %s", args[0], strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

func isNoSuchContainer(err error) bool {
	return err != nil && strings.Contains(err.Error(), "No such container")
}

func DockerExists(id string) bool {
	if !DockerAvailable() {
		return false
	}
	_, err := dockerCmd("inspect", "-f", "{{.Id}}", containerName(id))
	return err == nil
}

func StartDocker(spec Spec) error {
	if !DockerAvailable() {
		return ErrDockerUnavailable
	}
	if strings.TrimSpace(spec.Image) == "" {
		return fmt.Errorf("image egg tidak ditemukan, server docker tidak bisa dimulai")
	}
	if err := os.MkdirAll(spec.Workdir, 0o755); err != nil {
		return err
	}
	closeDockerAttach(spec.ID)
	_, _ = dockerCmd("rm", "-f", containerName(spec.ID))
	args := []string{"run", "-d", "-i", "--name", containerName(spec.ID),
		"-v", spec.Workdir + ":/home/container", "-w", "/home/container"}
	if spec.MemoryLimitMB > 0 {
		args = append(args, "--memory", strconv.Itoa(spec.MemoryLimitMB)+"m")
	}
	if spec.CPULimitPercent > 0 {
		args = append(args, "--cpus", strconv.FormatFloat(float64(spec.CPULimitPercent)/100.0, 'f', 2, 64))
	}
	if spec.Port > 0 {
		args = append(args, "-p", strconv.Itoa(spec.Port)+":"+strconv.Itoa(spec.Port),
			"-e", "PORT="+strconv.Itoa(spec.Port), "-e", "SERVER_PORT="+strconv.Itoa(spec.Port))
	}
	for k, v := range spec.Env {
		args = append(args, "-e", k+"="+v)
	}
	args = append(args, spec.Image, "sh", "-c", spec.StartupCommand)
	if _, err := dockerCmd(args...); err != nil {
		return err
	}
	time.Sleep(400 * time.Millisecond)
	for i := 0; i < 10; i++ {
		out, err := dockerCmd("inspect", "-f", "{{.State.Running}} {{.State.ExitCode}}", containerName(spec.ID))
		if err != nil {
			if isNoSuchContainer(err) {
				return fmt.Errorf("container hilang setelah dibuat, coba start lagi")
			}
			return err
		}
		fields := strings.Fields(out)
		if len(fields) == 2 && fields[0] == "true" {
			return nil
		}
		if len(fields) == 2 && fields[0] == "false" {
			logs, _ := dockerCmd("logs", "--tail", "20", containerName(spec.ID))
			if logs != "" {
				return fmt.Errorf("container langsung berhenti (exit %s): %s", fields[1], logs)
			}
			return fmt.Errorf("container langsung berhenti (exit %s)", fields[1])
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("container tidak kunjung berjalan, coba start lagi")
}

func StopDocker(id string) error {
	closeDockerAttach(id)
	if !DockerAvailable() {
		return ErrDockerUnavailable
	}
	_, _ = dockerCmd("stop", "-t", "5", containerName(id))
	_, err := dockerCmd("rm", "-f", containerName(id))
	if isNoSuchContainer(err) {
		return nil
	}
	return err
}

func KillDocker(id string) error {
	closeDockerAttach(id)
	if !DockerAvailable() {
		return ErrDockerUnavailable
	}
	_, _ = dockerCmd("kill", containerName(id))
	_, err := dockerCmd("rm", "-f", containerName(id))
	if isNoSuchContainer(err) {
		return nil
	}
	return err
}

func RemoveDocker(id string) error {
	closeDockerAttach(id)
	if !DockerAvailable() {
		return ErrDockerUnavailable
	}
	_, err := dockerCmd("rm", "-f", containerName(id))
	if isNoSuchContainer(err) {
		return nil
	}
	return err
}

func DockerRunning(id string) bool {
	if !DockerAvailable() {
		return false
	}
	out, err := dockerCmd("inspect", "-f", "{{.State.Running}}", containerName(id))
	return err == nil && out == "true"
}

func DockerUsage(id string) (Usage, bool) {
	if !DockerAvailable() {
		return Usage{}, false
	}
	out, err := dockerCmd("stats", "--no-stream", "--format", "{{json .}}", containerName(id))
	if err != nil {
		return Usage{}, false
	}
	var stats struct {
		CPUPerc  string `json:"CPUPerc"`
		MemUsage string `json:"MemUsage"`
		NetIO    string `json:"NetIO"`
	}
	if json.Unmarshal([]byte(out), &stats) != nil {
		return Usage{}, false
	}
	u := Usage{}
	u.CPUPercent, _ = strconv.ParseFloat(strings.TrimSuffix(stats.CPUPerc, "%"), 64)
	if parts := strings.Fields(stats.MemUsage); len(parts) > 0 {
		u.MemoryMB = parseDockerSize(parts[0])
	}
	if parts := strings.Split(stats.NetIO, "/"); len(parts) == 2 {
		u.NetworkRxBytes = uint64(parseDockerSize(strings.TrimSpace(parts[0])) * 1024 * 1024)
		u.NetworkTxBytes = uint64(parseDockerSize(strings.TrimSpace(parts[1])) * 1024 * 1024)
	}
	return u, true
}

func parseDockerSize(s string) float64 {
	units := []struct {
		suffix string
		factor float64
	}{{"GiB", 1024}, {"MiB", 1}, {"KiB", 1.0 / 1024}, {"GB", 1000}, {"MB", 1}, {"kB", 0.001}, {"B", 0}}
	for _, u := range units {
		if strings.HasSuffix(s, u.suffix) {
			v, _ := strconv.ParseFloat(strings.TrimSuffix(s, u.suffix), 64)
			return v * u.factor
		}
	}
	return 0
}

func StreamDockerLogs(ctx context.Context, id string, tail int, fn func(stream, text string)) error {
	if !DockerAvailable() {
		return ErrDockerUnavailable
	}
	since := ""
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !DockerExists(id) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Second):
			}
			continue
		}
		started := time.Now()
		err := streamDockerLogsOnce(ctx, id, tail, since, fn)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		since = strconv.FormatInt(started.Unix(), 10)
		tail = 0
		_ = err
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

func streamDockerLogsOnce(ctx context.Context, id string, tail int, since string, fn func(stream, text string)) error {
	args := []string{"logs", "-f", "--tail", strconv.Itoa(tail)}
	if since != "" {
		args = append(args, "--since", since)
	}
	args = append(args, containerName(id))
	cmd := exec.CommandContext(ctx, "docker", args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	var wg sync.WaitGroup
	for _, src := range []struct {
		r      io.Reader
		stream string
	}{{stdout, "stdout"}, {stderr, "stderr"}} {
		wg.Add(1)
		go func(r io.Reader, stream string) {
			defer wg.Done()
			reader := bufio.NewReaderSize(r, 32<<10)
			for {
				line, err := reader.ReadString('\n')
				text := strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
				if text != "" && !strings.Contains(text, "Error response from daemon: No such container") {
					fn(stream, text)
				}
				if err != nil {
					return
				}
			}
		}(src.r, src.stream)
	}
	wg.Wait()
	return cmd.Wait()
}

type dockerAttach struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser
	mu    sync.Mutex
}

var (
	dockerAttachMu sync.Mutex
	dockerAttaches = map[string]*dockerAttach{}
)

func closeDockerAttach(id string) {
	dockerAttachMu.Lock()
	a := dockerAttaches[id]
	delete(dockerAttaches, id)
	dockerAttachMu.Unlock()
	if a != nil {
		a.stdin.Close()
		if a.cmd.Process != nil {
			_ = a.cmd.Process.Kill()
		}
	}
}

func DockerSendCommand(id, text string) error {
	if !DockerAvailable() {
		return ErrDockerUnavailable
	}
	if !DockerRunning(id) {
		return ErrNotRunning
	}
	dockerAttachMu.Lock()
	a := dockerAttaches[id]
	if a == nil {
		cmd := exec.Command("docker", "attach", "--sig-proxy=false", containerName(id))
		stdin, err := cmd.StdinPipe()
		if err != nil {
			dockerAttachMu.Unlock()
			return ErrStdinUnavailable
		}
		cmd.Stdout = io.Discard
		cmd.Stderr = io.Discard
		if err := cmd.Start(); err != nil {
			dockerAttachMu.Unlock()
			return ErrStdinUnavailable
		}
		a = &dockerAttach{cmd: cmd, stdin: stdin}
		dockerAttaches[id] = a
		go func() {
			_ = cmd.Wait()
			dockerAttachMu.Lock()
			if dockerAttaches[id] == a {
				delete(dockerAttaches, id)
			}
			dockerAttachMu.Unlock()
		}()
	}
	dockerAttachMu.Unlock()

	a.mu.Lock()
	defer a.mu.Unlock()
	if _, err := io.WriteString(a.stdin, text+"\n"); err != nil {
		closeDockerAttach(id)
		return ErrStdinUnavailable
	}
	return nil
}
