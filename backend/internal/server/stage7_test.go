package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket/wsjson"
)

// stage7Setup creates an owner with one stopped server, a second user
// (the subuser-to-be), and a stranger with no relationship to it.
func stage7Setup(t *testing.T) (h http.Handler, admin, owner, sub, stranger *http.Cookie, srv ownedServerJSON, subUser userJSON) {
	t.Helper()
	h = newTestServer(t)
	admin = loginCookie(t, h)
	createUserViaAPI(t, h, admin,
		`{"email":"owner@gorvix.local","password":"password-owner","max_servers":5,"max_memory_mb":4096,"max_cpu_percent":400}`)
	subUser = createUserViaAPI(t, h, admin,
		`{"email":"sub@gorvix.local","password":"password-sub","max_servers":5,"max_memory_mb":4096,"max_cpu_percent":400}`)
	createUserViaAPI(t, h, admin,
		`{"email":"asing@gorvix.local","password":"password-asing","max_servers":5,"max_memory_mb":4096,"max_cpu_percent":400}`)
	owner = loginAs(t, h, "owner@gorvix.local", "password-owner")
	sub = loginAs(t, h, "sub@gorvix.local", "password-sub")
	stranger = loginAs(t, h, "asing@gorvix.local", "password-asing")
	srv = createServerViaAPI(t, h, owner, "milik-owner", "")
	return h, admin, owner, sub, stranger, srv, subUser
}

func addSubuser(t *testing.T, h http.Handler, cookie *http.Cookie, serverID, body string) {
	t.Helper()
	rec := do(t, h, http.MethodPost, "/api/servers/"+serverID+"/subusers", body, cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add subuser %s: code=%d body=%s", body, rec.Code, rec.Body)
	}
}

type accessServerJSON struct {
	ID          string            `json:"id"`
	AccessRole  string            `json:"access_role"`
	Permissions []string          `json:"permissions"`
	Startup     string            `json:"startup_command"`
	Egg         string            `json:"egg"`
	Env         map[string]string `json:"env"`
}

