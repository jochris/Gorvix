package server_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jochris/gorvix/backend/internal/auth"
	"github.com/jochris/gorvix/backend/internal/database"

	_ "modernc.org/sqlite"
)

type userJSON struct {
	ID                  int64  `json:"id"`
	Email               string `json:"email"`
	Role                string `json:"role"`
	MaxServers          int    `json:"max_servers"`
	MaxMemoryMB         int    `json:"max_memory_mb"`
	MaxCPUPercent       int    `json:"max_cpu_percent"`
	ServerCount         int    `json:"server_count"`
	AllocatedMemoryMB   int    `json:"allocated_memory_mb"`
	AllocatedCPUPercent int    `json:"allocated_cpu_percent"`
}

func decodeUser(t *testing.T, body []byte) userJSON {
	t.Helper()
	var out struct {
		User userJSON `json:"user"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode user: %v body=%s", err, body)
	}
	return out.User
}

func loginAs(t *testing.T, h http.Handler, email, password string) *http.Cookie {
	t.Helper()
	rec := do(t, h, http.MethodPost, "/api/auth/login",
		fmt.Sprintf(`{"email":%q,"password":%q}`, email, password), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s: code=%d body=%s", email, rec.Code, rec.Body)
	}
	return sessionCookie(t, rec)
}

// createUserViaAPI creates a user as admin and returns the decoded user.
func createUserViaAPI(t *testing.T, h http.Handler, admin *http.Cookie, body string) userJSON {
	t.Helper()
	rec := do(t, h, http.MethodPost, "/api/users", body, admin)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create user %s: code=%d body=%s", body, rec.Code, rec.Body)
	}
	return decodeUser(t, rec.Body.Bytes())
}

type ownedServerJSON struct {
	ID              string `json:"id"`
	UserID          int64  `json:"user_id"`
	OwnerEmail      string `json:"owner_email"`
	Name            string `json:"name"`
	Workdir         string `json:"workdir"`
	MemoryLimitMB   int    `json:"memory_limit_mb"`
	CPULimitPercent int    `json:"cpu_limit_percent"`
}

func decodeOwnedServer(t *testing.T, body []byte) ownedServerJSON {
	t.Helper()
	var out struct {
		Server ownedServerJSON `json:"server"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode server: %v body=%s", err, body)
	}
	return out.Server
}

// createServerViaAPI creates a stopped process server; extra is raw JSON
// fields appended to the body (may be "").
func createServerViaAPI(t *testing.T, h http.Handler, cookie *http.Cookie, name, extra string) ownedServerJSON {
	t.Helper()
	body := fmt.Sprintf(`{"name":%q,"egg":"nodejs","runtime_mode":"process","startup_command":"sleep 30"%s}`, name, extra)
	rec := do(t, h, http.MethodPost, "/api/servers", body, cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create server %s: code=%d body=%s", name, rec.Code, rec.Body)
	}
	return decodeOwnedServer(t, rec.Body.Bytes())
}

