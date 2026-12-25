package server_test

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileManager(t *testing.T) {
	h := newTestServer(t)
	cookie := loginCookie(t, h)

	rec := do(t, h, http.MethodPost, "/api/servers",
		`{"name":"files-test","egg":"nodejs","runtime_mode":"process"}`, cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create server: code=%d body=%s", rec.Code, rec.Body)
	}
	created := decodeServer(t, rec.Body.Bytes())
	base := "/api/servers/" + created.Server.ID + "/files"
	workdir := created.Server.Workdir

	// Auth required.
	if rec := do(t, h, http.MethodGet, base, "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("files without session: code=%d", rec.Code)
	}
	// Unknown server -> 404.
	if rec := do(t, h, http.MethodGet, "/api/servers/nope/files", "", cookie); rec.Code != http.StatusNotFound {
		t.Fatalf("files unknown server: code=%d body=%s", rec.Code, rec.Body)
	}

	// Create folder + file, write content, read it back.
	if rec := do(t, h, http.MethodPost, base, `{"path":"src","is_dir":true}`, cookie); rec.Code != http.StatusCreated {
		t.Fatalf("create folder: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, base, `{"path":"src/index.js"}`, cookie); rec.Code != http.StatusCreated {
		t.Fatalf("create file: code=%d body=%s", rec.Code, rec.Body)
	}
	// Creating again conflicts instead of overwriting.
	if rec := do(t, h, http.MethodPost, base, `{"path":"src/index.js"}`, cookie); rec.Code != http.StatusConflict {
		t.Fatalf("create existing: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPut, base+"/content",
		`{"path":"src/index.js","content":"console.log('halo')\n"}`, cookie); rec.Code != http.StatusOK {
		t.Fatalf("write: code=%d body=%s", rec.Code, rec.Body)
	}
	onDisk, err := os.ReadFile(filepath.Join(workdir, "src", "index.js"))
	if err != nil || string(onDisk) != "console.log('halo')\n" {
		t.Fatalf("disk content: %q err=%v", onDisk, err)
	}
	rec = do(t, h, http.MethodGet, base+"/content?path="+url.QueryEscape("src/index.js"), "", cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "console.log") {
		t.Fatalf("read: code=%d body=%s", rec.Code, rec.Body)
	}

	// List root and subfolder.
	rec = do(t, h, http.MethodGet, base, "", cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"src"`) ||
		!strings.Contains(rec.Body.String(), `"is_dir":true`) {
		t.Fatalf("list root: code=%d body=%s", rec.Code, rec.Body)
	}
	rec = do(t, h, http.MethodGet, base+"?path=src", "", cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"path":"src/index.js"`) {
		t.Fatalf("list src: code=%d body=%s", rec.Code, rec.Body)
	}

	// Upload (multipart, streamed) then download it back.
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, _ := mw.CreateFormFile("file", "data.txt")
	_, _ = part.Write([]byte("isi upload"))
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, base+"/upload?path=src", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(cookie)
	upRec := httptest.NewRecorder()
	h.ServeHTTP(upRec, req)
	if upRec.Code != http.StatusCreated || !strings.Contains(upRec.Body.String(), `"name":"data.txt"`) {
		t.Fatalf("upload: code=%d body=%s", upRec.Code, upRec.Body)
	}
	rec = do(t, h, http.MethodGet, base+"/download?path="+url.QueryEscape("src/data.txt"), "", cookie)
	if rec.Code != http.StatusOK || rec.Body.String() != "isi upload" ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), "data.txt") {
		t.Fatalf("download: code=%d body=%s disp=%s", rec.Code, rec.Body, rec.Header().Get("Content-Disposition"))
	}

	// Rename / move.
	if rec := do(t, h, http.MethodPost, base+"/rename",
		`{"from":"src/data.txt","to":"data-baru.txt"}`, cookie); rec.Code != http.StatusOK {
		t.Fatalf("rename: code=%d body=%s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(workdir, "data-baru.txt")); err != nil {
		t.Fatalf("renamed file missing: %v", err)
	}

	// Binary file cannot be read as text.
	if err := os.WriteFile(filepath.Join(workdir, "bin.dat"), []byte{0x00, 0x01, 0x02}, 0o644); err != nil {
		t.Fatal(err)
	}
	rec = do(t, h, http.MethodGet, base+"/content?path=bin.dat", "", cookie)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "binary") {
		t.Fatalf("read binary: code=%d body=%s", rec.Code, rec.Body)
	}

	// Oversized text file is refused by the editor.
	big := strings.Repeat("a", (1<<20)+1)
	if err := os.WriteFile(filepath.Join(workdir, "big.txt"), []byte(big), 0o644); err != nil {
		t.Fatal(err)
	}
	if rec := do(t, h, http.MethodGet, base+"/content?path=big.txt", "", cookie); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("read big: code=%d body=%s", rec.Code, rec.Body)
	}

	// Path traversal is rejected everywhere.
	for _, p := range []string{"../gorvix.db", "../../etc/passwd", "/etc/passwd", "src/../../x"} {
		esc := url.QueryEscape(p)
		if rec := do(t, h, http.MethodGet, base+"/content?path="+esc, "", cookie); rec.Code != http.StatusBadRequest {
			t.Fatalf("traversal read %q: code=%d body=%s", p, rec.Code, rec.Body)
		}
		if rec := do(t, h, http.MethodDelete, base+"?path="+esc, "", cookie); rec.Code != http.StatusBadRequest {
			t.Fatalf("traversal delete %q: code=%d body=%s", p, rec.Code, rec.Body)
		}
	}
	if rec := do(t, h, http.MethodPut, base+"/content",
		`{"path":"../evil.txt","content":"x"}`, cookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("traversal write: code=%d body=%s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(workdir, "..", "evil.txt")); !os.IsNotExist(err) {
		t.Fatalf("traversal wrote outside workdir")
	}

	// Symlink escaping the workdir is rejected for read/write/delete/list.
	outside := filepath.Join(filepath.Dir(workdir), "outside-secret.txt")
	if err := os.WriteFile(outside, []byte("rahasia"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(workdir, "link-keluar")); err != nil {
		t.Fatal(err)
	}
	if rec := do(t, h, http.MethodGet, base+"/content?path=link-keluar", "", cookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("symlink read: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPut, base+"/content",
		`{"path":"link-keluar","content":"diubah"}`, cookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("symlink write: code=%d body=%s", rec.Code, rec.Body)
	}
	if raw, _ := os.ReadFile(outside); string(raw) != "rahasia" {
		t.Fatalf("outside file modified through symlink: %q", raw)
	}
	if err := os.Symlink(filepath.Dir(workdir), filepath.Join(workdir, "dir-keluar")); err != nil {
		t.Fatal(err)
	}
	if rec := do(t, h, http.MethodGet, base+"?path=dir-keluar", "", cookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("symlink dir list: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, base, `{"path":"dir-keluar/evil.txt"}`, cookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("create through symlink dir: code=%d body=%s", rec.Code, rec.Body)
	}

	// .gorvix.log is hidden and protected.
	if err := os.WriteFile(filepath.Join(workdir, ".gorvix.log"), []byte("log internal\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec = do(t, h, http.MethodGet, base, "", cookie)
	if strings.Contains(rec.Body.String(), ".gorvix.log") {
		t.Fatalf("protected log listed: %s", rec.Body)
	}
	if rec := do(t, h, http.MethodGet, base+"/content?path=.gorvix.log", "", cookie); rec.Code != http.StatusForbidden {
		t.Fatalf("read protected: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodDelete, base+"?path=.gorvix.log", "", cookie); rec.Code != http.StatusForbidden {
		t.Fatalf("delete protected: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPut, base+"/content",
		`{"path":".gorvix.log","content":"x"}`, cookie); rec.Code != http.StatusForbidden {
		t.Fatalf("write protected: code=%d body=%s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(workdir, ".gorvix.log")); err != nil {
		t.Fatalf("protected log gone: %v", err)
	}

	// Delete file and folder recursively; root delete refused.
	if rec := do(t, h, http.MethodDelete, base+"?path=data-baru.txt", "", cookie); rec.Code != http.StatusOK {
		t.Fatalf("delete file: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodDelete, base+"?path=src", "", cookie); rec.Code != http.StatusOK {
		t.Fatalf("delete folder: code=%d body=%s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(workdir, "src")); !os.IsNotExist(err) {
		t.Fatalf("folder still exists after delete")
	}
	if rec := do(t, h, http.MethodDelete, base+"?path=", "", cookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("delete root: code=%d body=%s", rec.Code, rec.Body)
	}
}