func decodeAccessServer(t *testing.T, body []byte) accessServerJSON {
	t.Helper()
	var out struct {
		Server accessServerJSON `json:"server"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode server: %v body=%s", err, body)
	}
	return out.Server
}

func TestSubuserPermissionMatrix(t *testing.T) {
	h, admin, owner, sub, stranger, srv, subUser := stage7Setup(t)
	base := "/api/servers/" + srv.ID

	// Stranger: everything is the hiding 404.
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, base, ""},
		{http.MethodPost, base + "/start", ""},
		{http.MethodGet, base + "/files", ""},
		{http.MethodGet, base + "/subusers", ""},
		{http.MethodGet, base + "/databases", ""},
	} {
		if rec := do(t, h, tc.method, tc.path, tc.body, stranger); rec.Code != http.StatusNotFound ||
			!strings.Contains(rec.Body.String(), "server tidak ditemukan") {
			t.Fatalf("stranger %s %s: code=%d body=%s", tc.method, tc.path, rec.Code, rec.Body)
		}
	}
	if rec := do(t, h, http.MethodGet, "/api/servers", "", stranger); strings.Contains(rec.Body.String(), srv.ID) {
		t.Fatalf("stranger list leaks server: %s", rec.Body)
	}

	// Owner view: access_role owner with every permission.
	rec := do(t, h, http.MethodGet, base, "", owner)
	ownerView := decodeAccessServer(t, rec.Body.Bytes())
	if ownerView.AccessRole != "owner" || len(ownerView.Permissions) != 10 {
		t.Fatalf("owner view: %+v", ownerView)
	}

	// Admin view: access_role admin with every permission.
	rec = do(t, h, http.MethodGet, base, "", admin)
	if adminView := decodeAccessServer(t, rec.Body.Bytes()); adminView.AccessRole != "admin" ||
		len(adminView.Permissions) != 10 {
		t.Fatalf("admin view: %+v", adminView)
	}

	// Subuser with console.view only.
	addSubuser(t, h, owner, srv.ID,
		`{"email":"sub@gorvix.local","permissions":["console.view"]}`)

	rec = do(t, h, http.MethodGet, base, "", sub)
	if rec.Code != http.StatusOK {
		t.Fatalf("subuser get server: code=%d body=%s", rec.Code, rec.Body)
	}
	subView := decodeAccessServer(t, rec.Body.Bytes())
	if subView.AccessRole != "subuser" || len(subView.Permissions) != 1 ||
		subView.Permissions[0] != "console.view" {
		t.Fatalf("subuser view: %+v", subView)
	}
	// The shared server shows up in the subuser's list.
	if rec := do(t, h, http.MethodGet, "/api/servers", "", sub); !strings.Contains(rec.Body.String(), srv.ID) ||
		!strings.Contains(rec.Body.String(), `"access_role":"subuser"`) {
		t.Fatalf("subuser list missing shared server: %s", rec.Body)
	}

	// Everything beyond console.view is 403 with an Indonesian message.
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPost, base + "/start", ""},
		{http.MethodPost, base + "/stop", ""},
		{http.MethodPost, base + "/restart", ""},
		{http.MethodGet, base + "/files", ""},
		{http.MethodPut, base + "/files/content", `{"path":"a.txt","content":"x"}`},
		{http.MethodGet, base + "/backups", ""},
		{http.MethodPost, base + "/backups", `{}`},
		{http.MethodGet, base + "/schedules", ""},
		{http.MethodGet, base + "/databases", ""},
		{http.MethodPost, base + "/databases", `{"name":"db1"}`},
		{http.MethodPost, base + "/console/command", `{"command":"say hi"}`},
		// Owner-only actions are 403 too (the subuser knows it exists).
		{http.MethodPatch, base, `{"memory_limit_mb":256}`},
		{http.MethodDelete, base, ""},
		{http.MethodPost, base + "/subusers", `{"email":"asing@gorvix.local","permissions":[]}`},
	} {
		if rec := do(t, h, tc.method, tc.path, tc.body, sub); rec.Code != http.StatusForbidden {
			t.Fatalf("subuser console.view only %s %s: code=%d body=%s", tc.method, tc.path, rec.Code, rec.Body)
		}
	}

	// Grant power.start + files.read: those open up, the rest stays shut.
	rec = do(t, h, http.MethodPatch,
		fmt.Sprintf("%s/subusers/%d", base, subUser.ID),
		`{"permissions":["console.view","power.start","files.read"]}`, owner)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch subuser: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodGet, base+"/files", "", sub); rec.Code != http.StatusOK {
		t.Fatalf("subuser files.read list: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPut, base+"/files/content",
		`{"path":"a.txt","content":"x"}`, sub); rec.Code != http.StatusForbidden {
		t.Fatalf("subuser files.read write: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, base+"/start", "", sub); rec.Code != http.StatusOK {
		t.Fatalf("subuser power.start: code=%d body=%s", rec.Code, rec.Body)
	}
	// Still no power.stop / console.command.
	if rec := do(t, h, http.MethodPost, base+"/stop", "", sub); rec.Code != http.StatusForbidden {
		t.Fatalf("subuser stop without power.stop: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, base+"/console/command",
		`{"command":"say hi"}`, sub); rec.Code != http.StatusForbidden {
		t.Fatalf("subuser command without console.command: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, base+"/stop", "", owner); rec.Code != http.StatusOK {
		t.Fatalf("owner stop cleanup: code=%d body=%s", rec.Code, rec.Body)
	}
}

func TestSubuserCRUD(t *testing.T) {
	h, admin, owner, sub, _, srv, subUser := stage7Setup(t)
	base := "/api/servers/" + srv.ID + "/subusers"

	// Invalid permission, unregistered email, and the owner are 400.
	for _, body := range []string{
		`{"email":"sub@gorvix.local","permissions":["terbang"]}`,
		`{"email":"belum@gorvix.local","permissions":["console.view"]}`,
		`{"email":"owner@gorvix.local","permissions":["console.view"]}`,
		`{"permissions":["console.view"]}`,
	} {
		if rec := do(t, h, http.MethodPost, base, body, owner); rec.Code != http.StatusBadRequest {
			t.Fatalf("create subuser %s: code=%d body=%s", body, rec.Code, rec.Body)
		}
	}

	addSubuser(t, h, owner, srv.ID,
		`{"email":"Sub@Gorvix.Local","permissions":["files.read","console.view","console.view"]}`)

	// Duplicate is 409.
	if rec := do(t, h, http.MethodPost, base,
		`{"email":"sub@gorvix.local","permissions":[]}`, owner); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate subuser: code=%d body=%s", rec.Code, rec.Body)
	}

	// Owner and admin see everyone, can_manage true, all permissions.
	for _, cookie := range []*http.Cookie{owner, admin} {
		rec := do(t, h, http.MethodGet, base, "", cookie)
		var out struct {
			Subusers []struct {
				UserID      int64    `json:"user_id"`
				Email       string   `json:"email"`
				Permissions []string `json:"permissions"`
			} `json:"subusers"`
			MyPermissions []string `json:"my_permissions"`
			CanManage     bool     `json:"can_manage"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode subusers: %v body=%s", err, rec.Body)
		}
		if len(out.Subusers) != 1 || out.Subusers[0].UserID != subUser.ID ||
			out.Subusers[0].Email != "sub@gorvix.local" || !out.CanManage ||
			len(out.MyPermissions) != 10 {
			t.Fatalf("manager subuser list: %+v", out)
		}
		// Permissions come back deduplicated in canonical order.
		if got := strings.Join(out.Subusers[0].Permissions, ","); got != "console.view,files.read" {
			t.Fatalf("subuser permissions: %s", got)
		}
	}

	// The subuser sees only themselves, can_manage false.
	rec := do(t, h, http.MethodGet, base, "", sub)
	var self struct {
		Subusers []struct {
			UserID int64 `json:"user_id"`
		} `json:"subusers"`
		MyPermissions []string `json:"my_permissions"`
		CanManage     bool     `json:"can_manage"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &self); err != nil {
		t.Fatalf("decode self subusers: %v body=%s", err, rec.Body)
	}
	if len(self.Subusers) != 1 || self.Subusers[0].UserID != subUser.ID ||
		self.CanManage || len(self.MyPermissions) != 2 {
		t.Fatalf("subuser self list: %+v", self)
	}

	// PATCH invalid permission 400, unknown subuser 404, then a real update.
	if rec := do(t, h, http.MethodPatch, fmt.Sprintf("%s/%d", base, subUser.ID),
		`{"permissions":["nope"]}`, owner); rec.Code != http.StatusBadRequest {
		t.Fatalf("patch invalid permission: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPatch, base+"/99999",
		`{"permissions":[]}`, owner); rec.Code != http.StatusNotFound {
		t.Fatalf("patch unknown subuser: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPatch, fmt.Sprintf("%s/%d", base, subUser.ID),
		`{"permissions":["backup","schedule","database"]}`, owner); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"backup"`) {
		t.Fatalf("patch subuser: code=%d body=%s", rec.Code, rec.Body)
	}
	// The new grants work immediately.
	if rec := do(t, h, http.MethodGet, "/api/servers/"+srv.ID+"/backups", "", sub); rec.Code != http.StatusOK {
		t.Fatalf("subuser backup after grant: code=%d body=%s", rec.Code, rec.Body)
	}

	// DELETE removes access entirely; a second delete is 404.
	if rec := do(t, h, http.MethodDelete, fmt.Sprintf("%s/%d", base, subUser.ID), "", owner); rec.Code != http.StatusOK {
		t.Fatalf("delete subuser: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodGet, "/api/servers/"+srv.ID, "", sub); rec.Code != http.StatusNotFound {
		t.Fatalf("ex-subuser get server: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodDelete, fmt.Sprintf("%s/%d", base, subUser.ID), "", owner); rec.Code != http.StatusNotFound {
		t.Fatalf("delete subuser again: code=%d body=%s", rec.Code, rec.Body)
	}
}

type serverDatabaseJSON struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Filename string `json:"filename"`
	Path     string `json:"path"`
	Size     int64  `json:"size"`
}

