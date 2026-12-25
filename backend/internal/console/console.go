// Package console will stream server console output over WebSocket (tahap 3).
// Tahap 1 only defines the basic types.
package console

import (
	"errors"
	"time"

	"github.com/coder/websocket"
)

// ErrNotImplemented is returned by console operations in tahap 2.
var ErrNotImplemented = errors.New("console: not implemented (tahap 3)")

// Line is a single line of console output.
type Line struct {
	Stream string    `json:"stream"` // "stdout" or "stderr"
	Text   string    `json:"text"`
	At     time.Time `json:"at"`
}

// Session is one attached console WebSocket connection.
type Session struct {
	ID       string
	ServerID string
	Conn     *websocket.Conn
}

// Hub fans console lines out to attached sessions (tahap 3).
type Hub struct{}

// Attach registers a session for a server's console.
func (h *Hub) Attach(Session) error { return ErrNotImplemented }

// Broadcast sends a line to all sessions attached to a server.
func (h *Hub) Broadcast(serverID string, line Line) error { return ErrNotImplemented }
