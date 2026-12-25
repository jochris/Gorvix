package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jochris/gorvix/backend/internal/config"
	"github.com/jochris/gorvix/backend/internal/database"
)

func TestParseCronValidAndMatches(t *testing.T) {
	// 2026-12-26 is a Saturday.
	saturday := time.Date(2026, 12, 26, 3, 30, 0, 0, time.Local)
	if saturday.Weekday() != time.Saturday {
		t.Fatalf("test date weekday: %v", saturday.Weekday())
	}
	cases := []struct {
		expr  string
		at    time.Time
		match bool
	}{
		{"* * * * *", saturday, true},
		{"30 3 * * *", saturday, true},
		{"31 3 * * *", saturday, false},
		{"30 4 * * *", saturday, false},
		{"*/15 * * * *", saturday, true}, // minute 30
		{"*/7 * * * *", saturday, false}, // 0,7,14,21,28,35...
		{"0,30 * * * *", saturday, true}, // list
		{"15,45 * * * *", saturday, false},
		{"0-30 * * * *", saturday, true}, // range, inclusive
		{"31-59 * * * *", saturday, false},
		{"0-59/10 * * * *", saturday, true},
		{"30 3 26 12 *", saturday, true},
		{"30 3 25 12 *", saturday, false},
		{"30 3 * 11 *", saturday, false},
		{"30 3 * * 6", saturday, true},  // Saturday
		{"30 3 * * 0", saturday, false}, // Sunday
		{"30 3 * * 7", saturday, false}, // Sunday as 7
		{"30 3 * * 1-5", saturday, false},
		// Both day fields restricted: classic cron OR semantics.
		{"30 3 26 * 1", saturday, true}, // date matches, weekday doesn't
		{"30 3 1 * 6", saturday, true},  // weekday matches, date doesn't
		{"30 3 1 * 1", saturday, false}, // neither matches
		{"30 3 26 * 6", saturday, true}, // both match
	}
	for _, tc := range cases {
		spec, err := parseCron(tc.expr)
		if err != nil {
			t.Fatalf("parseCron(%q): %v", tc.expr, err)
		}
		if got := spec.matches(tc.at); got != tc.match {
			t.Fatalf("cron %q at %v: matches=%v want %v", tc.expr, tc.at, got, tc.match)
		}
	}
	// Sunday as 7 matches a Sunday.
	sunday := time.Date(2026, 12, 27, 0, 0, 0, 0, time.Local)
	for _, expr := range []string{"0 0 * * 0", "0 0 * * 7"} {
		spec, err := parseCron(expr)
		if err != nil || !spec.matches(sunday) {
			t.Fatalf("cron %q on Sunday: err=%v matches=%v", expr, err, spec.matches(sunday))
		}
	}
}

func TestParseCronInvalid(t *testing.T) {
	invalid := []string{
		"", "* * * *", "* * * * * *",
		"60 * * * *", "* 24 * * *", "* * 0 * *", "* * 32 * *",
		"* * * 0 *", "* * * 13 *", "* * * * 8",
		"*/0 * * * *", "*/-1 * * * *", "*/x * * * *",
		"5-1 * * * *", "1-2-3 * * * *", "1,,2 * * * *", ", * * * *",
		"a * * * *", "* * * jan *", "* * * * mon",
		"-5 * * * *", "5- * * * *", "/5 * * * *",
	}
	for _, expr := range invalid {
		if _, err := parseCron(expr); err == nil {
			t.Fatalf("parseCron(%q) must fail", expr)
		}
	}
}