func TestOwnershipIsolation(t *testing.T) {
	h := newTestServer(t)
	admin := loginCookie(t, h)
	userA := createUserViaAPI(t, h, admin,
		`{"email":"a@gorvix.local","password":"password-a","max_servers":5,"max_memory_mb":4096,"max_cpu_percent":400}`)
	userB := createUserViaAPI(t, h, admin,
		`{"email":"b@gorvix.local","password":"password-b","max_servers":5,"max_memory_mb":4096,"max_cpu_percent":400}`)
	cookieA := loginAs(t, h, "a@gorvix.local", "password-a")
	cookieB := loginAs(t, h, "b@gorvix.local", "password-b")

	srv := createServerViaAPI(t, h, cookieA, "milik-a", "")
	if srv.UserID != userA.ID || srv.OwnerEmail != "a@gorvix.local" {
		t.Fatalf("created server owner: %+v want user_id=%d", srv, userA.ID)
	}

	// Lists: B sees nothing of A's, A and admin see it.
	if rec := do(t, h, http.MethodGet, "/api/servers", "", cookieB); rec.Code != http.StatusOK ||
		strings.Contains(rec.Body.String(), srv.ID) {
		t.Fatalf("B list leaks A's server: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodGet, "/api/servers", "", cookieA); !strings.Contains(rec.Body.String(), srv.ID) {
		t.Fatalf("A list missing own server: %s", rec.Body)
	}
	if rec := do(t, h, http.MethodGet, "/api/servers", "", admin); !strings.Contains(rec.Body.String(), srv.ID) {
		t.Fatalf("admin list missing server: %s", rec.Body)
	}

	// Every per-server endpoint answers 404 for B, exactly like a
	// server that does not exist.
	base := "/api/servers/" + srv.ID
	attempts := []struct{ method, path, body string }{
		{http.MethodGet, base, ""},
		{http.MethodPatch, base, `{"memory_limit_mb":128}`},
		{http.MethodDelete, base, ""},
		{http.MethodPost, base + "/start", ""},
		{http.MethodPost, base + "/stop", ""},
		{http.MethodPost, base + "/restart", ""},
		{http.MethodGet, base + "/console", ""},
		{http.MethodGet, base + "/files", ""},
		{http.MethodPost, base + "/files", `{"path":"x.txt","is_dir":false}`},
		{http.MethodDelete, base + "/files?path=x.txt", ""},
		{http.MethodGet, base + "/files/content?path=x.txt", ""},
		{http.MethodPut, base + "/files/content", `{"path":"x.txt","content":"hi"}`},
		{http.MethodPost, base + "/files/rename", `{"from":"x.txt","to":"y.txt"}`},
		{http.MethodPost, base + "/files/upload", ""},
		{http.MethodGet, base + "/files/download?path=x.txt", ""},
	}
	for _, a := range attempts {
		rec := do(t, h, a.method, a.path, a.body, cookieB)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "server tidak ditemukan") {
			t.Fatalf("B %s %s: code=%d body=%s, want 404 server tidak ditemukan",
				a.method, a.path, rec.Code, rec.Body)
		}
	}
	// A's server survived B's delete attempt and admin can still reach it.
	if rec := do(t, h, http.MethodGet, base, "", cookieA); rec.Code != http.StatusOK {
		t.Fatalf("A get own server after B attempts: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodGet, base, "", admin); rec.Code != http.StatusOK {
		t.Fatalf("admin get A's server: code=%d body=%s", rec.Code, rec.Body)
	}

	// Regular users cannot touch user management at all.
	userAttempts := []struct{ method, path, body string }{
		{http.MethodGet, "/api/users", ""},
		{http.MethodPost, "/api/users", `{"email":"c@gorvix.local","password":"password-c"}`},
		{http.MethodPatch, fmt.Sprintf("/api/users/%d", userB.ID), `{"role":"admin"}`},
		{http.MethodPost, fmt.Sprintf("/api/users/%d/reset-password", userB.ID), `{"password":"password-baru"}`},
		{http.MethodDelete, fmt.Sprintf("/api/users/%d", userB.ID), ""},
	}
	for _, a := range userAttempts {
		if rec := do(t, h, a.method, a.path, a.body, cookieB); rec.Code != http.StatusForbidden {
			t.Fatalf("B %s %s: code=%d body=%s, want 403", a.method, a.path, rec.Code, rec.Body)
		}
	}
}

func TestQuotaCreateAndPatch(t *testing.T) {
	h := newTestServer(t)
	admin := loginCookie(t, h)

	// Server-count quota.
	createUserViaAPI(t, h, admin,
		`{"email":"count@gorvix.local","password":"password-1","max_servers":1,"max_memory_mb":8192,"max_cpu_percent":800}`)
	countCookie := loginAs(t, h, "count@gorvix.local", "password-1")
	createServerViaAPI(t, h, countCookie, "satu", `,"memory_limit_mb":128,"cpu_limit_percent":10`)
	rec := do(t, h, http.MethodPost, "/api/servers",
		`{"name":"dua","egg":"nodejs","memory_limit_mb":128,"cpu_limit_percent":10}`, countCookie)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "kuota server") {
		t.Fatalf("count quota: code=%d body=%s", rec.Code, rec.Body)
	}

	// RAM quota across servers.
	createUserViaAPI(t, h, admin,
		`{"email":"ram@gorvix.local","password":"password-1","max_servers":5,"max_memory_mb":512,"max_cpu_percent":800}`)
	ramCookie := loginAs(t, h, "ram@gorvix.local", "password-1")
	createServerViaAPI(t, h, ramCookie, "ram-1", `,"memory_limit_mb":512,"cpu_limit_percent":10`)
	rec = do(t, h, http.MethodPost, "/api/servers",
		`{"name":"ram-2","egg":"nodejs","memory_limit_mb":128,"cpu_limit_percent":10}`, ramCookie)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "kuota RAM") {
		t.Fatalf("ram quota: code=%d body=%s", rec.Code, rec.Body)
	}

	// CPU quota across servers.
	createUserViaAPI(t, h, admin,
		`{"email":"cpu@gorvix.local","password":"password-1","max_servers":5,"max_memory_mb":8192,"max_cpu_percent":100}`)
	cpuCookie := loginAs(t, h, "cpu@gorvix.local", "password-1")
	createServerViaAPI(t, h, cpuCookie, "cpu-1", `,"memory_limit_mb":128,"cpu_limit_percent":100`)
	rec = do(t, h, http.MethodPost, "/api/servers",
		`{"name":"cpu-2","egg":"nodejs","memory_limit_mb":128,"cpu_limit_percent":10}`, cpuCookie)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "kuota CPU") {
		t.Fatalf("cpu quota: code=%d body=%s", rec.Code, rec.Body)
	}

	// Explicit 0 limits for a regular user allow no allocation at all.
	createUserViaAPI(t, h, admin,
		`{"email":"nol@gorvix.local","password":"password-1","max_servers":0,"max_memory_mb":0,"max_cpu_percent":0}`)
	nolCookie := loginAs(t, h, "nol@gorvix.local", "password-1")
	rec = do(t, h, http.MethodPost, "/api/servers",
		`{"name":"nol","egg":"nodejs","memory_limit_mb":128,"cpu_limit_percent":10}`, nolCookie)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "kuota") {
		t.Fatalf("zero quota: code=%d body=%s", rec.Code, rec.Body)
	}

	// Admin with 0 limits is unlimited.
	createServerViaAPI(t, h, admin, "admin-besar", `,"memory_limit_mb":999999,"cpu_limit_percent":9999`)

	// PATCH limit re-checks the owner quota excluding the server itself.
	createUserViaAPI(t, h, admin,
		`{"email":"patch@gorvix.local","password":"password-1","max_servers":5,"max_memory_mb":512,"max_cpu_percent":100}`)
	patchCookie := loginAs(t, h, "patch@gorvix.local", "password-1")
	srv := createServerViaAPI(t, h, patchCookie, "patch-me", `,"memory_limit_mb":256,"cpu_limit_percent":50`)
	base := "/api/servers/" + srv.ID
	if rec := do(t, h, http.MethodPatch, base, `{"memory_limit_mb":1024}`, patchCookie); rec.Code != http.StatusForbidden ||
		!strings.Contains(rec.Body.String(), "kuota RAM") {
		t.Fatalf("patch ram over quota: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPatch, base, `{"cpu_limit_percent":200}`, patchCookie); rec.Code != http.StatusForbidden ||
		!strings.Contains(rec.Body.String(), "kuota CPU") {
		t.Fatalf("patch cpu over quota: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPatch, base, `{"memory_limit_mb":0}`, patchCookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("patch zero memory: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPatch, base, `{"cpu_limit_percent":-5}`, patchCookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("patch negative cpu: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPatch, base, `{}`, patchCookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("patch empty: code=%d body=%s", rec.Code, rec.Body)
	}
	// Exactly at quota is fine, and partial patch keeps the other limit.
	rec = do(t, h, http.MethodPatch, base, `{"memory_limit_mb":512}`, patchCookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch to quota: code=%d body=%s", rec.Code, rec.Body)
	}
	patched := decodeOwnedServer(t, rec.Body.Bytes())
	if patched.MemoryLimitMB != 512 || patched.CPULimitPercent != 50 {
		t.Fatalf("patched limits: %+v", patched)
	}
	// Admin patching someone else's server is still bound by owner quota.
	if rec := do(t, h, http.MethodPatch, base, `{"memory_limit_mb":4096}`, admin); rec.Code != http.StatusForbidden {
		t.Fatalf("admin patch over owner quota: code=%d body=%s", rec.Code, rec.Body)
	}
}

func TestAdminCreatesForOwner(t *testing.T) {
	h := newTestServer(t)
	admin := loginCookie(t, h)
	owner := createUserViaAPI(t, h, admin,
		`{"email":"owner@gorvix.local","password":"password-1","max_servers":1,"max_memory_mb":512,"max_cpu_percent":100}`)
	ownerCookie := loginAs(t, h, "owner@gorvix.local", "password-1")

	// Unknown owner -> 400.
	rec := do(t, h, http.MethodPost, "/api/servers",
		`{"name":"x","egg":"nodejs","owner_id":99999}`, admin)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown owner: code=%d body=%s", rec.Code, rec.Body)
	}

	// Admin creates for the owner; it counts against the owner's quota.
	srv := createServerViaAPI(t, h, admin, "buat-owner",
		fmt.Sprintf(`,"owner_id":%d,"memory_limit_mb":512,"cpu_limit_percent":100`, owner.ID))
	if srv.UserID != owner.ID || srv.OwnerEmail != "owner@gorvix.local" {
		t.Fatalf("admin-created owner: %+v", srv)
	}
	if rec := do(t, h, http.MethodGet, "/api/servers/"+srv.ID, "", ownerCookie); rec.Code != http.StatusOK {
		t.Fatalf("owner sees admin-created server: code=%d body=%s", rec.Code, rec.Body)
	}
	rec = do(t, h, http.MethodPost, "/api/servers",
		fmt.Sprintf(`{"name":"lagi","egg":"nodejs","owner_id":%d,"memory_limit_mb":128,"cpu_limit_percent":10}`, owner.ID), admin)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "kuota") {
		t.Fatalf("admin create over owner quota: code=%d body=%s", rec.Code, rec.Body)
	}

	// A regular user sending owner_id is forced to own it themselves.
	other := createUserViaAPI(t, h, admin,
		`{"email":"other@gorvix.local","password":"password-1","max_servers":5,"max_memory_mb":4096,"max_cpu_percent":400}`)
	otherCookie := loginAs(t, h, "other@gorvix.local", "password-1")
	mine := createServerViaAPI(t, h, otherCookie, "punyaku",
		fmt.Sprintf(`,"owner_id":%d,"memory_limit_mb":128,"cpu_limit_percent":10`, owner.ID))
	if mine.UserID != other.ID {
		t.Fatalf("regular user owner_id not forced to self: %+v want user_id=%d", mine, other.ID)
	}
}

func TestAdminUserManagement(t *testing.T) {
	h := newTestServer(t)
	admin := loginCookie(t, h)

	// Defaults: regular user 3/1024/200, admin 0/0/0.
	def := createUserViaAPI(t, h, admin, `{"email":"def@gorvix.local","password":"password-1"}`)
	if def.Role != "user" || def.MaxServers != 3 || def.MaxMemoryMB != 1024 || def.MaxCPUPercent != 200 {
		t.Fatalf("default user limits: %+v", def)
	}
	adm := createUserViaAPI(t, h, admin, `{"email":"adm2@gorvix.local","password":"password-1","role":"admin"}`)
	if adm.Role != "admin" || adm.MaxServers != 0 || adm.MaxMemoryMB != 0 || adm.MaxCPUPercent != 0 {
		t.Fatalf("default admin limits: %+v", adm)
	}
	// Login/me JSON carries role and limits.
	defCookie := loginAs(t, h, "def@gorvix.local", "password-1")
	rec := do(t, h, http.MethodGet, "/api/auth/me", "", defCookie)
	me := decodeUser(t, rec.Body.Bytes())
	if me.Role != "user" || me.MaxServers != 3 || me.MaxMemoryMB != 1024 || me.MaxCPUPercent != 200 {
		t.Fatalf("me limits: %+v", me)
	}

	// Validation.
	bad := []struct {
		body string
		code int
	}{
		{`{"email":"bukan-email","password":"password-1"}`, http.StatusBadRequest},
		{`{"email":"x@gorvix.local","password":"short"}`, http.StatusBadRequest},
		{`{"email":"x@gorvix.local","password":"password-1","role":"superuser"}`, http.StatusBadRequest},
		{`{"email":"x@gorvix.local","password":"password-1","max_servers":-1}`, http.StatusBadRequest},
		{`{"email":"DEF@gorvix.local","password":"password-1"}`, http.StatusConflict},
	}
	for _, b := range bad {
		if rec := do(t, h, http.MethodPost, "/api/users", b.body, admin); rec.Code != b.code {
			t.Fatalf("create user %s: code=%d body=%s want %d", b.body, rec.Code, rec.Body, b.code)
		}
	}

	// List shows usage after the user creates a server.
	createServerViaAPI(t, h, defCookie, "def-server", `,"memory_limit_mb":256,"cpu_limit_percent":50`)
	rec = do(t, h, http.MethodGet, "/api/users", "", admin)
	if rec.Code != http.StatusOK {
		t.Fatalf("list users: code=%d body=%s", rec.Code, rec.Body)
	}
	var list struct {
		Users []userJSON `json:"users"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, u := range list.Users {
		if u.ID == def.ID {
			found = true
			if u.ServerCount != 1 || u.AllocatedMemoryMB != 256 || u.AllocatedCPUPercent != 50 {
				t.Fatalf("usage in list: %+v", u)
			}
		}
	}
	if !found {
		t.Fatalf("def user missing from list: %s", rec.Body)
	}

	// Partial PATCH: only the named fields change.
	rec = do(t, h, http.MethodPatch, fmt.Sprintf("/api/users/%d", def.ID),
		`{"max_memory_mb":2048}`, admin)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch user: code=%d body=%s", rec.Code, rec.Body)
	}
	patched := decodeUser(t, rec.Body.Bytes())
	if patched.MaxMemoryMB != 2048 || patched.MaxServers != 3 || patched.Role != "user" {
		t.Fatalf("patched user: %+v", patched)
	}
	if rec := do(t, h, http.MethodPatch, "/api/users/99999", `{"role":"admin"}`, admin); rec.Code != http.StatusNotFound {
		t.Fatalf("patch missing user: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPatch, fmt.Sprintf("/api/users/%d", def.ID),
		`{"max_cpu_percent":-1}`, admin); rec.Code != http.StatusBadRequest {
		t.Fatalf("patch negative limit: code=%d body=%s", rec.Code, rec.Body)
	}

	// Deleting a user who still has servers is refused.
	if rec := do(t, h, http.MethodDelete, fmt.Sprintf("/api/users/%d", def.ID), "", admin); rec.Code != http.StatusConflict {
		t.Fatalf("delete user with server: code=%d body=%s", rec.Code, rec.Body)
	}

	// Reset password kills the user's sessions and the old password.
	victim := createUserViaAPI(t, h, admin, `{"email":"victim@gorvix.local","password":"password-lama"}`)
	victimCookie := loginAs(t, h, "victim@gorvix.local", "password-lama")
	rec = do(t, h, http.MethodPost, fmt.Sprintf("/api/users/%d/reset-password", victim.ID),
		`{"password":"password-baru"}`, admin)
	if rec.Code != http.StatusOK {
		t.Fatalf("reset password: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodGet, "/api/auth/me", "", victimCookie); rec.Code != http.StatusUnauthorized {
		t.Fatalf("session after reset: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, "/api/auth/login",
		`{"email":"victim@gorvix.local","password":"password-lama"}`, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("login old password after reset: code=%d", rec.Code)
	}
	_ = loginAs(t, h, "victim@gorvix.local", "password-baru")
	if rec := do(t, h, http.MethodPost, fmt.Sprintf("/api/users/%d/reset-password", victim.ID),
		`{"password":"short"}`, admin); rec.Code != http.StatusBadRequest {
		t.Fatalf("reset short password: code=%d body=%s", rec.Code, rec.Body)
	}

	// Deleting a serverless user works; they can no longer log in.
	if rec := do(t, h, http.MethodDelete, fmt.Sprintf("/api/users/%d", victim.ID), "", admin); rec.Code != http.StatusOK {
		t.Fatalf("delete serverless user: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, "/api/auth/login",
		`{"email":"victim@gorvix.local","password":"password-baru"}`, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("login deleted user: code=%d", rec.Code)
	}
}

func TestLastAdminProtection(t *testing.T) {
	h := newTestServer(t)
	admin := loginCookie(t, h)
	rec := do(t, h, http.MethodGet, "/api/auth/me", "", admin)
	seeded := decodeUser(t, rec.Body.Bytes())

	// The only admin can neither be demoted nor deleted.
	if rec := do(t, h, http.MethodPatch, fmt.Sprintf("/api/users/%d", seeded.ID),
		`{"role":"user"}`, admin); rec.Code != http.StatusConflict {
		t.Fatalf("demote last admin: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodDelete, fmt.Sprintf("/api/users/%d", seeded.ID), "", admin); rec.Code != http.StatusConflict {
		t.Fatalf("delete last admin (self): code=%d body=%s", rec.Code, rec.Body)
	}

	// With a second admin, self-delete is still refused...
	second := createUserViaAPI(t, h, admin,
		`{"email":"admin2@gorvix.local","password":"password-1","role":"admin"}`)
	secondCookie := loginAs(t, h, "admin2@gorvix.local", "password-1")
	if rec := do(t, h, http.MethodDelete, fmt.Sprintf("/api/users/%d", second.ID), "", secondCookie); rec.Code != http.StatusConflict {
		t.Fatalf("admin delete self: code=%d body=%s", rec.Code, rec.Body)
	}
	// ...but demoting the first admin now works, leaving one admin again.
	if rec := do(t, h, http.MethodPatch, fmt.Sprintf("/api/users/%d", seeded.ID),
		`{"role":"user"}`, secondCookie); rec.Code != http.StatusOK {
		t.Fatalf("demote first of two admins: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPatch, fmt.Sprintf("/api/users/%d", second.ID),
		`{"role":"user"}`, secondCookie); rec.Code != http.StatusConflict {
		t.Fatalf("demote new last admin: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodDelete, fmt.Sprintf("/api/users/%d", second.ID), "", secondCookie); rec.Code != http.StatusConflict {
		t.Fatalf("delete new last admin: code=%d body=%s", rec.Code, rec.Body)
	}
}

func TestSettingsEmailAndPassword(t *testing.T) {
	h := newTestServer(t)
	admin := loginCookie(t, h)
	createUserViaAPI(t, h, admin, `{"email":"set@gorvix.local","password":"password-lama"}`)
	current := loginAs(t, h, "set@gorvix.local", "password-lama")
	other := loginAs(t, h, "set@gorvix.local", "password-lama")

	// Login email is normalized (case + surrounding spaces).
	_ = loginAs(t, h, "  SET@Gorvix.Local ", "password-lama")

	// Wrong current password is refused for both settings.
	if rec := do(t, h, http.MethodPut, "/api/auth/password",
		`{"current_password":"salah","new_password":"password-baru"}`, current); rec.Code != http.StatusForbidden {
		t.Fatalf("change password wrong current: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPut, "/api/auth/email",
		`{"email":"baru@gorvix.local","password":"salah"}`, current); rec.Code != http.StatusForbidden {
		t.Fatalf("change email wrong password: code=%d body=%s", rec.Code, rec.Body)
	}
	// Short new password refused.
	if rec := do(t, h, http.MethodPut, "/api/auth/password",
		`{"current_password":"password-lama","new_password":"short"}`, current); rec.Code != http.StatusBadRequest {
		t.Fatalf("change password short: code=%d body=%s", rec.Code, rec.Body)
	}

	// Correct change: other session dies, current session lives.
	if rec := do(t, h, http.MethodPut, "/api/auth/password",
		`{"current_password":"password-lama","new_password":"password-baru"}`, current); rec.Code != http.StatusOK {
		t.Fatalf("change password: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodGet, "/api/auth/me", "", other); rec.Code != http.StatusUnauthorized {
		t.Fatalf("other session after password change: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodGet, "/api/auth/me", "", current); rec.Code != http.StatusOK {
		t.Fatalf("current session after password change: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, "/api/auth/login",
		`{"email":"set@gorvix.local","password":"password-lama"}`, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("login old password: code=%d", rec.Code)
	}
	_ = loginAs(t, h, "set@gorvix.local", "password-baru")

	// Email: invalid format, duplicate (case-insensitive), then success
	// with normalization to lowercase.
	if rec := do(t, h, http.MethodPut, "/api/auth/email",
		`{"email":"bukan-email","password":"password-baru"}`, current); rec.Code != http.StatusBadRequest {
		t.Fatalf("change email invalid: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPut, "/api/auth/email",
		`{"email":"ADMIN@gorvix.local","password":"password-baru"}`, current); rec.Code != http.StatusConflict {
		t.Fatalf("change email duplicate: code=%d body=%s", rec.Code, rec.Body)
	}
	rec := do(t, h, http.MethodPut, "/api/auth/email",
		`{"email":"  Baru@Gorvix.Local ","password":"password-baru"}`, current)
	if rec.Code != http.StatusOK {
		t.Fatalf("change email: code=%d body=%s", rec.Code, rec.Body)
	}
	if got := decodeUser(t, rec.Body.Bytes()); got.Email != "baru@gorvix.local" {
		t.Fatalf("normalized email: %+v", got)
	}
	_ = loginAs(t, h, "BARU@gorvix.local", "password-baru")
	if rec := do(t, h, http.MethodPost, "/api/auth/login",
		`{"email":"set@gorvix.local","password":"password-baru"}`, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("login old email: code=%d", rec.Code)
	}
}

// writeOldDatabase creates a tahap-4 schema database (no limit columns, no
// servers.user_id) with the given users and one legacy server.
func writeOldDatabase(t *testing.T, path string, users []struct{ email, role string }) {
	t.Helper()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	stmts := []string{
		`CREATE TABLE users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			email TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			role TEXT NOT NULL DEFAULT 'admin',
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE sessions (
			token_hash TEXT PRIMARY KEY,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			expires_at TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE servers (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			egg TEXT NOT NULL,
			runtime_mode TEXT NOT NULL DEFAULT 'process',
			status TEXT NOT NULL DEFAULT 'stopped',
			startup_command TEXT NOT NULL,
			env_json TEXT NOT NULL DEFAULT '{}',
			memory_limit_mb INTEGER NOT NULL DEFAULT 512,
			cpu_limit_percent INTEGER NOT NULL DEFAULT 100,
			port INTEGER NOT NULL DEFAULT 0,
			workdir TEXT NOT NULL,
			pid INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
	}
	for _, stmt := range stmts {
		if _, err := raw.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	hash, err := auth.HashPassword("password-lama")
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range users {
		if _, err := raw.Exec(
			`INSERT INTO users (email, password_hash, role, created_at) VALUES (?, ?, ?, '2026-01-01T00:00:00Z')`,
			u.email, hash, u.role); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := raw.Exec(
		`INSERT INTO servers (id, name, egg, runtime_mode, status, startup_command, env_json,
			memory_limit_mb, cpu_limit_percent, port, workdir, pid, created_at, updated_at)
		 VALUES ('legacy01', 'server-lama', 'nodejs', 'process', 'stopped', 'sleep 30', '{}',
			512, 100, 20000, '/tmp/legacy01', 0, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
}

func TestMigrationOldDatabase(t *testing.T) {
	t.Run("legacy server goes to first admin", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "old.db")
		// Regular user has the smallest id; the first admin must win.
		writeOldDatabase(t, path, []struct{ email, role string }{
			{"biasa@gorvix.local", "user"},
			{"admin1@gorvix.local", "admin"},
			{"admin2@gorvix.local", "admin"},
		})
		db, err := database.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		srv, err := db.GetServer("legacy01")
		if err != nil {
			t.Fatal(err)
		}
		admin1, err := db.GetUserByEmail("admin1@gorvix.local")
		if err != nil {
			t.Fatal(err)
		}
		if srv.UserID != admin1.ID || srv.OwnerEmail != "admin1@gorvix.local" {
			t.Fatalf("legacy owner: user_id=%d owner_email=%q want %d admin1@gorvix.local",
				srv.UserID, srv.OwnerEmail, admin1.ID)
		}
		if admin1.MaxServers != 0 || admin1.MaxMemoryMB != 0 || admin1.MaxCPUPercent != 0 {
			t.Fatalf("migrated admin limits: %+v", admin1)
		}
		// New columns are usable after migration.
		if _, err := db.CreateUser(database.User{
			Email: "baru@gorvix.local", PasswordHash: "x", Role: database.RoleUser,
			MaxServers: 3, MaxMemoryMB: 1024, MaxCPUPercent: 200,
		}); err != nil {
			t.Fatalf("create user after migration: %v", err)
		}
		// Reopening is idempotent and keeps the owner.
		db.Close()
		db2, err := database.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer db2.Close()
		srv, err = db2.GetServer("legacy01")
		if err != nil || srv.UserID != admin1.ID {
			t.Fatalf("owner after reopen: %+v err=%v", srv, err)
		}
	})

	t.Run("no admin falls back to first user", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "old.db")
		writeOldDatabase(t, path, []struct{ email, role string }{
			{"pertama@gorvix.local", "user"},
			{"kedua@gorvix.local", "user"},
		})
		db, err := database.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		srv, err := db.GetServer("legacy01")
		if err != nil {
			t.Fatal(err)
		}
		first, err := db.GetUserByEmail("pertama@gorvix.local")
		if err != nil {
			t.Fatal(err)
		}
		if srv.UserID != first.ID {
			t.Fatalf("fallback owner: user_id=%d want %d", srv.UserID, first.ID)
		}
	})
}
