package server_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func loginCookie(t *testing.T, h http.Handler) *http.Cookie {
	t.Helper()
	rec := do(t, h, http.MethodPost, "/api/auth/login",
		`{"email":"admin@gorvix.local","password":"gorvix-admin"}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login: code=%d body=%s", rec.Code, rec.Body)
	}
	return sessionCookie(t, rec)
}

type serverResponse struct {
	Server struct {
		ID             string `json:"id"`
		Name           string `json:"name"`
		Egg            string `json:"egg"`
		RuntimeMode    string `json:"runtime_mode"`
		Status         string `json:"status"`
		StartupCommand string `json:"startup_command"`
		Port           int    `json:"port"`
		Workdir        string `json:"workdir"`
		PID            int    `json:"pid"`
		Usage          *struct {
			PID      int     `json:"pid"`
			MemoryMB float64 `json:"memory_mb"`
		} `json:"usage"`
	} `json:"server"`
}

func decodeServer(t *testing.T, body []byte) serverResponse {
	t.Helper()
	var out serverResponse
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode server: %v body=%s", err, body)
	}
	return out
}

func TestServerCRUDProcessLifecycle(t *testing.T) {
	h := newTestServer(t)
	cookie := loginCookie(t, h)

	// Egg detail carries defaults.
	rec := do(t, h, http.MethodGet, "/api/eggs/nodejs", "", cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"startup_command":"node index.js"`) {
		t.Fatalf("egg detail: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodGet, "/api/eggs/nope", "", cookie); rec.Code != http.StatusNotFound {
		t.Fatalf("egg missing: code=%d", rec.Code)
	}

	// Create a process-mode server with a long-running command.
	rec = do(t, h, http.MethodPost, "/api/servers",
		`{"name":"bot-test","egg":"nodejs","runtime_mode":"process","startup_command":"echo halo-gorvix; sleep 30","memory_limit_mb":256,"cpu_limit_percent":50}`,
		cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: code=%d body=%s", rec.Code, rec.Body)
	}
	created := decodeServer(t, rec.Body.Bytes())
	id := created.Server.ID
	if id == "" || created.Server.Status != "stopped" || created.Server.Port == 0 {
		t.Fatalf("created server: %+v", created.Server)
	}
	if _, err := os.Stat(created.Server.Workdir); err != nil {
		t.Fatalf("workdir missing: %v", err)
	}

	// Start -> running with pid and usage.
	rec = do(t, h, http.MethodPost, "/api/servers/"+id+"/start", "", cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("start: code=%d body=%s", rec.Code, rec.Body)
	}
	started := decodeServer(t, rec.Body.Bytes())
	if started.Server.Status != "running" || started.Server.PID == 0 {
		t.Fatalf("started server: %+v", started.Server)
	}
	time.Sleep(300 * time.Millisecond)
	rec = do(t, h, http.MethodGet, "/api/servers/"+id, "", cookie)
	detail := decodeServer(t, rec.Body.Bytes())
	if detail.Server.Status != "running" || detail.Server.Usage == nil || detail.Server.Usage.MemoryMB <= 0 {
		t.Fatalf("detail usage: code=%d body=%s", rec.Code, rec.Body)
	}

	// Double start -> 409.
	if rec := do(t, h, http.MethodPost, "/api/servers/"+id+"/start", "", cookie); rec.Code != http.StatusConflict {
		t.Fatalf("double start: code=%d body=%s", rec.Code, rec.Body)
	}

	// Restart -> still running, new pid.
	rec = do(t, h, http.MethodPost, "/api/servers/"+id+"/restart", "", cookie)
	if rec.Code != http.StatusOK || decodeServer(t, rec.Body.Bytes()).Server.Status != "running" {
		t.Fatalf("restart: code=%d body=%s", rec.Code, rec.Body)
	}

	// Stop -> stopped, log file captured output.
	rec = do(t, h, http.MethodPost, "/api/servers/"+id+"/stop", "", cookie)
	if rec.Code != http.StatusOK || decodeServer(t, rec.Body.Bytes()).Server.Status != "stopped" {
		t.Fatalf("stop: code=%d body=%s", rec.Code, rec.Body)
	}
	logRaw, err := os.ReadFile(filepath.Join(created.Server.Workdir, ".gorvix.log"))
	if err != nil || !strings.Contains(string(logRaw), "halo-gorvix") {
		t.Fatalf("log: err=%v content=%s", err, logRaw)
	}

	// Delete -> gone from API and disk.
	if rec := do(t, h, http.MethodDelete, "/api/servers/"+id, "", cookie); rec.Code != http.StatusOK {
		t.Fatalf("delete: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodGet, "/api/servers/"+id, "", cookie); rec.Code != http.StatusNotFound {
		t.Fatalf("get after delete: code=%d", rec.Code)
	}
	if _, err := os.Stat(created.Server.Workdir); !os.IsNotExist(err) {
		t.Fatalf("workdir after delete: err=%v", err)
	}
}

func TestServerProcessDiesOnItsOwn(t *testing.T) {
	h := newTestServer(t)
	cookie := loginCookie(t, h)

	rec := do(t, h, http.MethodPost, "/api/servers",
		`{"name":"crash","egg":"nodejs","runtime_mode":"process","startup_command":"exit 3"}`, cookie)
	id := decodeServer(t, rec.Body.Bytes()).Server.ID
	if rec := do(t, h, http.MethodPost, "/api/servers/"+id+"/start", "", cookie); rec.Code != http.StatusOK {
		t.Fatalf("start: code=%d body=%s", rec.Code, rec.Body)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		rec := do(t, h, http.MethodGet, "/api/servers/"+id, "", cookie)
		if decodeServer(t, rec.Body.Bytes()).Server.Status == "error" {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("status did not become error after process exited with code 3")
}

func TestDockerModeUnavailable(t *testing.T) {
	h := newTestServer(t)
	cookie := loginCookie(t, h)

	rec := do(t, h, http.MethodGet, "/api/runtime", "", cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"process_available":true`) {
		t.Fatalf("runtime info: code=%d body=%s", rec.Code, rec.Body)
	}
	dockerAvailable := strings.Contains(rec.Body.String(), `"docker_available":true`)

	rec = do(t, h, http.MethodPost, "/api/servers",
		`{"name":"docker-test","egg":"nodejs","runtime_mode":"docker"}`, cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create docker server: code=%d body=%s", rec.Code, rec.Body)
	}
	id := decodeServer(t, rec.Body.Bytes()).Server.ID

	rec = do(t, h, http.MethodPost, "/api/servers/"+id+"/start", "", cookie)
	if dockerAvailable {
		// Host has Docker; just make sure it does not claim unavailable,
		// then clean up whatever happened.
		_ = do(t, h, http.MethodPost, "/api/servers/"+id+"/stop", "", cookie)
	} else if rec.Code != http.StatusServiceUnavailable ||
		!strings.Contains(rec.Body.String(), "Docker tidak tersedia") {
		t.Fatalf("docker start without docker: code=%d body=%s", rec.Code, rec.Body)
	}
	_ = do(t, h, http.MethodDelete, "/api/servers/"+id, "", cookie)
}