// internalTestServer builds a Server (not just the handler) so tests can
// drive runDueSchedules directly, plus an admin session cookie.
func internalTestServer(t *testing.T) (*Server, *http.Cookie) {
	t.Helper()
	dir := t.TempDir()
	imagesDir := filepath.Join(dir, "images")
	if err := os.MkdirAll(filepath.Join(imagesDir, "nodejs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(imagesDir, "nodejs", "Dockerfile"), []byte("FROM node\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		Addr: ":0", DBPath: filepath.Join(dir, "gorvix.db"),
		AdminEmail: "admin@gorvix.local", AdminPassword: "gorvix-admin",
		ImagesDir: imagesDir, DataDir: filepath.Join(dir, "data"),
	}
	db, err := database.Open(cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.SeedAdmin(cfg.AdminEmail, cfg.AdminPassword); err != nil {
		t.Fatal(err)
	}
	s := New(cfg, db)
	rec := internalDo(t, s, http.MethodPost, "/api/auth/login",
		`{"email":"admin@gorvix.local","password":"gorvix-admin"}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login: code=%d body=%s", rec.Code, rec.Body)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == "gorvix_session" {
			return s, c
		}
	}
	t.Fatal("no session cookie")
	return nil, nil
}

func internalDo(t *testing.T, s *Server, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func internalCreateServer(t *testing.T, s *Server, cookie *http.Cookie, name, startup string) (id, workdir string) {
	t.Helper()
	body := fmt.Sprintf(
		`{"name":%q,"egg":"nodejs","runtime_mode":"process","startup_command":%q}`, name, startup)
	rec := internalDo(t, s, http.MethodPost, "/api/servers", body, cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create server: code=%d body=%s", rec.Code, rec.Body)
	}
	var out struct {
		Server struct {
			ID      string `json:"id"`
			Workdir string `json:"workdir"`
		} `json:"server"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out.Server.ID, out.Server.Workdir
}

func internalCreateSchedule(t *testing.T, s *Server, cookie *http.Cookie, serverID, body string) int64 {
	t.Helper()
	rec := internalDo(t, s, http.MethodPost, "/api/servers/"+serverID+"/schedules", body, cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create schedule: code=%d body=%s", rec.Code, rec.Body)
	}
	var out struct {
		Schedule struct {
			ID int64 `json:"id"`
		} `json:"schedule"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out.Schedule.ID
}

func TestRunDueSchedulesActions(t *testing.T) {
	s, cookie := internalTestServer(t)
	id, workdir := internalCreateServer(t, s, cookie, "sched",
		`while read line; do echo "got:$line"; done`)
	if err := os.WriteFile(filepath.Join(workdir, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	base := "/api/servers/" + id

	backupID := internalCreateSchedule(t, s, cookie, id,
		`{"name":"backup","cron":"* * * * *","action":"backup","enabled":true}`)
	commandID := internalCreateSchedule(t, s, cookie, id,
		`{"name":"cmd","cron":"* * * * *","action":"command","command":"halo-schedule","enabled":true}`)
	disabledID := internalCreateSchedule(t, s, cookie, id,
		`{"name":"off","cron":"* * * * *","action":"backup","enabled":false}`)
	// Due only at minute 59 of hour 23; the test runs at 10:30.
	notDueID := internalCreateSchedule(t, s, cookie, id,
		`{"name":"nanti","cron":"59 23 * * *","action":"backup","enabled":true}`)

	now := time.Date(2026, 12, 26, 10, 30, 15, 0, time.Local)
	s.runDueSchedules(now)

	// Backup action ran; command action failed clearly (server stopped).
	backups, err := s.listBackups(id)
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups after runDue: %v %+v", err, backups)
	}
	sch, err := s.db.GetSchedule(id, backupID)
	if err != nil || sch.LastStatus != "ok" || sch.LastRunAt == nil ||
		!sameMinute(*sch.LastRunAt, now) {
		t.Fatalf("backup schedule state: err=%v %+v", err, sch)
	}
	sch, _ = s.db.GetSchedule(id, commandID)
	if !strings.HasPrefix(sch.LastStatus, "error:") ||
		!strings.Contains(sch.LastStatus, "tidak berjalan") {
		t.Fatalf("command schedule on stopped server: %+v", sch)
	}
	// Disabled and not-due schedules did not run.
	for _, sid := range []int64{disabledID, notDueID} {
		sch, _ = s.db.GetSchedule(id, sid)
		if sch.LastRunAt != nil || sch.LastStatus != "" {
			t.Fatalf("schedule %d must not have run: %+v", sid, sch)
		}
	}

	// Same minute again: nothing runs twice.
	s.runDueSchedules(now.Add(30 * time.Second))
	if backups, _ := s.listBackups(id); len(backups) != 1 {
		t.Fatalf("double run in same minute: %d backups", len(backups))
	}
	// Next minute: due again.
	s.runDueSchedules(now.Add(time.Minute))
	if backups, _ := s.listBackups(id); len(backups) != 2 {
		t.Fatalf("next minute run: %d backups", len(backups))
	}

	// Start the server; the command schedule now delivers to stdin.
	if rec := internalDo(t, s, http.MethodPost, base+"/start", "", cookie); rec.Code != http.StatusOK {
		t.Fatalf("start: code=%d body=%s", rec.Code, rec.Body)
	}
	defer internalDo(t, s, http.MethodPost, base+"/stop", "", cookie)
	s.runDueSchedules(now.Add(2 * time.Minute))
	sch, _ = s.db.GetSchedule(id, commandID)
	if sch.LastStatus != "ok" {
		t.Fatalf("command schedule on running server: %+v", sch)
	}
	logPath := filepath.Join(workdir, ".gorvix.log")
	deadline := time.Now().Add(5 * time.Second)
	for {
		data, _ := os.ReadFile(logPath)
		if strings.Contains(string(data), "got:halo-schedule") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("schedule command did not reach stdin, log: %s", data)
		}
		time.Sleep(50 * time.Millisecond)
	}

	// Restart action: server stays running with a fresh pid.
	restartID := internalCreateSchedule(t, s, cookie, id,
		`{"name":"restart","cron":"* * * * *","action":"restart","enabled":true}`)
	before, _ := s.db.GetServer(id)
	s.runDueSchedules(now.Add(3 * time.Minute))
	after, _ := s.db.GetServer(id)
	sch, _ = s.db.GetSchedule(id, restartID)
	if sch.LastStatus != "ok" || after.Status != database.StatusRunning ||
		after.PID == 0 || after.PID == before.PID {
		t.Fatalf("restart schedule: status=%q before=%+v after=%+v", sch.LastStatus, before, after)
	}

	// Stop then start actions.
	stopID := internalCreateSchedule(t, s, cookie, id,
		`{"name":"stop","cron":"* * * * *","action":"stop","enabled":true}`)
	s.runDueSchedules(now.Add(4 * time.Minute))
	sch, _ = s.db.GetSchedule(id, stopID)
	srv, _ := s.db.GetServer(id)
	if sch.LastStatus != "ok" || srv.Status != database.StatusStopped {
		t.Fatalf("stop schedule: status=%q server=%+v", sch.LastStatus, srv)
	}
	// The restart schedule also fired that minute and started it again
	// before stop ran (id order), so stop is the final state. Disable
	// restart, then a start schedule brings it back up.
	if rec := internalDo(t, s, http.MethodPatch,
		fmt.Sprintf("%s/schedules/%d", base, restartID), `{"enabled":false}`, cookie); rec.Code != http.StatusOK {
		t.Fatalf("disable restart: code=%d body=%s", rec.Code, rec.Body)
	}
	startID := internalCreateSchedule(t, s, cookie, id,
		`{"name":"start","cron":"* * * * *","action":"start","enabled":true}`)
	s.runDueSchedules(now.Add(5 * time.Minute))
	sch, _ = s.db.GetSchedule(id, startID)
	srv, _ = s.db.GetServer(id)
	if sch.LastStatus != "ok" || srv.Status != database.StatusRunning {
		t.Fatalf("start schedule: status=%q server=%+v", sch.LastStatus, srv)
	}
	// Starting an already-running server records a clear error
	// (disable the stop schedule first so it cannot stop it beforehand).
	if rec := internalDo(t, s, http.MethodPatch,
		fmt.Sprintf("%s/schedules/%d", base, stopID), `{"enabled":false}`, cookie); rec.Code != http.StatusOK {
		t.Fatalf("disable stop: code=%d body=%s", rec.Code, rec.Body)
	}
	s.runDueSchedules(now.Add(6 * time.Minute))
	sch, _ = s.db.GetSchedule(id, startID)
	if !strings.Contains(sch.LastStatus, "sudah berjalan") {
		t.Fatalf("start while running: %+v", sch)
	}
}
