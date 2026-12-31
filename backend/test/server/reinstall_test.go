package server_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReinstallServer(t *testing.T) {
	h, admin, owner, sub, stranger, srv, _ := stage7Setup(t)
	base := "/api/servers/" + srv.ID
	addSubuser(t, h, owner, srv.ID,
		`{"email":"sub@gorvix.local","permissions":["console.view"]}`)
	keep := filepath.Join(srv.Workdir, "keep.txt")
	if err := os.WriteFile(keep, []byte("tetap"), 0o644); err != nil {
		t.Fatal(err)
	}
	body := `{"egg":"python","wipe_files":false}`
	if rec := do(t, h, http.MethodPost, base+"/reinstall", body, sub); rec.Code != http.StatusForbidden {
		t.Fatalf("subuser reinstall: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, base+"/reinstall", body, stranger); rec.Code != http.StatusNotFound {
		t.Fatalf("stranger reinstall: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, base+"/reinstall", `{"egg":"tidakada"}`, owner); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown egg reinstall: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, base+"/start", "", owner); rec.Code != http.StatusOK {
		t.Fatalf("start before reinstall: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, base+"/reinstall", body, owner); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "harus berhenti dulu") {
		t.Fatalf("running reinstall: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, base+"/stop", "", owner); rec.Code != http.StatusOK {
		t.Fatalf("stop before reinstall: code=%d body=%s", rec.Code, rec.Body)
	}

	rec := do(t, h, http.MethodPost, base+"/reinstall", body, owner)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner reinstall keep files: code=%d body=%s", rec.Code, rec.Body)
	}
	got := decodeAccessServer(t, rec.Body.Bytes())
	if got.Egg != "python" || got.Startup != "python3 main.py" {
		t.Fatalf("reinstalled egg/startup: %+v", got)
	}
	if raw, err := os.ReadFile(keep); err != nil || string(raw) != "tetap" {
		t.Fatalf("keep file after reinstall: raw=%q err=%v", raw, err)
	}

	rec = do(t, h, http.MethodPost, base+"/reinstall",
		`{"egg":"nodejs","wipe_files":true}`, admin)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin reinstall wipe files: code=%d body=%s", rec.Code, rec.Body)
	}
	got = decodeAccessServer(t, rec.Body.Bytes())
	if got.Egg != "nodejs" || got.Startup != "node index.js" {
		t.Fatalf("admin reinstalled egg/startup: %+v", got)
	}
	if _, err := os.Stat(keep); !os.IsNotExist(err) {
		t.Fatalf("wiped file still exists: err=%v", err)
	}
	entries, err := os.ReadDir(srv.Workdir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("workdir after wipe: entries=%v err=%v", entries, err)
	}

	rec = do(t, h, http.MethodGet, "/api/activity", "", admin)
	if rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"action":"server.reinstall"`) ||
		!strings.Contains(rec.Body.String(), "dari egg nodejs ke egg python, file disimpan") ||
		!strings.Contains(rec.Body.String(), "dari egg python ke egg nodejs, file dihapus bersih") {
		t.Fatalf("reinstall activity: code=%d body=%s", rec.Code, rec.Body)
	}
}
