package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type cloneServerJSON struct {
	ID              string            `json:"id"`
	UserID          int64             `json:"user_id"`
	Name            string            `json:"name"`
	Egg             string            `json:"egg"`
	RuntimeMode     string            `json:"runtime_mode"`
	Status          string            `json:"status"`
	StartupCommand  string            `json:"startup_command"`
	Env             map[string]string `json:"env"`
	MemoryLimitMB   int               `json:"memory_limit_mb"`
	CPULimitPercent int               `json:"cpu_limit_percent"`
	Port            int               `json:"port"`
	Workdir         string            `json:"workdir"`
}

func decodeCloneServer(t *testing.T, body []byte) cloneServerJSON {
	t.Helper()
	var out struct {
		Server cloneServerJSON `json:"server"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode clone server: %v body=%s", err, body)
	}
	return out.Server
}

func TestCloneServer(t *testing.T) {
	h, admin, owner, sub, stranger, srv, subUser := stage7Setup(t)
	addSubuser(t, h, owner, srv.ID,
		fmt.Sprintf(`{"email":"sub@gorvix.local","permissions":["console.view"]}`))
	_ = subUser

	// Source workdir: files, a nested folder, the console log, and
	// symlinks pointing outside (must not be followed or recreated).
	writeWorkdirFile(t, srv.Workdir, "index.js", "console.log('halo')\n")
	writeWorkdirFile(t, srv.Workdir, "data/config.json", `{"a":1}`)
	writeWorkdirFile(t, srv.Workdir, ".gorvix.log", "log lama\n")
	outside := filepath.Join(t.TempDir(), "rahasia.txt")
	if err := os.WriteFile(outside, []byte("rahasia"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(srv.Workdir, "link.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(srv.Workdir, "linkdir")); err != nil {
		t.Fatal(err)
	}

	// Subuser 403, stranger 404.
	if rec := do(t, h, http.MethodPost, "/api/servers/"+srv.ID+"/clone", `{}`, sub); rec.Code != http.StatusForbidden {
		t.Fatalf("clone as subuser: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, "/api/servers/"+srv.ID+"/clone", `{}`, stranger); rec.Code != http.StatusNotFound {
		t.Fatalf("clone as stranger: code=%d body=%s", rec.Code, rec.Body)
	}

	// Owner clones with the default name.
	rec := do(t, h, http.MethodPost, "/api/servers/"+srv.ID+"/clone", `{}`, owner)
	if rec.Code != http.StatusCreated {
		t.Fatalf("clone: code=%d body=%s", rec.Code, rec.Body)
	}
	clone := decodeCloneServer(t, rec.Body.Bytes())
	src := decodeCloneServer(t, do(t, h, http.MethodGet, "/api/servers/"+srv.ID, "", owner).Body.Bytes())

	if clone.ID == src.ID || clone.Name != src.Name+" salinan" {
		t.Fatalf("clone identity: %+v src=%+v", clone, src)
	}
	if clone.UserID != src.UserID || clone.Egg != src.Egg ||
		clone.RuntimeMode != src.RuntimeMode ||
		clone.StartupCommand != src.StartupCommand ||
		clone.MemoryLimitMB != src.MemoryLimitMB ||
		clone.CPULimitPercent != src.CPULimitPercent {
		t.Fatalf("clone config differs: clone=%+v src=%+v", clone, src)
	}
	if clone.Status != "stopped" || clone.Port == src.Port || clone.Port == 0 {
		t.Fatalf("clone status/port: status=%s port=%d src port=%d",
			clone.Status, clone.Port, src.Port)
	}
	if got := readWorkdirFile(t, clone.Workdir, "index.js"); got != "console.log('halo')\n" {
		t.Fatalf("clone index.js = %q", got)
	}
	if got := readWorkdirFile(t, clone.Workdir, "data/config.json"); got != `{"a":1}` {
		t.Fatalf("clone config.json = %q", got)
	}
	for _, absent := range []string{".gorvix.log", "link.txt", "linkdir"} {
		if _, err := os.Lstat(filepath.Join(clone.Workdir, absent)); !os.IsNotExist(err) {
			t.Fatalf("clone should not contain %s (err=%v)", absent, err)
		}
	}

	// Custom name via body; admin cloning someone else's server keeps
	// the original owner.
	rec = do(t, h, http.MethodPost, "/api/servers/"+srv.ID+"/clone",
		`{"name":"salinan-admin"}`, admin)
	if rec.Code != http.StatusCreated {
		t.Fatalf("admin clone: code=%d body=%s", rec.Code, rec.Body)
	}
	adminClone := decodeCloneServer(t, rec.Body.Bytes())
	if adminClone.Name != "salinan-admin" || adminClone.UserID != src.UserID {
		t.Fatalf("admin clone: %+v want name salinan-admin owner %d", adminClone, src.UserID)
	}
}

func TestCloneQuota(t *testing.T) {
	h := newTestServer(t)
	admin := loginCookie(t, h)

	// Server-count quota: max 1 server, already has 1.
	createUserViaAPI(t, h, admin,
		`{"email":"penuh@gorvix.local","password":"password-penuh","max_servers":1,"max_memory_mb":4096,"max_cpu_percent":400}`)
	penuh := loginAs(t, h, "penuh@gorvix.local", "password-penuh")
	srv := createServerViaAPI(t, h, penuh, "satu-satunya", "")
	if rec := do(t, h, http.MethodPost, "/api/servers/"+srv.ID+"/clone", `{}`, penuh); rec.Code != http.StatusForbidden ||
		!strings.Contains(rec.Body.String(), "kuota server") {
		t.Fatalf("clone over server quota: code=%d body=%s", rec.Code, rec.Body)
	}

	// RAM quota: room for more servers but not another 512 MB.
	createUserViaAPI(t, h, admin,
		`{"email":"ram@gorvix.local","password":"password-ram","max_servers":5,"max_memory_mb":512,"max_cpu_percent":400}`)
	ram := loginAs(t, h, "ram@gorvix.local", "password-ram")
	srv = createServerViaAPI(t, h, ram, "makan-ram", "")
	if rec := do(t, h, http.MethodPost, "/api/servers/"+srv.ID+"/clone", `{}`, ram); rec.Code != http.StatusForbidden ||
		!strings.Contains(rec.Body.String(), "kuota RAM") {
		t.Fatalf("clone over RAM quota: code=%d body=%s", rec.Code, rec.Body)
	}
}

type activityJSON struct {
	ID        int64  `json:"id"`
	UserID    int64  `json:"user_id"`
	Email     string `json:"email"`
	Action    string `json:"action"`
	Detail    string `json:"detail"`
	CreatedAt string `json:"created_at"`
}

func fetchActivity(t *testing.T, h http.Handler, cookie *http.Cookie, path string) []activityJSON {
	t.Helper()
	rec := do(t, h, http.MethodGet, path, "", cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: code=%d body=%s", path, rec.Code, rec.Body)
	}
	var out struct {
		Activity []activityJSON `json:"activity"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode activity: %v body=%s", err, rec.Body)
	}
	return out.Activity
}

