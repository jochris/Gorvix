// Package console streams server console output to attached viewers.
//
// Wire protocol (JSON over WebSocket, GET /api/servers/:id/console):
//
//	server -> client: {"type":"status","status":"running","runtime_mode":"process","can_command":true}
//	server -> client: {"type":"line","stream":"stdout|stderr|system|command|log","text":"...","at":"...","backlog":true}
//	server -> client: {"type":"error","message":"..."}
//	client -> server: {"type":"command","text":"say halo"}
//
// On connect the server sends one status message, then up to
// BacklogLimit backlog lines from the server's .gorvix.log (process mode)
// or `docker logs --tail` (docker mode), then live lines as they happen.
// One server may have many viewers at once; a slow viewer drops lines
// instead of blocking the server process.
package console

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// BacklogLimit is how many past log lines are sent when a viewer connects.
const BacklogLimit = 200

// backlogMaxBytes caps how much of the log file is read for the backlog.
const backlogMaxBytes = 256 << 10

// Line is a single line of console output.
type Line struct {
	Type    string    `json:"type"`   // always "line"
	Stream  string    `json:"stream"` // stdout, stderr, system, command, log
	Text    string    `json:"text"`
	At      time.Time `json:"at,omitzero"`
	Backlog bool      `json:"backlog,omitempty"`
}

// Status is sent once when a viewer connects.
type Status struct {
	Type        string `json:"type"` // always "status"
	Status      string `json:"status"`
	RuntimeMode string `json:"runtime_mode"`
	CanCommand  bool   `json:"can_command"`
}

// Error is sent to one viewer when its command cannot be delivered.
type Error struct {
	Type    string `json:"type"` // always "error"
	Message string `json:"message"`
}

// Incoming is a message from a viewer.
type Incoming struct {
	Type string `json:"type"` // "command"
	Text string `json:"text"`
}

// Hub fans console lines out to the viewers of each server.
type Hub struct {
	mu   sync.Mutex
	subs map[string]map[chan Line]struct{}
}

// NewHub builds an empty Hub.
func NewHub() *Hub {
	return &Hub{subs: map[string]map[chan Line]struct{}{}}
}

// Subscribe registers a viewer for a server's live lines. The returned
// function unregisters it and must be called when the viewer disconnects.
func (h *Hub) Subscribe(serverID string) (chan Line, func()) {
	ch := make(chan Line, 256)
	h.mu.Lock()
	if h.subs[serverID] == nil {
		h.subs[serverID] = map[chan Line]struct{}{}
	}
	h.subs[serverID][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs[serverID], ch)
		if len(h.subs[serverID]) == 0 {
			delete(h.subs, serverID)
		}
		h.mu.Unlock()
	}
}

// Broadcast sends a line to every viewer of a server. Viewers that fall
// behind drop lines rather than stall the producer.
func (h *Hub) Broadcast(serverID string, line Line) {
	if line.Type == "" {
		line.Type = "line"
	}
	if line.At.IsZero() {
		line.At = time.Now()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[serverID] {
		select {
		case ch <- line:
		default:
		}
	}
}

// Viewers reports how many viewers are attached to a server.
func (h *Hub) Viewers(serverID string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs[serverID])
}

// ReadBacklog returns the last BacklogLimit lines of <workdir>/.gorvix.log.
// A missing log file yields no lines and no error.
func ReadBacklog(workdir string) ([]Line, error) {
	f, err := os.Open(filepath.Join(workdir, ".gorvix.log"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	start := info.Size() - backlogMaxBytes
	if start < 0 {
		start = 0
	}
	buf := make([]byte, info.Size()-start)
	if _, err := f.ReadAt(buf, start); err != nil && len(buf) == 0 {
		return nil, err
	}
	text := string(buf)
	if start > 0 {
		// Drop the partial first line from the seek into the middle.
		if idx := strings.IndexByte(text, '\n'); idx >= 0 {
			text = text[idx+1:]
		}
	}
	raw := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(raw) > BacklogLimit {
		raw = raw[len(raw)-BacklogLimit:]
	}
	lines := make([]Line, 0, len(raw))
	for _, r := range raw {
		if r == "" && len(raw) == 1 {
			continue
		}
		lines = append(lines, Line{
			Type:    "line",
			Stream:  "log",
			Text:    strings.TrimSuffix(r, "\r"),
			Backlog: true,
		})
	}
	return lines, nil
}
