package server_test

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
)

// doBearer is do() with an Authorization: Bearer API key instead of a cookie.
func doBearer(t *testing.T, h http.Handler, method, path, body, key string) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

type apiKeyJSON struct {
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	Prefix     string  `json:"prefix"`
	CreatedAt  string  `json:"created_at"`
	LastUsedAt *string `json:"last_used_at"`
}

func createAPIKeyViaAPI(t *testing.T, h http.Handler, cookie *http.Cookie, name string) (apiKeyJSON, string) {
	t.Helper()
	rec := do(t, h, http.MethodPost, "/api/auth/api-keys",
		fmt.Sprintf(`{"name":%q}`, name), cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create api key: code=%d body=%s", rec.Code, rec.Body)
	}
	var out struct {
		APIKey apiKeyJSON `json:"api_key"`
		Key    string     `json:"key"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode api key: %v body=%s", err, rec.Body)
	}
	return out.APIKey, out.Key
}

func TestAPIKeyLifecycleAndBearerAuth(t *testing.T) {
	h := newTestServer(t)
	admin := loginCookie(t, h)
	createUserViaAPI(t, h, admin,
		`{"email":"a@gorvix.local","password":"password-a","max_servers":5,"max_memory_mb":4096,"max_cpu_percent":400}`)
	createUserViaAPI(t, h, admin,
		`{"email":"b@gorvix.local","password":"password-b","max_servers":5,"max_memory_mb":4096,"max_cpu_percent":400}`)
	cookieA := loginAs(t, h, "a@gorvix.local", "password-a")
	cookieB := loginAs(t, h, "b@gorvix.local", "password-b")
	srvA := createServerViaAPI(t, h, cookieA, "milik-a", "")
	srvB := createServerViaAPI(t, h, cookieB, "milik-b", "")

	// Empty list is []; creating needs a name and a session.
	if rec := do(t, h, http.MethodGet, "/api/auth/api-keys", "", cookieA); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"api_keys":[]`) {
		t.Fatalf("empty api keys: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, "/api/auth/api-keys", `{"name":""}`, cookieA); rec.Code != http.StatusBadRequest {
		t.Fatalf("api key without name: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodGet, "/api/auth/api-keys", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("api keys without session: code=%d", rec.Code)
	}

	keyInfo, key := createAPIKeyViaAPI(t, h, cookieA, "ci-deploy")
	if !strings.HasPrefix(key, "gvx_") || len(key) < 40 {
		t.Fatalf("key format: %q", key)
	}
	if keyInfo.Name != "ci-deploy" || !strings.HasPrefix(key, keyInfo.Prefix) ||
		len(keyInfo.Prefix) >= len(key) || keyInfo.LastUsedAt != nil || keyInfo.CreatedAt == "" {
		t.Fatalf("api key info: %+v", keyInfo)
	}

	// The list shows prefix only, never the full key.
	rec := do(t, h, http.MethodGet, "/api/auth/api-keys", "", cookieA)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), key) ||
		!strings.Contains(rec.Body.String(), keyInfo.Prefix) {
		t.Fatalf("list api keys leaks key or misses prefix: code=%d body=%s", rec.Code, rec.Body)
	}
	// B's list does not contain A's key.
	if rec := do(t, h, http.MethodGet, "/api/auth/api-keys", "", cookieB); strings.Contains(rec.Body.String(), keyInfo.Prefix) {
		t.Fatalf("B list leaks A's key: %s", rec.Body)
	}

	// Bearer auth: me + own servers work, other people's server 404s.
	rec = doBearer(t, h, http.MethodGet, "/api/auth/me", "", key)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"email":"a@gorvix.local"`) {
		t.Fatalf("me with bearer: code=%d body=%s", rec.Code, rec.Body)
	}
	rec = doBearer(t, h, http.MethodGet, "/api/servers", "", key)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), srvA.ID) ||
		strings.Contains(rec.Body.String(), srvB.ID) {
		t.Fatalf("list servers with bearer: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := doBearer(t, h, http.MethodGet, "/api/servers/"+srvB.ID, "", key); rec.Code != http.StatusNotFound {
		t.Fatalf("other user's server via key: code=%d body=%s, want 404", rec.Code, rec.Body)
	}
	if rec := doBearer(t, h, http.MethodGet, "/api/servers/"+srvA.ID+"/backups", "", key); rec.Code != http.StatusOK {
		t.Fatalf("own backups via key: code=%d body=%s", rec.Code, rec.Body)
	}
	// Quota still applies via key: A may create, and it is A's server.
	rec = doBearer(t, h, http.MethodPost, "/api/servers",
		`{"name":"via-key","egg":"nodejs","runtime_mode":"process","startup_command":"sleep 30"}`, key)
	if rec.Code != http.StatusCreated || decodeOwnedServer(t, rec.Body.Bytes()).OwnerEmail != "a@gorvix.local" {
		t.Fatalf("create server via key: code=%d body=%s", rec.Code, rec.Body)
	}

	// last_used_at is stamped after use.
	rec = do(t, h, http.MethodGet, "/api/auth/api-keys", "", cookieA)
	var list struct {
		APIKeys []apiKeyJSON `json:"api_keys"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.APIKeys) != 1 ||
		list.APIKeys[0].LastUsedAt == nil {
		t.Fatalf("last_used_at after use: err=%v body=%s", err, rec.Body)
	}

	// Sensitive endpoints stay session-only, even for a valid key.
	sensitive := []struct{ method, path, body string }{
		{http.MethodGet, "/api/auth/api-keys", ""},
		{http.MethodPost, "/api/auth/api-keys", `{"name":"dari-key"}`},
		{http.MethodDelete, fmt.Sprintf("/api/auth/api-keys/%d", keyInfo.ID), ""},
		{http.MethodPut, "/api/auth/email", `{"email":"baru@gorvix.local","password":"password-a"}`},
		{http.MethodPut, "/api/auth/password", `{"current_password":"password-a","new_password":"password-baru"}`},
		{http.MethodGet, "/api/users", ""},
		{http.MethodPost, "/api/users", `{"email":"c@gorvix.local","password":"password-c"}`},
	}
	for _, a := range sensitive {
		rec := doBearer(t, h, a.method, a.path, a.body, key)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("bearer %s %s: code=%d body=%s, want 403 session-only",
				a.method, a.path, rec.Code, rec.Body)
		}
	}
	// An admin's key still cannot manage users.
	_, adminKey := createAPIKeyViaAPI(t, h, admin, "admin-key")
	if rec := doBearer(t, h, http.MethodGet, "/api/users", "", adminKey); rec.Code != http.StatusForbidden {
		t.Fatalf("admin key /users: code=%d body=%s, want 403", rec.Code, rec.Body)
	}
	if rec := doBearer(t, h, http.MethodGet, "/api/servers", "", adminKey); rec.Code != http.StatusOK {
		t.Fatalf("admin key /servers: code=%d body=%s", rec.Code, rec.Body)
	}

	// Garbage keys are 401.
	for _, bad := range []string{"gvx_tidakada", "bukan-key", "gvx_"} {
		if rec := doBearer(t, h, http.MethodGet, "/api/servers", "", bad); rec.Code != http.StatusUnauthorized {
			t.Fatalf("bad key %q: code=%d, want 401", bad, rec.Code)
		}
	}

	// B cannot revoke A's key; A can, and it dies immediately.
	if rec := do(t, h, http.MethodDelete, fmt.Sprintf("/api/auth/api-keys/%d", keyInfo.ID), "", cookieB); rec.Code != http.StatusNotFound {
		t.Fatalf("B delete A's key: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := doBearer(t, h, http.MethodGet, "/api/servers", "", key); rec.Code != http.StatusOK {
		t.Fatalf("key after B delete attempt: code=%d", rec.Code)
	}
	if rec := do(t, h, http.MethodDelete, fmt.Sprintf("/api/auth/api-keys/%d", keyInfo.ID), "", cookieA); rec.Code != http.StatusOK {
		t.Fatalf("revoke key: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := doBearer(t, h, http.MethodGet, "/api/servers", "", key); rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked key: code=%d body=%s, want 401", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodDelete, fmt.Sprintf("/api/auth/api-keys/%d", keyInfo.ID), "", cookieA); rec.Code != http.StatusNotFound {
		t.Fatalf("revoke missing key: code=%d body=%s", rec.Code, rec.Body)
	}
}

// Deleting a user cascades their API keys.
func TestAPIKeyDeletedWithUser(t *testing.T) {
	h := newTestServer(t)
	admin := loginCookie(t, h)
	victim := createUserViaAPI(t, h, admin,
		`{"email":"victim@gorvix.local","password":"password-1"}`)
	victimCookie := loginAs(t, h, "victim@gorvix.local", "password-1")
	_, key := createAPIKeyViaAPI(t, h, victimCookie, "victim-key")
	if rec := doBearer(t, h, http.MethodGet, "/api/auth/me", "", key); rec.Code != http.StatusOK {
		t.Fatalf("key before user delete: code=%d", rec.Code)
	}
	if rec := do(t, h, http.MethodDelete, fmt.Sprintf("/api/users/%d", victim.ID), "", admin); rec.Code != http.StatusOK {
		t.Fatalf("delete user: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := doBearer(t, h, http.MethodGet, "/api/auth/me", "", key); rec.Code != http.StatusUnauthorized {
		t.Fatalf("key after user delete: code=%d, want 401", rec.Code)
	}
}

func TestConsoleCommandAPI(t *testing.T) {
	h := newTestServer(t)
	cookie := loginCookie(t, h)
	// A process that echoes whatever it receives on stdin.
	rec := do(t, h, http.MethodPost, "/api/servers",
		`{"name":"echoer","egg":"nodejs","runtime_mode":"process","startup_command":"while read line; do echo \"got:$line\"; done"}`,
		cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: code=%d body=%s", rec.Code, rec.Body)
	}
	created := decodeServer(t, rec.Body.Bytes())
	base := "/api/servers/" + created.Server.ID + "/console/command"

	// Stopped server -> clear 409; empty command -> 400.
	rec = do(t, h, http.MethodPost, base, `{"command":"halo"}`, cookie)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "tidak berjalan") {
		t.Fatalf("command to stopped server: code=%d body=%s, want 409", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, base, `{"command":"  "}`, cookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty command: code=%d body=%s", rec.Code, rec.Body)
	}

	if rec := do(t, h, http.MethodPost, "/api/servers/"+created.Server.ID+"/start", "", cookie); rec.Code != http.StatusOK {
		t.Fatalf("start: code=%d body=%s", rec.Code, rec.Body)
	}
	defer do(t, h, http.MethodPost, "/api/servers/"+created.Server.ID+"/stop", "", cookie)

	// Via session and via API key both deliver to stdin.
	_, key := createAPIKeyViaAPI(t, h, cookie, "console-key")
	if rec := do(t, h, http.MethodPost, base, `{"command":"halo-session"}`, cookie); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("command via session: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := doBearer(t, h, http.MethodPost, base, `{"command":"halo-key"}`, key); rec.Code != http.StatusOK {
		t.Fatalf("command via api key: code=%d body=%s", rec.Code, rec.Body)
	}

	logPath := filepath.Join(created.Server.Workdir, ".gorvix.log")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(logPath)
		if err == nil && strings.Contains(string(data), "got:halo-session") &&
			strings.Contains(string(data), "got:halo-key") {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	data, _ := os.ReadFile(logPath)
	t.Fatalf("commands did not reach stdin, log: %s", data)
}
