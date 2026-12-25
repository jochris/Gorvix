package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jochris/gorvix/backend/internal/console"
	"github.com/jochris/gorvix/backend/internal/database"
	"github.com/jochris/gorvix/backend/internal/runtime"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/labstack/echo/v4"
)

// maxCommandLength caps one console command line.
const maxCommandLength = 4096

// serverConsole upgrades to WebSocket and streams one server's console:
// a status message, backlog lines, then live lines. Commands from the
// viewer go to the server stdin and are echoed to every viewer.
// Auth is the session cookie via requireAuth, checked before upgrade.
func (s *Server) serverConsole(c echo.Context) error {
	srv, access, ok := s.loadServerPerm(c, permConsoleView)
	if !ok {
		return nil
	}
	if srv.RuntimeMode == "docker" && !runtime.DockerAvailable() {
		return c.JSON(http.StatusServiceUnavailable,
			map[string]string{"error": runtime.ErrDockerUnavailable.Error()})
	}

	conn, err := websocket.Accept(c.Response(), c.Request(), &websocket.AcceptOptions{
		// Dev frontend runs on another origin and proxies /api here.
		OriginPatterns: []string{"localhost:5173", "127.0.0.1:5173"},
	})
	if err != nil {
		return nil // Accept already wrote the handshake error.
	}
	defer conn.CloseNow()

	ctx, cancel := context.WithCancel(c.Request().Context())
	defer cancel()

	// Subscribe before reading the backlog so no live line is missed;
	// lines that land in both are de-duplicated below.
	live, unsubscribe := s.console.Subscribe(srv.ID)
	defer unsubscribe()

	canCommand := access.has(permConsoleCommand) &&
		srv.Status == database.StatusRunning &&
		(srv.RuntimeMode == "docker" || s.runtime.Running(srv.ID))
	if err := wsjson.Write(ctx, conn, console.Status{
		Type:        "status",
		Status:      srv.Status,
		RuntimeMode: srv.RuntimeMode,
		CanCommand:  canCommand,
	}); err != nil {
		return nil
	}

	// Outbound lines from the hub (process output, command echoes) and,
	// in docker mode, from `docker logs -f`.
	dockerLines := make(chan console.Line, 256)
	if srv.RuntimeMode == "docker" {
		go func() {
			_ = runtime.StreamDockerLogs(ctx, srv.ID, console.BacklogLimit,
				func(stream, text string) {
					select {
					case dockerLines <- console.Line{
						Type: "line", Stream: stream, Text: text, At: time.Now(),
					}:
					case <-ctx.Done():
					}
				})
		}()
	} else {
		backlog, _ := console.ReadBacklog(srv.Workdir)
		for _, line := range backlog {
			if err := wsjson.Write(ctx, conn, line); err != nil {
				return nil
			}
		}
		// Drop live lines already covered by the backlog tail: a line
		// written while the backlog was being read appears in both.
		dropBacklogDuplicates(live, backlog)
	}

	// Viewer -> server: command messages.
	go func() {
		defer cancel()
		for {
			var in console.Incoming
			if err := wsjson.Read(ctx, conn, &in); err != nil {
				return
			}
			if in.Type != "command" {
				continue
			}
			text := strings.TrimRight(in.Text, "\r\n")
			if strings.TrimSpace(text) == "" {
				continue
			}
			if !access.has(permConsoleCommand) {
				_ = wsjson.Write(ctx, conn, console.Error{
					Type:    "error",
					Message: "kamu tidak punya izin console.command untuk server ini",
				})
				continue
			}
			if len(text) > maxCommandLength {
				_ = wsjson.Write(ctx, conn, console.Error{
					Type: "error", Message: "command terlalu panjang",
				})
				continue
			}
			if err := s.sendConsoleCommand(srv, text); err != nil {
				_ = wsjson.Write(ctx, conn, console.Error{
					Type: "error", Message: err.Error(),
				})
				continue
			}
			s.console.Broadcast(srv.ID, console.Line{Stream: "command", Text: text})
		}
	}()

	// Server -> viewer: live lines plus periodic ping so dead
	// connections are noticed.
	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case line := <-live:
			if err := wsjson.Write(ctx, conn, line); err != nil {
				return nil
			}
		case line := <-dockerLines:
			if err := wsjson.Write(ctx, conn, line); err != nil {
				return nil
			}
		case <-ping.C:
			pingCtx, pingCancel := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Ping(pingCtx)
			pingCancel()
			if err != nil {
				return nil
			}
		}
	}
}

type consoleCommandRequest struct {
	Command string `json:"command"`
}

// consoleCommandHandler is the HTTP version of typing in the console:
// POST /api/servers/:id/console/command {"command": "..."}. It works
// with a session or an API key, and echoes the command to live viewers.
func (s *Server) consoleCommandHandler(c echo.Context) error {
	srv, _, ok := s.loadServerPerm(c, permConsoleCommand)
	if !ok {
		return nil
	}
	var req consoleCommandRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "request tidak valid"})
	}
	text := strings.TrimRight(req.Command, "\r\n")
	if strings.TrimSpace(text) == "" {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "command wajib diisi"})
	}
	if len(text) > maxCommandLength {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "command terlalu panjang"})
	}
	if err := s.sendConsoleCommand(srv, text); err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, runtime.ErrNotRunning), errors.Is(err, runtime.ErrStdinUnavailable):
			status = http.StatusConflict
		case errors.Is(err, runtime.ErrDockerUnavailable):
			status = http.StatusServiceUnavailable
		}
		return c.JSON(status, map[string]string{"error": err.Error()})
	}
	s.console.Broadcast(srv.ID, console.Line{Stream: "command", Text: text})
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// sendConsoleCommand delivers one command line to the server stdin.
// It re-reads the server row so a stopped/restarted server answers
// honestly instead of using the state from connect time.
func (s *Server) sendConsoleCommand(srv database.Server, text string) error {
	current, err := s.db.GetServer(srv.ID)
	if err != nil {
		return errors.New("server tidak ditemukan")
	}
	if current.Status != database.StatusRunning {
		return runtime.ErrNotRunning
	}
	if current.RuntimeMode == "docker" {
		return runtime.DockerSendCommand(current.ID, text)
	}
	return s.runtime.SendCommand(current.ID, text)
}

// dropBacklogDuplicates discards buffered live lines that are already
// the tail of the backlog (same texts, in order), re-queueing the rest.
func dropBacklogDuplicates(live chan console.Line, backlog []console.Line) {
	if len(backlog) == 0 {
		return
	}
	var buffered []console.Line
drain:
	for {
		select {
		case line := <-live:
			buffered = append(buffered, line)
		default:
			break drain
		}
	}
	// Longest prefix of buffered that equals a suffix of backlog.
	drop := 0
	for n := len(buffered); n > 0; n-- {
		if n > len(backlog) {
			continue
		}
		match := true
		for i := 0; i < n; i++ {
			if buffered[i].Text != backlog[len(backlog)-n+i].Text {
				match = false
				break
			}
		}
		if match {
			drop = n
			break
		}
	}
	// Re-queue the rest; the buffer held them before and producers are
	// non-blocking, but stay bounded anyway.
	for _, line := range buffered[drop:] {
		select {
		case live <- line:
		default:
		}
	}
}
