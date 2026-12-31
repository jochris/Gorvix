package runtime

import (
	"fmt"
	"strings"
	"testing"
)

func fakeDocker(t *testing.T, fn func(args ...string) (string, error)) {
	t.Helper()
	oldCmd := dockerCmd
	oldAvail := dockerAvailable
	dockerCmd = fn
	dockerAvailable = true
	t.Cleanup(func() {
		dockerCmd = oldCmd
		dockerAvailable = oldAvail
	})
}

func TestStartDockerRecreatesMissingContainer(t *testing.T) {
	var calls []string
	fakeDocker(t, func(args ...string) (string, error) {
		calls = append(calls, strings.Join(args, " "))
		switch args[0] {
		case "rm":
			return "", fmt.Errorf("docker rm: Error response from daemon: No such container: gorvix-abc")
		case "run":
			return "containerid", nil
		case "inspect":
			return "true 0", nil
		}
		return "", fmt.Errorf("unexpected %v", args)
	})
	spec := Spec{ID: "abc", Image: "ubuntu:24.04", Workdir: t.TempDir(), StartupCommand: "sleep 10"}
	if err := StartDocker(spec); err != nil {
		t.Fatalf("StartDocker: %v", err)
	}
	joined := strings.Join(calls, "\n")
	if !strings.Contains(joined, "rm -f gorvix-abc") || !strings.Contains(joined, "run -d -i --name gorvix-abc") {
		t.Fatalf("calls: %s", joined)
	}
}

func TestStartDockerExitedImmediately(t *testing.T) {
	fakeDocker(t, func(args ...string) (string, error) {
		switch args[0] {
		case "rm":
			return "", fmt.Errorf("docker rm: Error response from daemon: No such container: gorvix-abc")
		case "run":
			return "containerid", nil
		case "inspect":
			return "false 127", nil
		case "logs":
			return "npm: not found", nil
		}
		return "", fmt.Errorf("unexpected %v", args)
	})
	spec := Spec{ID: "abc", Image: "ubuntu:24.04", Workdir: t.TempDir(), StartupCommand: "npm start"}
	err := StartDocker(spec)
	if err == nil || !strings.Contains(err.Error(), "exit 127") || !strings.Contains(err.Error(), "npm: not found") {
		t.Fatalf("err: %v", err)
	}
}

func TestStopDockerMissingContainer(t *testing.T) {
	fakeDocker(t, func(args ...string) (string, error) {
		return "", fmt.Errorf("docker %s: Error response from daemon: No such container: gorvix-abc", args[0])
	})
	if err := StopDocker("abc"); err != nil {
		t.Fatalf("StopDocker: %v", err)
	}
}

func TestDockerSendCommandNotRunning(t *testing.T) {
	fakeDocker(t, func(args ...string) (string, error) {
		return "", fmt.Errorf("docker inspect: Error response from daemon: No such container: gorvix-abc")
	})
	if err := DockerSendCommand("abc", "hi"); err != ErrNotRunning {
		t.Fatalf("err: %v", err)
	}
}

func TestRemoveDocker(t *testing.T) {
	var calls []string
	fakeDocker(t, func(args ...string) (string, error) {
		calls = append(calls, strings.Join(args, " "))
		return "gorvix-abc", nil
	})
	if err := RemoveDocker("abc"); err != nil {
		t.Fatalf("RemoveDocker: %v", err)
	}
	if strings.Join(calls, "\n") != "rm -f gorvix-abc" {
		t.Fatalf("calls: %v", calls)
	}
}
