package console_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jochris/gorvix/backend/internal/console"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		stream string
		text   string
		kind   string
	}{
		{"stdout", "server siap", "stdout"},
		{"stderr", "Error: gagal", "stderr"},
		{"error", "command gagal", "stderr"},
		{"command", "say halo", "command"},
		{"system", "[gorvix] start 2026-12-26T09:00:00+07:00: npm start", "system-start"},
		{"system", "[gorvix] exit 2026-12-26T09:01:00+07:00: exit status 1", "system-exit"},
		{"system", "[gorvix] RAM 600 MB melewati limit 512 MB, server dimatikan", "system"},
		{"system", "[gorvix] server dimulai (docker)", "system-start"},
		{"system", "[gorvix] server dihentikan (docker)", "system-exit"},
		{"log", "[gorvix] start 2026-12-26T09:00:00+07:00: npm start", "system-start"},
		{"log", "output lama", "stdout"},
	}
	for _, tc := range cases {
		if got := console.Classify(tc.stream, tc.text); got != tc.kind {
			t.Errorf("console.Classify(%q, %q) = %q, want %q", tc.stream, tc.text, got, tc.kind)
		}
	}
}

func TestReadBacklogKinds(t *testing.T) {
	dir := t.TempDir()
	log := "[gorvix] start 2026-12-26T09:00:00+07:00: npm start\n" +
		"bot online\n" +
		"[gorvix] exit 2026-12-26T09:01:00+07:00: exit status 1\n"
	if err := os.WriteFile(filepath.Join(dir, ".gorvix.log"), []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	lines, err := console.ReadBacklog(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct{ stream, kind string }{
		{"system", "system-start"},
		{"stdout", "stdout"},
		{"system", "system-exit"},
	}
	if len(lines) != len(want) {
		t.Fatalf("lines = %d, want %d: %+v", len(lines), len(want), lines)
	}
	for i, line := range lines {
		if line.Stream != want[i].stream || line.Kind != want[i].kind || !line.Backlog {
			t.Errorf("line %d = %+v, want stream %q kind %q backlog", i, line, want[i].stream, want[i].kind)
		}
	}
}

func TestBroadcastFillsKind(t *testing.T) {
	hub := console.NewHub()
	ch, unsubscribe := hub.Subscribe("srv")
	defer unsubscribe()
	hub.Broadcast("srv", console.Line{Stream: "command", Text: "say halo"})
	line := <-ch
	if line.Kind != "command" || line.Type != "line" {
		t.Fatalf("broadcast line = %+v", line)
	}
}
