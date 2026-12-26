package console

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const BacklogLimit = 200

const backlogMaxBytes = 256 << 10

type Line struct {
	Type    string    `json:"type"`
	Stream  string    `json:"stream"`
	Kind    string    `json:"kind"`
	Text    string    `json:"text"`
	At      time.Time `json:"at,omitzero"`
	Backlog bool      `json:"backlog,omitempty"`
}

func Classify(stream, text string) string {
	switch stream {
	case "command":
		return "command"
	case "stderr", "error":
		return "stderr"
	case "system":
		return systemKind(text)
	}
	if strings.HasPrefix(text, "[gorvix]") {
		return systemKind(text)
	}
	return "stdout"
}

func systemKind(text string) string {
	switch {
	case strings.HasPrefix(text, "[gorvix] start"),
		strings.Contains(text, "server dimulai"):
		return "system-start"
	case strings.HasPrefix(text, "[gorvix] exit"),
		strings.Contains(text, "server dihentikan"):
		return "system-exit"
	default:
		return "system"
	}
}

type Status struct {
	Type        string `json:"type"`
	Status      string `json:"status"`
	RuntimeMode string `json:"runtime_mode"`
	CanCommand  bool   `json:"can_command"`
}

type Error struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

type Incoming struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type Hub struct {
	mu   sync.Mutex
	subs map[string]map[chan Line]struct{}
}

func NewHub() *Hub {
	return &Hub{subs: map[string]map[chan Line]struct{}{}}
}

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

func (h *Hub) Broadcast(serverID string, line Line) {
	if line.Type == "" {
		line.Type = "line"
	}
	if line.Kind == "" {
		line.Kind = Classify(line.Stream, line.Text)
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

func (h *Hub) Viewers(serverID string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs[serverID])
}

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
		text := strings.TrimSuffix(r, "\r")
		kind := Classify("log", text)
		stream := "stdout"
		if kind != "stdout" {
			stream = "system"
		}
		lines = append(lines, Line{
			Type:    "line",
			Stream:  stream,
			Kind:    kind,
			Text:    text,
			Backlog: true,
		})
	}
	return lines, nil
}
