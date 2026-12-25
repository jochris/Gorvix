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

// DockerAvailable reports whether the docker CLI exists and the daemon
// answers. The result is cached for the life of the backend.
func DockerAvailable() bool {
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

func dockerCmd(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("docker %s: %s", args[0], strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// StartDocker runs the server as a container from the egg image.
func StartDocker(spec Spec) error {
	if !DockerAvailable() {
		return ErrDockerUnavailable
	}
	if err := os.MkdirAll(spec.Workdir, 0o755); err != nil {
		return err
	}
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
	_, err := dockerCmd(args...)
	return err
}

// StopDocker stops and removes the server container.
func StopDocker(id string) error {
	closeDockerAttach(id)
	if !DockerAvailable() {
		return ErrDockerUnavailable
	}
	_, _ = dockerCmd("stop", "-t", "5", containerName(id))
	_, err := dockerCmd("rm", "-f", containerName(id))
	return err
}

// DockerRunning reports whether the server container is running.
func DockerRunning(id string) bool {
	if !DockerAvailable() {
		return false
	}
	out, err := dockerCmd("inspect", "-f", "{{.State.Running}}", containerName(id))
	return err == nil && out == "true"
}

// DockerUsage samples container CPU/RAM via docker stats.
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
	}
	if json.Unmarshal([]byte(out), &stats) != nil {
		return Usage{}, false
	}
	u := Usage{}
	u.CPUPercent, _ = strconv.ParseFloat(strings.TrimSuffix(stats.CPUPerc, "%"), 64)
	if parts := strings.Fields(stats.MemUsage); len(parts) > 0 {
		u.MemoryMB = parseDockerSize(parts[0])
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

// StreamDockerLogs follows `docker logs -f --tail <tail>` for a server,
// calling fn per line until ctx is cancelled or the container stops.
// The tail gives backlog and live lines in one stream, no duplicates.
func StreamDockerLogs(ctx context.Context, id string, tail int, fn func(stream, text string)) error {
	if !DockerAvailable() {
		return ErrDockerUnavailable
	}
	cmd := exec.CommandContext(ctx, "docker", "logs", "-f",
		"--tail", strconv.Itoa(tail), containerName(id))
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
				if line != "" {
					fn(stream, strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r"))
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

// dockerAttach is a persistent `docker attach` session used only to write
// console commands to the container stdin; output is discarded because
// console viewers already get it from StreamDockerLogs.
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

// DockerSendCommand writes one command line to the container stdin via a
// lazily started `docker attach` session. Containers started without -i
// (older Gorvix) cannot receive commands; restart the server first.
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
