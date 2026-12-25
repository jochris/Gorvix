package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

type scheduleJSON struct {
	ID         int64   `json:"id"`
	ServerID   string  `json:"server_id"`
	Name       string  `json:"name"`
	Cron       string  `json:"cron"`
	Action     string  `json:"action"`
	Command    string  `json:"command"`
	Enabled    bool    `json:"enabled"`
	LastRunAt  *string `json:"last_run_at"`
	LastStatus string  `json:"last_status"`
	CreatedAt  string  `json:"created_at"`
}

func decodeSchedule(t *testing.T, body []byte) scheduleJSON {
	t.Helper()
	var out struct {
		Schedule scheduleJSON `json:"schedule"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode schedule: %v body=%s", err, body)
	}
	return out.Schedule
}

func TestScheduleCRUDAndValidation(t *testing.T) {
	h := newTestServer(t)
	cookie := loginCookie(t, h)
	srv := createServerViaAPI(t, h, cookie, "jadwal", "")
	base := "/api/servers/" + srv.ID + "/schedules"

	// Empty list is [], not null.
	rec := do(t, h, http.MethodGet, base, "", cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"schedules":[]`) {
		t.Fatalf("empty schedules: code=%d body=%s", rec.Code, rec.Body)
	}

	// Create with every field; last_run_at starts null.
	rec = do(t, h, http.MethodPost, base,
		`{"name":"restart malam","cron":"0 3 * * *","action":"restart","command":"","enabled":true}`, cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create schedule: code=%d body=%s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), `"last_run_at":null`) {
		t.Fatalf("last_run_at must start null: %s", rec.Body)
	}
	sch := decodeSchedule(t, rec.Body.Bytes())
	if sch.ID == 0 || sch.ServerID != srv.ID || sch.Name != "restart malam" ||
		sch.Cron != "0 3 * * *" || sch.Action != "restart" || !sch.Enabled || sch.CreatedAt == "" {
		t.Fatalf("schedule: %+v", sch)
	}

	// Enabled defaults to true when absent; command action keeps command.
	rec = do(t, h, http.MethodPost, base,
		`{"name":"say hi","cron":"*/15 * * * *","action":"command","command":"say halo"}`, cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create command schedule: code=%d body=%s", rec.Code, rec.Body)
	}
	cmdSch := decodeSchedule(t, rec.Body.Bytes())
	if !cmdSch.Enabled || cmdSch.Command != "say halo" {
		t.Fatalf("command schedule: %+v", cmdSch)
	}

	// Validation errors are clear 400s.
	invalid := []string{
		`{"name":"","cron":"0 3 * * *","action":"restart"}`,
		`{"name":"x","cron":"0 3 * *","action":"restart"}`,     // 4 fields
		`{"name":"x","cron":"0 3 * * * *","action":"restart"}`, // 6 fields
		`{"name":"x","cron":"61 * * * *","action":"restart"}`,  // minute range
		`{"name":"x","cron":"* 24 * * *","action":"restart"}`,  // hour range
		`{"name":"x","cron":"* * 0 * *","action":"restart"}`,   // day-of-month range
		`{"name":"x","cron":"* * * 13 *","action":"restart"}`,  // month range
		`{"name":"x","cron":"* * * * 8","action":"restart"}`,   // day-of-week range
		`{"name":"x","cron":"*/0 * * * *","action":"restart"}`, // zero step
		`{"name":"x","cron":"5-1 * * * *","action":"restart"}`, // reversed range
		`{"name":"x","cron":"a * * * *","action":"restart"}`,   // not a number
		`{"name":"x","cron":"0 3 * * *","action":"meledak"}`,   // unknown action
		`{"name":"x","cron":"0 3 * * *","action":"command"}`,   // command required
		`{"name":"x","cron":"0 3 * * *","action":"command","command":"  "}`,
	}
	for _, body := range invalid {
		if rec := do(t, h, http.MethodPost, base, body, cookie); rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid schedule %s: code=%d body=%s, want 400", body, rec.Code, rec.Body)
		}
	}

	// PATCH partial fields; the rest stays.
	rec = do(t, h, http.MethodPatch, fmt.Sprintf("%s/%d", base, sch.ID),
		`{"enabled":false,"cron":"30 4 * * 1-5"}`, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch schedule: code=%d body=%s", rec.Code, rec.Body)
	}
	patched := decodeSchedule(t, rec.Body.Bytes())
	if patched.Enabled || patched.Cron != "30 4 * * 1-5" || patched.Name != "restart malam" ||
		patched.Action != "restart" {
		t.Fatalf("patched schedule: %+v", patched)
	}
	// PATCH to an invalid cron is rejected and changes nothing.
	if rec := do(t, h, http.MethodPatch, fmt.Sprintf("%s/%d", base, sch.ID),
		`{"cron":"bukan cron"}`, cookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("patch invalid cron: code=%d body=%s", rec.Code, rec.Body)
	}
	// PATCH action command without a command is rejected (merged state).
	if rec := do(t, h, http.MethodPatch, fmt.Sprintf("%s/%d", base, sch.ID),
		`{"action":"command"}`, cookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("patch to command without command: code=%d body=%s", rec.Code, rec.Body)
	}
	// Switching away from command clears the stored command.
	rec = do(t, h, http.MethodPatch, fmt.Sprintf("%s/%d", base, cmdSch.ID),
		`{"action":"backup"}`, cookie)
	if rec.Code != http.StatusOK || decodeSchedule(t, rec.Body.Bytes()).Command != "" {
		t.Fatalf("patch command->backup: code=%d body=%s", rec.Code, rec.Body)
	}

	// Missing schedule 404s on patch/delete.
	if rec := do(t, h, http.MethodPatch, base+"/99999", `{"enabled":true}`, cookie); rec.Code != http.StatusNotFound {
		t.Fatalf("patch missing schedule: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodDelete, base+"/99999", "", cookie); rec.Code != http.StatusNotFound {
		t.Fatalf("delete missing schedule: code=%d body=%s", rec.Code, rec.Body)
	}

	// List shows both, delete removes one.
	rec = do(t, h, http.MethodGet, base, "", cookie)
	var list struct {
		Schedules []scheduleJSON `json:"schedules"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Schedules) != 2 {
		t.Fatalf("list schedules: err=%v body=%s", err, rec.Body)
	}
	if rec := do(t, h, http.MethodDelete, fmt.Sprintf("%s/%d", base, sch.ID), "", cookie); rec.Code != http.StatusOK {
		t.Fatalf("delete schedule: code=%d body=%s", rec.Code, rec.Body)
	}
	rec = do(t, h, http.MethodGet, base, "", cookie)
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Schedules) != 1 {
		t.Fatalf("list after delete: err=%v body=%s", err, rec.Body)
	}
}

// Backup and schedule endpoints of someone else's server answer 404,
// exactly like a missing server.
func TestBackupScheduleOwnership(t *testing.T) {
	h := newTestServer(t)
	admin := loginCookie(t, h)
	createUserViaAPI(t, h, admin,
		`{"email":"a@gorvix.local","password":"password-a","max_servers":5,"max_memory_mb":4096,"max_cpu_percent":400}`)
	createUserViaAPI(t, h, admin,
		`{"email":"b@gorvix.local","password":"password-b","max_servers":5,"max_memory_mb":4096,"max_cpu_percent":400}`)
	cookieA := loginAs(t, h, "a@gorvix.local", "password-a")
	cookieB := loginAs(t, h, "b@gorvix.local", "password-b")

	srv := createServerViaAPI(t, h, cookieA, "milik-a", "")
	base := "/api/servers/" + srv.ID
	// A makes a backup and a schedule so B has real targets to poke.
	if rec := do(t, h, http.MethodPost, base+"/backups", `{"name":"punya-a"}`, cookieA); rec.Code != http.StatusCreated {
		t.Fatalf("A create backup: code=%d body=%s", rec.Code, rec.Body)
	}
	rec := do(t, h, http.MethodPost, base+"/schedules",
		`{"name":"jadwal-a","cron":"0 3 * * *","action":"restart","enabled":true}`, cookieA)
	if rec.Code != http.StatusCreated {
		t.Fatalf("A create schedule: code=%d body=%s", rec.Code, rec.Body)
	}
	sch := decodeSchedule(t, rec.Body.Bytes())

	attempts := []struct{ method, path, body string }{
		{http.MethodGet, base + "/backups", ""},
		{http.MethodPost, base + "/backups", `{"name":"punya-b"}`},
		{http.MethodGet, base + "/backups/punya-a.tar.gz/download", ""},
		{http.MethodPost, base + "/backups/punya-a.tar.gz/restore", ""},
		{http.MethodDelete, base + "/backups/punya-a.tar.gz", ""},
		{http.MethodGet, base + "/schedules", ""},
		{http.MethodPost, base + "/schedules", `{"name":"x","cron":"0 3 * * *","action":"stop"}`},
		{http.MethodPatch, fmt.Sprintf("%s/schedules/%d", base, sch.ID), `{"enabled":false}`},
		{http.MethodDelete, fmt.Sprintf("%s/schedules/%d", base, sch.ID), ""},
		{http.MethodPost, base + "/console/command", `{"command":"say halo"}`},
	}
	for _, a := range attempts {
		rec := do(t, h, a.method, a.path, a.body, cookieB)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "server tidak ditemukan") {
			t.Fatalf("B %s %s: code=%d body=%s, want 404 server tidak ditemukan",
				a.method, a.path, rec.Code, rec.Body)
		}
	}
	// A's backup and schedule survived; admin can reach them.
	if got := listBackupsViaAPI(t, h, cookieA, srv.ID); len(got) != 1 {
		t.Fatalf("A backups after B attempts: %+v", got)
	}
	if rec := do(t, h, http.MethodGet, base+"/schedules", "", admin); rec.Code != http.StatusOK {
		t.Fatalf("admin list schedules: code=%d body=%s", rec.Code, rec.Body)
	}
	// A schedule id from A's server does not resolve under B's own server.
	srvB := createServerViaAPI(t, h, cookieB, "milik-b", "")
	rec = do(t, h, http.MethodPatch,
		fmt.Sprintf("/api/servers/%s/schedules/%d", srvB.ID, sch.ID), `{"enabled":false}`, cookieB)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-server schedule patch: code=%d body=%s", rec.Code, rec.Body)
	}
}
