package server_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type consoleMessage struct {
	Type        string `json:"type"`
	Stream      string `json:"stream"`
	Text        string `json:"text"`
	Message     string `json:"message"`
	Status      string `json:"status"`
	RuntimeMode string `json:"runtime_mode"`
	CanCommand  bool   `json:"can_command"`
	Backlog     bool   `json:"backlog"`
}

// dialConsole connects a websocket viewer; cookie may be nil.
func dialConsole(t *testing.T, baseURL, serverID string, cookie *http.Cookie) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	header := http.Header{}
	if cookie != nil {
		header.Set("Cookie", cookie.Name+"="+cookie.Value)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return websocket.Dial(ctx, "ws"+strings.TrimPrefix(baseURL, "http")+
		"/api/servers/"+serverID+"/console", &websocket.DialOptions{HTTPHeader: header})
}

// readUntil collects console messages until pred matches one of them.
func readUntil(t *testing.T, conn *websocket.Conn, what string, pred func(consoleMessage) bool) []consoleMessage {
	t.Helper()
	var got []consoleMessage
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		var msg consoleMessage
		err := wsjson.Read(ctx, conn, &msg)
		cancel()
		if err != nil {
			continue
		}
		got = append(got, msg)
		if pred(msg) {
			return got
		}
	}
	t.Fatalf("timeout waiting for %s; got %+v", what, got)
	return nil
}

func isLine(text string) func(consoleMessage) bool {
	return func(m consoleMessage) bool { return m.Type == "line" && m.Text == text }
}

func TestConsoleWebSocket(t *testing.T) {
	h := newTestServer(t)
	ts := httptest.NewServer(h)
	defer ts.Close()
	cookie := loginCookie(t, h)

	// Interactive process-mode server: echoes stdin back with a prefix.
	rec := do(t, h, http.MethodPost, "/api/servers",
		`{"name":"console-test","egg":"nodejs","runtime_mode":"process","startup_command":"echo siap; while IFS= read -r line; do echo \"balas:$line\"; done"}`,
		cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: code=%d body=%s", rec.Code, rec.Body)
	}
	id := decodeServer(t, rec.Body.Bytes()).Server.ID

	// Without a session the upgrade is rejected with 401.
	if _, resp, err := dialConsole(t, ts.URL, id, nil); err == nil ||
		resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("console without session: err=%v resp=%v", err, resp)
	}
	// Unknown server -> 404.
	if _, resp, err := dialConsole(t, ts.URL, "nope", cookie); err == nil ||
		resp == nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("console unknown server: err=%v resp=%v", err, resp)
	}

	// Start, then connect: status first, backlog carries the start
	// banner and the process output.
	if rec := do(t, h, http.MethodPost, "/api/servers/"+id+"/start", "", cookie); rec.Code != http.StatusOK {
		t.Fatalf("start: code=%d body=%s", rec.Code, rec.Body)
	}
	time.Sleep(300 * time.Millisecond)

	conn, _, err := dialConsole(t, ts.URL, id, cookie)
	if err != nil {
		t.Fatalf("dial console: %v", err)
	}
	defer conn.CloseNow()

	msgs := readUntil(t, conn, "backlog siap", isLine("siap"))
	if msgs[0].Type != "status" || msgs[0].Status != "running" ||
		msgs[0].RuntimeMode != "process" || !msgs[0].CanCommand {
		t.Fatalf("first message should be running status: %+v", msgs[0])
	}
	sawBanner := false
	for _, m := range msgs {
		if m.Backlog && strings.Contains(m.Text, "[gorvix] start") {
			sawBanner = true
		}
	}
	if !sawBanner {
		t.Fatalf("backlog missing start banner: %+v", msgs)
	}

	// A second viewer sees the same live output.
	conn2, _, err := dialConsole(t, ts.URL, id, cookie)
	if err != nil {
		t.Fatalf("dial console 2: %v", err)
	}
	defer conn2.CloseNow()
	readUntil(t, conn2, "backlog siap viewer 2", isLine("siap"))

	// Send a command: echo to viewers, process output comes back live.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	err = wsjson.Write(ctx, conn, map[string]string{"type": "command", "text": "halo"})
	cancel()
	if err != nil {
		t.Fatalf("write command: %v", err)
	}
	msgs = readUntil(t, conn, "balas:halo", isLine("balas:halo"))
	sawEcho := false
	for _, m := range msgs {
		if m.Stream == "command" && m.Text == "halo" {
			sawEcho = true
		}
		if m.Backlog {
			t.Fatalf("live line marked backlog: %+v", m)
		}
	}
	if !sawEcho {
		t.Fatalf("command echo missing: %+v", msgs)
	}
	readUntil(t, conn2, "balas:halo viewer 2", isLine("balas:halo"))

	// Stop: viewers get the exit line, then commands are rejected with
	// a clear error instead of vanishing.
	if rec := do(t, h, http.MethodPost, "/api/servers/"+id+"/stop", "", cookie); rec.Code != http.StatusOK {
		t.Fatalf("stop: code=%d body=%s", rec.Code, rec.Body)
	}
	readUntil(t, conn, "exit line", func(m consoleMessage) bool {
		return m.Stream == "system" && strings.Contains(m.Text, "[gorvix] exit")
	})
	ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
	err = wsjson.Write(ctx, conn, map[string]string{"type": "command", "text": "halo lagi"})
	cancel()
	if err != nil {
		t.Fatalf("write command after stop: %v", err)
	}
	msgs = readUntil(t, conn, "error after stop", func(m consoleMessage) bool {
		return m.Type == "error"
	})
	if !strings.Contains(msgs[len(msgs)-1].Message, "tidak berjalan") {
		t.Fatalf("error after stop should explain: %+v", msgs[len(msgs)-1])
	}

	_ = do(t, h, http.MethodDelete, "/api/servers/"+id, "", cookie)
}