func hasAction(entries []activityJSON, action string) bool {
	for _, e := range entries {
		if e.Action == action {
			return true
		}
	}
	return false
}

func TestActivityLog(t *testing.T) {
	h := newTestServer(t)
	admin := loginCookie(t, h)
	ownerUser := createUserViaAPI(t, h, admin,
		`{"email":"owner@gorvix.local","password":"password-owner","max_servers":5,"max_memory_mb":4096,"max_cpu_percent":400}`)
	subUser := createUserViaAPI(t, h, admin,
		`{"email":"sub@gorvix.local","password":"password-sub","max_servers":5,"max_memory_mb":4096,"max_cpu_percent":400}`)
	owner := loginAs(t, h, "owner@gorvix.local", "password-owner")

	srv := createServerViaAPI(t, h, owner, "aktivitas", "")
	base := "/api/servers/" + srv.ID

	// Backup create + restore (server stopped).
	if rec := do(t, h, http.MethodPost, base+"/backups", `{"name":"b1"}`, owner); rec.Code != http.StatusCreated {
		t.Fatalf("backup create: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, base+"/backups/b1.tar.gz/restore", "", owner); rec.Code != http.StatusOK {
		t.Fatalf("backup restore: code=%d body=%s", rec.Code, rec.Body)
	}
	// Power start/stop/restart.
	for _, action := range []string{"start", "restart", "stop"} {
		if rec := do(t, h, http.MethodPost, base+"/"+action, "", owner); rec.Code != http.StatusOK {
			t.Fatalf("%s: code=%d body=%s", action, rec.Code, rec.Body)
		}
	}
	// Clone, subuser add/remove, API key create/revoke.
	if rec := do(t, h, http.MethodPost, base+"/clone", `{}`, owner); rec.Code != http.StatusCreated {
		t.Fatalf("clone: code=%d body=%s", rec.Code, rec.Body)
	}
	addSubuser(t, h, owner, srv.ID, `{"email":"sub@gorvix.local","permissions":["console.view"]}`)
	if rec := do(t, h, http.MethodDelete,
		fmt.Sprintf("%s/subusers/%d", base, subUser.ID), "", owner); rec.Code != http.StatusOK {
		t.Fatalf("remove subuser: code=%d body=%s", rec.Code, rec.Body)
	}
	keyInfo, fullKey := createAPIKeyViaAPI(t, h, owner, "ci")
	if rec := do(t, h, http.MethodDelete,
		fmt.Sprintf("/api/auth/api-keys/%d", keyInfo.ID), "", owner); rec.Code != http.StatusOK {
		t.Fatalf("revoke api key: code=%d body=%s", rec.Code, rec.Body)
	}
	// Admin user management: update, reset, delete a throwaway user.
	temp := createUserViaAPI(t, h, admin,
		`{"email":"temp@gorvix.local","password":"password-temp"}`)
	if rec := do(t, h, http.MethodPatch, fmt.Sprintf("/api/users/%d", temp.ID),
		`{"max_servers":2}`, admin); rec.Code != http.StatusOK {
		t.Fatalf("patch user: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, fmt.Sprintf("/api/users/%d/reset-password", temp.ID),
		`{"password":"password-baru"}`, admin); rec.Code != http.StatusOK {
		t.Fatalf("reset password: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodDelete, fmt.Sprintf("/api/users/%d", temp.ID), "", admin); rec.Code != http.StatusOK {
		t.Fatalf("delete user: code=%d body=%s", rec.Code, rec.Body)
	}
	// Server delete.
	if rec := do(t, h, http.MethodDelete, base, "", owner); rec.Code != http.StatusOK {
		t.Fatalf("delete server: code=%d body=%s", rec.Code, rec.Body)
	}

	// Owner sees only their own rows, with every action they took.
	mine := fetchActivity(t, h, owner, "/api/activity")
	for _, e := range mine {
		if e.UserID != ownerUser.ID || e.Email != "owner@gorvix.local" {
			t.Fatalf("owner activity leaked another user: %+v", e)
		}
	}
	for _, action := range []string{
		"auth.login", "server.create", "backup.create", "backup.restore",
		"server.start", "server.restart", "server.stop", "server.clone",
		"subuser.add", "subuser.remove", "api.key.create", "api.key.revoke",
		"server.delete",
	} {
		if !hasAction(mine, action) {
			t.Fatalf("owner activity missing %s: %+v", action, mine)
		}
	}
	// Newest first.
	for i := 1; i < len(mine); i++ {
		if mine[i].ID >= mine[i-1].ID {
			t.Fatalf("activity not newest-first at %d: %+v", i, mine)
		}
	}

	// Admin sees everyone, including user management.
	all := fetchActivity(t, h, admin, "/api/activity")
	for _, action := range []string{
		"user.create", "user.update", "user.password.reset", "user.delete",
		"server.create",
	} {
		if !hasAction(all, action) {
			t.Fatalf("admin activity missing %s", action)
		}
	}
	seenOwner, seenAdmin := false, false
	for _, e := range all {
		seenOwner = seenOwner || e.Email == "owner@gorvix.local"
		seenAdmin = seenAdmin || e.Email == "admin@gorvix.local"
	}
	if !seenOwner || !seenAdmin {
		t.Fatalf("admin activity should span users: owner=%v admin=%v", seenOwner, seenAdmin)
	}

	// No secrets anywhere in the log.
	raw := do(t, h, http.MethodGet, "/api/activity?limit=200", "", admin).Body.String()
	for _, secret := range []string{"password-owner", "password-baru", fullKey} {
		if strings.Contains(raw, secret) {
			t.Fatalf("activity log contains a secret %q", secret)
		}
	}

	// Limit is honored and capped; garbage falls back to the default.
	if got := fetchActivity(t, h, admin, "/api/activity?limit=3"); len(got) != 3 {
		t.Fatalf("limit=3 returned %d entries", len(got))
	}
	if got := fetchActivity(t, h, admin, "/api/activity?limit=9999"); len(got) > 200 {
		t.Fatalf("limit cap: %d entries", len(got))
	}
	if got := fetchActivity(t, h, admin, "/api/activity?limit=abc"); len(got) == 0 {
		t.Fatal("limit=abc should fall back to default, got none")
	}
	// Unauthenticated is 401.
	if rec := do(t, h, http.MethodGet, "/api/activity", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("activity without auth: code=%d", rec.Code)
	}
}

func TestServeFrontend(t *testing.T) {
	h := newTestServer(t)

	// Root serves the embedded frontend (placeholder in the repo).
	rec := do(t, h, http.MethodGet, "/", "", nil)
	if rec.Code != http.StatusOK ||
		!strings.Contains(rec.Header().Get("Content-Type"), "text/html") ||
		!strings.Contains(rec.Body.String(), "Gorvix") {
		t.Fatalf("GET /: code=%d type=%s body=%.120s",
			rec.Code, rec.Header().Get("Content-Type"), rec.Body)
	}
	// SPA routes fall back to index.html.
	rec = do(t, h, http.MethodGet, "/servers/abc123", "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Gorvix") {
		t.Fatalf("SPA fallback: code=%d body=%.120s", rec.Code, rec.Body)
	}
	// Missing hashed asset is a real 404, not index.html.
	if rec := do(t, h, http.MethodGet, "/assets/nope-123.js", "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("missing asset: code=%d", rec.Code)
	}
	// API still wins on its own paths, unknown API paths stay JSON.
	rec = do(t, h, http.MethodGet, "/api/health", "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"version":"0.8.1"`) {
		t.Fatalf("health: code=%d body=%s", rec.Code, rec.Body)
	}
	rec = do(t, h, http.MethodGet, "/api/tidak-ada", "", nil)
	if rec.Code != http.StatusNotFound ||
		!strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("unknown api: code=%d type=%s body=%s",
			rec.Code, rec.Header().Get("Content-Type"), rec.Body)
	}
}
