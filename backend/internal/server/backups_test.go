package server_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type backupJSON struct {
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	CreatedAt string `json:"created_at"`
}

func decodeBackup(t *testing.T, body []byte) backupJSON {
	t.Helper()
	var out struct {
		Backup backupJSON `json:"backup"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode backup: %v body=%s", err, body)
	}
	return out.Backup
}

func listBackupsViaAPI(t *testing.T, h http.Handler, cookie *http.Cookie, serverID string) []backupJSON {
	t.Helper()
	rec := do(t, h, http.MethodGet, "/api/servers/"+serverID+"/backups", "", cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("list backups: code=%d body=%s", rec.Code, rec.Body)
	}
	var out struct {
		Backups []backupJSON `json:"backups"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode backups: %v body=%s", err, rec.Body)
	}
	if out.Backups == nil {
		t.Fatalf("backups must be [] not null: %s", rec.Body)
	}
	return out.Backups
}

func writeWorkdirFile(t *testing.T, workdir, rel, content string) {
	t.Helper()
	p := filepath.Join(workdir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readWorkdirFile(t *testing.T, workdir, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(workdir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

// tarEntries lists the entry names of a tar.gz blob.
func tarEntries(t *testing.T, data []byte) []string {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	tr := tar.NewReader(gz)
	names := []string{}
	for {
		header, err := tr.Next()
		if err == io.EOF {
			return names
		}
		if err != nil {
			t.Fatalf("tar next: %v", err)
		}
		names = append(names, header.Name)
	}
}

func TestBackupCreateRestoreRoundTrip(t *testing.T) {
	h, dir := newTestServerDir(t)
	cookie := loginCookie(t, h)
	srv := createServerViaAPI(t, h, cookie, "backup-me", "")
	base := "/api/servers/" + srv.ID + "/backups"

	if got := listBackupsViaAPI(t, h, cookie, srv.ID); len(got) != 0 {
		t.Fatalf("initial backups: %+v", got)
	}

	writeWorkdirFile(t, srv.Workdir, "index.js", "console.log('v1')\n")
	writeWorkdirFile(t, srv.Workdir, "data/config.json", `{"v":1}`)
	writeWorkdirFile(t, srv.Workdir, ".gorvix.log", "log lama\n")
	if err := os.MkdirAll(filepath.Join(srv.Workdir, "empty-dir"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Explicit name gets the .tar.gz suffix.
	rec := do(t, h, http.MethodPost, base, `{"name":"sebelum-update"}`, cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create backup: code=%d body=%s", rec.Code, rec.Body)
	}
	backup := decodeBackup(t, rec.Body.Bytes())
	if backup.Name != "sebelum-update.tar.gz" || backup.Size <= 0 || backup.CreatedAt == "" {
		t.Fatalf("backup: %+v", backup)
	}
	if _, err := os.Stat(filepath.Join(dir, "data", "backups", srv.ID, backup.Name)); err != nil {
		t.Fatalf("backup file on disk: %v", err)
	}

	// Same name again -> 409. Traversal name -> 400.
	if rec := do(t, h, http.MethodPost, base, `{"name":"sebelum-update"}`, cookie); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate backup: code=%d body=%s", rec.Code, rec.Body)
	}
	for _, bad := range []string{`{"name":"../evil"}`, `{"name":"a/b"}`, `{"name":".."}`, `{"name":".hidden"}`} {
		if rec := do(t, h, http.MethodPost, base, bad, cookie); rec.Code != http.StatusBadRequest {
			t.Fatalf("bad backup name %s: code=%d body=%s", bad, rec.Code, rec.Body)
		}
	}

	// Download: real tar.gz, and .gorvix.log is not inside.
	rec = do(t, h, http.MethodGet, base+"/"+backup.Name+"/download", "", cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("download: code=%d body=%s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "gzip") {
		t.Fatalf("download content-type: %q", ct)
	}
	entries := tarEntries(t, rec.Body.Bytes())
	joined := strings.Join(entries, " ")
	if !strings.Contains(joined, "index.js") || !strings.Contains(joined, "data/config.json") ||
		strings.Contains(joined, ".gorvix.log") {
		t.Fatalf("archive entries: %v", entries)
	}

	// Change everything, then restore: contents return exactly, the
	// current log survives, files added after the backup disappear.
	writeWorkdirFile(t, srv.Workdir, "index.js", "console.log('v2')\n")
	writeWorkdirFile(t, srv.Workdir, "baru.txt", "baru")
	writeWorkdirFile(t, srv.Workdir, ".gorvix.log", "log sekarang\n")
	if err := os.Remove(filepath.Join(srv.Workdir, "data", "config.json")); err != nil {
		t.Fatal(err)
	}
	rec = do(t, h, http.MethodPost, base+"/"+backup.Name+"/restore", "", cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("restore: code=%d body=%s", rec.Code, rec.Body)
	}
	if got := readWorkdirFile(t, srv.Workdir, "index.js"); got != "console.log('v1')\n" {
		t.Fatalf("index.js after restore: %q", got)
	}
	if got := readWorkdirFile(t, srv.Workdir, "data/config.json"); got != `{"v":1}` {
		t.Fatalf("config after restore: %q", got)
	}
	if got := readWorkdirFile(t, srv.Workdir, ".gorvix.log"); got != "log sekarang\n" {
		t.Fatalf(".gorvix.log after restore: %q, want preserved current log", got)
	}
	if _, err := os.Stat(filepath.Join(srv.Workdir, "baru.txt")); !os.IsNotExist(err) {
		t.Fatalf("baru.txt should be gone after restore: err=%v", err)
	}
	if info, err := os.Stat(filepath.Join(srv.Workdir, "empty-dir")); err != nil || !info.IsDir() {
		t.Fatalf("empty-dir after restore: err=%v", err)
	}

	// Default name is a timestamp; delete works; missing backup 404s.
	rec = do(t, h, http.MethodPost, base, `{}`, cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("default-name backup: code=%d body=%s", rec.Code, rec.Body)
	}
	def := decodeBackup(t, rec.Body.Bytes())
	if !strings.HasPrefix(def.Name, "backup-") || !strings.HasSuffix(def.Name, ".tar.gz") {
		t.Fatalf("default backup name: %q", def.Name)
	}
	if got := listBackupsViaAPI(t, h, cookie, srv.ID); len(got) != 2 {
		t.Fatalf("backups after two creates: %+v", got)
	}
	if rec := do(t, h, http.MethodDelete, base+"/"+def.Name, "", cookie); rec.Code != http.StatusOK {
		t.Fatalf("delete backup: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodDelete, base+"/"+def.Name, "", cookie); rec.Code != http.StatusNotFound {
		t.Fatalf("delete missing backup: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, base+"/tidak-ada.tar.gz/restore", "", cookie); rec.Code != http.StatusNotFound {
		t.Fatalf("restore missing backup: code=%d body=%s", rec.Code, rec.Body)
	}
	// Traversal in the URL name is rejected, never resolved outside.
	if rec := do(t, h, http.MethodGet, base+"/..%2F..%2Fevil.tar.gz/download", "", cookie); rec.Code == http.StatusOK {
		t.Fatalf("traversal download must not succeed: code=%d", rec.Code)
	}

	// Deleting the server deletes its backup folder too.
	if rec := do(t, h, http.MethodDelete, "/api/servers/"+srv.ID, "", cookie); rec.Code != http.StatusOK {
		t.Fatalf("delete server: code=%d body=%s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(dir, "data", "backups", srv.ID)); !os.IsNotExist(err) {
		t.Fatalf("backup folder after server delete: err=%v", err)
	}
}

// writeRawArchive drops a hand-crafted tar.gz into the backup folder,
// simulating a hostile or corrupted archive.
func writeRawArchive(t *testing.T, dir, serverID, name string, headers []*tar.Header, bodies []string) {
	t.Helper()
	backupDir := filepath.Join(dir, "data", "backups", serverID)
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for i, header := range headers {
		if header.Typeflag == tar.TypeReg {
			header.Size = int64(len(bodies[i]))
		}
		if err := tw.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if header.Typeflag == tar.TypeReg {
			if _, err := tw.Write([]byte(bodies[i])); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backupDir, name), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBackupRestoreRejectsHostileArchives(t *testing.T) {
	h, dir := newTestServerDir(t)
	cookie := loginCookie(t, h)
	srv := createServerViaAPI(t, h, cookie, "hostile", "")
	base := "/api/servers/" + srv.ID + "/backups"
	writeWorkdirFile(t, srv.Workdir, "aman.txt", "utuh")
	writeWorkdirFile(t, srv.Workdir, ".gorvix.log", "log utuh\n")

	cases := []struct {
		name    string
		headers []*tar.Header
		bodies  []string
	}{
		{"traversal.tar.gz",
			[]*tar.Header{{Name: "ok.txt", Typeflag: tar.TypeReg, Mode: 0o644},
				{Name: "../evil.txt", Typeflag: tar.TypeReg, Mode: 0o644}},
			[]string{"ok", "evil"}},
		{"absolute.tar.gz",
			[]*tar.Header{{Name: "/tmp/evil.txt", Typeflag: tar.TypeReg, Mode: 0o644}},
			[]string{"evil"}},
		{"symlink.tar.gz",
			[]*tar.Header{{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "/etc", Mode: 0o777},
				{Name: "link/passwd", Typeflag: tar.TypeReg, Mode: 0o644}},
			[]string{"", "evil"}},
		{"hardlink.tar.gz",
			[]*tar.Header{{Name: "hard", Typeflag: tar.TypeLink, Linkname: "/etc/passwd", Mode: 0o644}},
			[]string{""}},
		{"device.tar.gz",
			[]*tar.Header{{Name: "dev", Typeflag: tar.TypeChar, Mode: 0o644, Devmajor: 1, Devminor: 3}},
			[]string{""}},
	}
	for _, tc := range cases {
		writeRawArchive(t, dir, srv.ID, tc.name, tc.headers, tc.bodies)
		rec := do(t, h, http.MethodPost, base+"/"+tc.name+"/restore", "", cookie)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("restore %s: code=%d body=%s, want 400", tc.name, rec.Code, rec.Body)
		}
		// The workdir is exactly as before: validation happens before
		// anything is touched, even the valid first entry.
		if got := readWorkdirFile(t, srv.Workdir, "aman.txt"); got != "utuh" {
			t.Fatalf("workdir changed by %s: aman.txt=%q", tc.name, got)
		}
		if _, err := os.Stat(filepath.Join(srv.Workdir, "ok.txt")); !os.IsNotExist(err) {
			t.Fatalf("ok.txt from %s must not be extracted", tc.name)
		}
		if _, err := os.Lstat(filepath.Join(srv.Workdir, "link")); !os.IsNotExist(err) {
			t.Fatalf("symlink from %s must not be created", tc.name)
		}
	}
	if got := readWorkdirFile(t, srv.Workdir, ".gorvix.log"); got != "log utuh\n" {
		t.Fatalf("log changed: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "data", "servers", "evil.txt")); !os.IsNotExist(err) {
		t.Fatal("traversal wrote outside the workdir")
	}

	// A file that is not tar.gz at all is a clean 400 too.
	backupDir := filepath.Join(dir, "data", "backups", srv.ID)
	if err := os.WriteFile(filepath.Join(backupDir, "rusak.tar.gz"), []byte("bukan arsip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if rec := do(t, h, http.MethodPost, base+"/rusak.tar.gz/restore", "", cookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("restore corrupt archive: code=%d body=%s", rec.Code, rec.Body)
	}
	if got := readWorkdirFile(t, srv.Workdir, "aman.txt"); got != "utuh" {
		t.Fatalf("workdir changed by corrupt archive: %q", got)
	}
}

func TestBackupLimitAndRestoreWhileRunning(t *testing.T) {
	h := newTestServer(t)
	cookie := loginCookie(t, h)
	srv := createServerViaAPI(t, h, cookie, "limit", "")
	base := "/api/servers/" + srv.ID + "/backups"
	writeWorkdirFile(t, srv.Workdir, "a.txt", "a")

	for i := 1; i <= 10; i++ {
		body := fmt.Sprintf(`{"name":"b%d"}`, i)
		if rec := do(t, h, http.MethodPost, base, body, cookie); rec.Code != http.StatusCreated {
			t.Fatalf("backup %d: code=%d body=%s", i, rec.Code, rec.Body)
		}
	}
	rec := do(t, h, http.MethodPost, base, `{"name":"b11"}`, cookie)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "maksimal 10 backup") {
		t.Fatalf("11th backup: code=%d body=%s, want 409 limit error", rec.Code, rec.Body)
	}

	// Restore while running -> 409; after stop it works.
	if rec := do(t, h, http.MethodPost, "/api/servers/"+srv.ID+"/start", "", cookie); rec.Code != http.StatusOK {
		t.Fatalf("start: code=%d body=%s", rec.Code, rec.Body)
	}
	rec = do(t, h, http.MethodPost, base+"/b1.tar.gz/restore", "", cookie)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "berhenti") {
		t.Fatalf("restore while running: code=%d body=%s, want 409", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, "/api/servers/"+srv.ID+"/stop", "", cookie); rec.Code != http.StatusOK {
		t.Fatalf("stop: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, base+"/b1.tar.gz/restore", "", cookie); rec.Code != http.StatusOK {
		t.Fatalf("restore after stop: code=%d body=%s", rec.Code, rec.Body)
	}
}