func TestConsoleBacklogLimit(t *testing.T) {
	h := newTestServer(t)
	ts := httptest.NewServer(h)
	defer ts.Close()
	cookie := loginCookie(t, h)

	rec := do(t, h, http.MethodPost, "/api/servers",
		`{"name":"backlog","egg":"nodejs","runtime_mode":"process","startup_command":"sleep 30"}`, cookie)
	created := decodeServer(t, rec.Body.Bytes())
	id := created.Server.ID
	defer func() { _ = do(t, h, http.MethodDelete, "/api/servers/"+id, "", cookie) }()

	var sb strings.Builder
	for i := 1; i <= 300; i++ {
		fmt.Fprintf(&sb, "baris-%d\n", i)
	}
	if err := os.WriteFile(filepath.Join(created.Server.Workdir, ".gorvix.log"),
		[]byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	conn, _, err := dialConsole(t, ts.URL, id, cookie)
	if err != nil {
		t.Fatalf("dial console: %v", err)
	}
	defer conn.CloseNow()

	msgs := readUntil(t, conn, "last backlog line", isLine("baris-300"))
	backlog := 0
	for _, m := range msgs {
		if m.Backlog {
			backlog++
			if m.Text == "baris-100" {
				t.Fatalf("backlog should start after baris-100: %+v", msgs)
			}
		}
	}
	if backlog != 200 {
		t.Fatalf("backlog lines = %d, want 200", backlog)
	}
	if msgs[0].Type != "status" || msgs[0].Status != "stopped" || msgs[0].CanCommand {
		t.Fatalf("status for stopped server: %+v", msgs[0])
	}
}

func TestConsoleDockerUnavailable(t *testing.T) {
	h := newTestServer(t)
	ts := httptest.NewServer(h)
	defer ts.Close()
	cookie := loginCookie(t, h)

	rec := do(t, h, http.MethodGet, "/api/runtime", "", cookie)
	if strings.Contains(rec.Body.String(), `"docker_available":true`) {
		t.Skip("host has Docker")
	}
	rec = do(t, h, http.MethodPost, "/api/servers",
		`{"name":"docker-console","egg":"nodejs","runtime_mode":"docker"}`, cookie)
	id := decodeServer(t, rec.Body.Bytes()).Server.ID
	defer func() { _ = do(t, h, http.MethodDelete, "/api/servers/"+id, "", cookie) }()

	_, resp, err := dialConsole(t, ts.URL, id, cookie)
	if err == nil || resp == nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("docker console without docker: err=%v resp=%v", err, resp)
	}
}