func TestServerDatabases(t *testing.T) {
	h, dir := newTestServerDir(t)
	admin := loginCookie(t, h)
	createUserViaAPI(t, h, admin,
		`{"email":"owner@gorvix.local","password":"password-owner","max_servers":5,"max_memory_mb":4096,"max_cpu_percent":400}`)
	owner := loginAs(t, h, "owner@gorvix.local", "password-owner")
	srv := createServerViaAPI(t, h, owner, "punya-db", "")
	base := "/api/servers/" + srv.ID + "/databases"

	// Invalid names are 400.
	for _, body := range []string{
		`{"name":""}`, `{"name":"../jahat"}`, `{"name":"ada spasi"}`,
		`{"name":"titik.db"}`, fmt.Sprintf(`{"name":%q}`, strings.Repeat("a", 65)),
	} {
		if rec := do(t, h, http.MethodPost, base, body, owner); rec.Code != http.StatusBadRequest {
			t.Fatalf("create database %s: code=%d body=%s", body, rec.Code, rec.Body)
		}
	}

	// Create one: a real SQLite file under data/databases/<id>/.
	rec := do(t, h, http.MethodPost, base, `{"name":"utama"}`, owner)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create database: code=%d body=%s", rec.Code, rec.Body)
	}
	var created struct {
		Database serverDatabaseJSON `json:"database"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode database: %v body=%s", err, rec.Body)
	}
	db := created.Database
	if db.Name != "utama" || db.Filename != "utama.db" ||
		db.Path != "data/databases/"+srv.ID+"/utama.db" || db.Size <= 0 {
		t.Fatalf("created database view: %+v", db)
	}
	onDisk := filepath.Join(dir, "data", "databases", srv.ID, "utama.db")
	raw, err := os.ReadFile(onDisk)
	if err != nil {
		t.Fatalf("database file missing: %v", err)
	}
	if !strings.HasPrefix(string(raw), "SQLite format 3\x00") {
		t.Fatalf("database file is not SQLite, header %q", raw[:min(16, len(raw))])
	}

	// Duplicate name is 409; list shows the one database.
	if rec := do(t, h, http.MethodPost, base, `{"name":"utama"}`, owner); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate database: code=%d body=%s", rec.Code, rec.Body)
	}
	rec = do(t, h, http.MethodGet, base, "", owner)
	var list struct {
		Databases []serverDatabaseJSON `json:"databases"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Databases) != 1 {
		t.Fatalf("list databases: %v body=%s", err, rec.Body)
	}

	// Download is an attachment carrying the SQLite file.
	rec = do(t, h, http.MethodGet, fmt.Sprintf("%s/%d/download", base, db.ID), "", owner)
	if rec.Code != http.StatusOK ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), "utama.db") ||
		!strings.HasPrefix(rec.Body.String(), "SQLite format 3\x00") {
		t.Fatalf("download database: code=%d disposition=%q", rec.Code,
			rec.Header().Get("Content-Disposition"))
	}
	if rec := do(t, h, http.MethodGet, base+"/99999/download", "", owner); rec.Code != http.StatusNotFound {
		t.Fatalf("download unknown database: code=%d", rec.Code)
	}

	// Fill up to the 5-per-server limit; the sixth is 409.
	for _, name := range []string{"db2", "db3", "db4", "db5"} {
		if rec := do(t, h, http.MethodPost, base,
			fmt.Sprintf(`{"name":%q}`, name), owner); rec.Code != http.StatusCreated {
			t.Fatalf("create database %s: code=%d body=%s", name, rec.Code, rec.Body)
		}
	}
	if rec := do(t, h, http.MethodPost, base, `{"name":"db6"}`, owner); rec.Code != http.StatusConflict {
		t.Fatalf("sixth database: code=%d body=%s", rec.Code, rec.Body)
	}

	// Delete removes row and file; deleting again is 404.
	if rec := do(t, h, http.MethodDelete, fmt.Sprintf("%s/%d", base, db.ID), "", owner); rec.Code != http.StatusOK {
		t.Fatalf("delete database: code=%d body=%s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(onDisk); !os.IsNotExist(err) {
		t.Fatalf("database file still on disk: %v", err)
	}
	if rec := do(t, h, http.MethodDelete, fmt.Sprintf("%s/%d", base, db.ID), "", owner); rec.Code != http.StatusNotFound {
		t.Fatalf("delete database again: code=%d", rec.Code)
	}

	// Deleting the server cleans its databases folder too.
	if rec := do(t, h, http.MethodDelete, "/api/servers/"+srv.ID, "", owner); rec.Code != http.StatusOK {
		t.Fatalf("delete server: code=%d body=%s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(dir, "data", "databases", srv.ID)); !os.IsNotExist(err) {
		t.Fatalf("databases folder survives server delete: %v", err)
	}
}

type eggJSON struct {
	Name           string            `json:"name"`
	Image          string            `json:"image"`
	Description    string            `json:"description"`
	StartupCommand string            `json:"startup_command"`
	Env            map[string]string `json:"env"`
	Source         string            `json:"source"`
	Custom         bool              `json:"custom"`
}

func decodeEgg(t *testing.T, body []byte) eggJSON {
	t.Helper()
	var out struct {
		Egg eggJSON `json:"egg"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode egg: %v body=%s", err, body)
	}
	return out.Egg
}

func TestEggImportExportDelete(t *testing.T) {
	h, admin, owner, _, _, _, _ := stage7Setup(t)

	// Only admins (session) may import/export/delete eggs.
	if rec := do(t, h, http.MethodPost, "/api/eggs/import",
		`{"name":"punya-user","startup":"sleep 30"}`, owner); rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin import: code=%d body=%s", rec.Code, rec.Body)
	}

	// Gorvix format (startup alias, name lowercased).
	rec := do(t, h, http.MethodPost, "/api/eggs/import",
		`{"name":"Deno-Bot","description":"Deno bot","image":"denoland/deno:latest","startup":"deno run main.ts","env":{"MODE":"prod"}}`,
		admin)
	if rec.Code != http.StatusCreated {
		t.Fatalf("import gorvix egg: code=%d body=%s", rec.Code, rec.Body)
	}
	e := decodeEgg(t, rec.Body.Bytes())
	if e.Name != "deno-bot" || e.Source != "custom" || !e.Custom ||
		e.Image != "denoland/deno:latest" || e.StartupCommand != "deno run main.ts" ||
		e.Env["MODE"] != "prod" {
		t.Fatalf("imported gorvix egg: %+v", e)
	}

	// Pterodactyl format: deterministic image pick (sorted label),
	// {{VAR}} -> ${VAR}, env from variables defaults.
	rec = do(t, h, http.MethodPost, "/api/eggs/import",
		`{"name":"ptero-egg","description":"dari ptero","docker_images":{"Zulu":"img/zulu:1","Alpha":"img/alpha:1"},"startup":"./server --port {{SERVER_PORT}} --name {{ NAME }}","variables":[{"env_variable":"SERVER_PORT","default_value":"25565"},{"env_variable":"NAME","default_value":"lobby"},{"env_variable":"EMPTY","default_value":null}]}`,
		admin)
	if rec.Code != http.StatusCreated {
		t.Fatalf("import ptero egg: code=%d body=%s", rec.Code, rec.Body)
	}
	e = decodeEgg(t, rec.Body.Bytes())
	if e.Image != "img/alpha:1" ||
		e.StartupCommand != "./server --port ${SERVER_PORT} --name ${NAME}" ||
		e.Env["SERVER_PORT"] != "25565" || e.Env["NAME"] != "lobby" || e.Env["EMPTY"] != "" {
		t.Fatalf("imported ptero egg: %+v", e)
	}

	// Invalid imports are 400 with a clear message.
	for _, body := range []string{
		`{"name":"!!","startup":"sleep 30"}`,
		`{"name":"a","startup":"sleep 30"}`,
		`{"name":"tanpa-startup"}`,
		`{"name":"env-jelek","startup":"sleep 30","env":{"9BAD":"x"}}`,
		`{"name":"env-jelek2","docker_image":"img:1","startup":"sleep 30","variables":[{"env_variable":"ADA SPASI","default_value":"x"}]}`,
		`bukan json`,
	} {
		if rec := do(t, h, http.MethodPost, "/api/eggs/import", body, admin); rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid import %s: code=%d body=%s", body, rec.Code, rec.Body)
		}
	}

	// Name collisions with builtin and custom eggs are 409.
	for _, body := range []string{
		`{"name":"nodejs","startup":"sleep 30"}`,
		`{"name":"deno-bot","startup":"sleep 30"}`,
	} {
		if rec := do(t, h, http.MethodPost, "/api/eggs/import", body, admin); rec.Code != http.StatusConflict {
			t.Fatalf("collision import %s: code=%d body=%s", body, rec.Code, rec.Body)
		}
	}

	// Combined list is sorted and marks builtin vs custom.
	rec = do(t, h, http.MethodGet, "/api/eggs", "", owner)
	var list struct {
		Eggs []eggJSON `json:"eggs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode eggs: %v body=%s", err, rec.Body)
	}
	names := []string{}
	byName := map[string]eggJSON{}
	for _, egg := range list.Eggs {
		names = append(names, egg.Name)
		byName[egg.Name] = egg
	}
	if strings.Join(names, ",") != "deno-bot,nodejs,ptero-egg" {
		t.Fatalf("egg list order: %v", names)
	}
	if byName["nodejs"].Source != "builtin" || byName["nodejs"].Custom ||
		byName["deno-bot"].Source != "custom" || !byName["deno-bot"].Custom {
		t.Fatalf("egg sources: %+v", byName)
	}
	if rec := do(t, h, http.MethodGet, "/api/eggs/ptero-egg", "", owner); rec.Code != http.StatusOK {
		t.Fatalf("get custom egg: code=%d body=%s", rec.Code, rec.Body)
	}

	// A custom egg can create a server: startup and env come from it.
	rec = do(t, h, http.MethodPost, "/api/servers",
		`{"name":"dari-custom","egg":"deno-bot","runtime_mode":"process"}`, owner)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create server from custom egg: code=%d body=%s", rec.Code, rec.Body)
	}
	created := decodeAccessServer(t, rec.Body.Bytes())
	if created.Egg != "deno-bot" || created.Startup != "deno run main.ts" ||
		created.Env["MODE"] != "prod" || created.AccessRole != "owner" {
		t.Fatalf("server from custom egg: %+v", created)
	}

	// Export is admin-only Gorvix JSON that re-imports cleanly.
	if rec := do(t, h, http.MethodGet, "/api/eggs/deno-bot/export", "", owner); rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin export: code=%d", rec.Code)
	}
	rec = do(t, h, http.MethodGet, "/api/eggs/deno-bot/export", "", admin)
	if rec.Code != http.StatusOK ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), "deno-bot.json") {
		t.Fatalf("export egg: code=%d disposition=%q body=%s", rec.Code,
			rec.Header().Get("Content-Disposition"), rec.Body)
	}
	var exported map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &exported); err != nil ||
		exported["name"] != "deno-bot" || exported["startup_command"] != "deno run main.ts" ||
		exported["image"] != "denoland/deno:latest" {
		t.Fatalf("exported egg: %v %v", err, exported)
	}
	if rec := do(t, h, http.MethodGet, "/api/eggs/tidak-ada/export", "", admin); rec.Code != http.StatusNotFound {
		t.Fatalf("export missing egg: code=%d", rec.Code)
	}

	// Delete: custom ok, builtin 403, missing 404, non-admin 403.
	if rec := do(t, h, http.MethodDelete, "/api/eggs/deno-bot", "", owner); rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin delete egg: code=%d", rec.Code)
	}
	if rec := do(t, h, http.MethodDelete, "/api/eggs/nodejs", "", admin); rec.Code != http.StatusForbidden {
		t.Fatalf("delete builtin egg: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodDelete, "/api/eggs/tidak-ada", "", admin); rec.Code != http.StatusNotFound {
		t.Fatalf("delete missing egg: code=%d", rec.Code)
	}
	if rec := do(t, h, http.MethodDelete, "/api/eggs/deno-bot", "", admin); rec.Code != http.StatusOK {
		t.Fatalf("delete custom egg: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodGet, "/api/eggs/deno-bot", "", admin); rec.Code != http.StatusNotFound {
		t.Fatalf("deleted egg still visible: code=%d", rec.Code)
	}
	// The exported JSON re-imports after the delete.
	exportedRaw, _ := json.Marshal(exported)
	if rec := do(t, h, http.MethodPost, "/api/eggs/import", string(exportedRaw), admin); rec.Code != http.StatusCreated {
		t.Fatalf("re-import exported egg: code=%d body=%s", rec.Code, rec.Body)
	}
}

func TestSubuserConsoleWebSocket(t *testing.T) {
	h, _, owner, sub, stranger, srv, _ := stage7Setup(t)
	ts := httptest.NewServer(h)
	defer ts.Close()
	base := "/api/servers/" + srv.ID

	addSubuser(t, h, owner, srv.ID,
		`{"email":"sub@gorvix.local","permissions":["console.view"]}`)
	if rec := do(t, h, http.MethodPost, base+"/start", "", owner); rec.Code != http.StatusOK {
		t.Fatalf("owner start: code=%d body=%s", rec.Code, rec.Body)
	}
	defer do(t, h, http.MethodPost, base+"/stop", "", owner)

	// Stranger cannot even open the console (404 before upgrade).
	if _, resp, err := dialConsole(t, ts.URL, srv.ID, stranger); err == nil ||
		resp == nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("stranger console dial: err=%v resp=%v", err, resp)
	}

	// console.view opens it, but can_command is false and a command
	// attempt is answered with a permission error.
	conn, _, err := dialConsole(t, ts.URL, srv.ID, sub)
	if err != nil {
		t.Fatalf("subuser console dial: %v", err)
	}
	defer conn.CloseNow()
	msgs := readUntil(t, conn, "status", func(m consoleMessage) bool { return m.Type == "status" })
	if msgs[len(msgs)-1].CanCommand {
		t.Fatalf("subuser without console.command got can_command=true: %+v", msgs)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := wsjson.Write(ctx, conn, map[string]string{
		"type": "command", "text": "say halo",
	}); err != nil {
		t.Fatalf("subuser console write: %v", err)
	}
	readUntil(t, conn, "permission error", func(m consoleMessage) bool {
		return m.Type == "error" && strings.Contains(m.Message, "console.command")
	})
}

// Deleting a user removes their subuser grants with them.
func TestDeleteUserRemovesSubuserGrants(t *testing.T) {
	h, admin, owner, _, _, srv, subUser := stage7Setup(t)
	addSubuser(t, h, owner, srv.ID,
		`{"email":"sub@gorvix.local","permissions":["console.view"]}`)
	if rec := do(t, h, http.MethodDelete,
		fmt.Sprintf("/api/users/%d", subUser.ID), "", admin); rec.Code != http.StatusOK {
		t.Fatalf("delete subuser user: code=%d body=%s", rec.Code, rec.Body)
	}
	rec := do(t, h, http.MethodGet, "/api/servers/"+srv.ID+"/subusers", "", owner)
	if !strings.Contains(rec.Body.String(), `"subusers":[]`) {
		t.Fatalf("subuser grant survives user delete: %s", rec.Body)
	}
}
