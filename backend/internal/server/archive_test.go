package server_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type zipEntry struct {
	name string
	body string
	mode os.FileMode
}

func writeZip(t *testing.T, dest string, entries []zipEntry) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		header := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.mode != 0 {
			header.SetMode(e.mode)
		}
		w, err := zw.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeTarGz(t *testing.T, dest string, entries []zipEntry) {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		header := &tar.Header{
			Name: e.name, Mode: 0o644, Size: int64(len(e.body)),
			Typeflag: tar.TypeReg,
		}
		if e.mode&os.ModeSymlink != 0 {
			header.Typeflag = tar.TypeSymlink
			header.Linkname = e.body
			header.Size = 0
		}
		if strings.HasSuffix(e.name, "/") {
			header.Typeflag = tar.TypeDir
			header.Size = 0
			header.Mode = 0o755
		}
		if err := tw.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if header.Typeflag == tar.TypeReg {
			if _, err := tw.Write([]byte(e.body)); err != nil {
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
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFileArchiveExtractCompress(t *testing.T) {
	h, _, owner, sub, _, srv, _ := stage7Setup(t)
	base := "/api/servers/" + srv.ID + "/files"
	workdir := srv.Workdir

	// A normal zip extracts into the folder it sits in, nested included.
	writeZip(t, filepath.Join(workdir, "project.zip"), []zipEntry{
		{name: "app/", mode: os.ModeDir | 0o755},
		{name: "app/index.js", body: "console.log('halo')\n"},
		{name: "app/package.json", body: "{}\n"},
		{name: "README.md", body: "halo\n"},
	})
	rec := do(t, h, http.MethodPost, base+"/extract", `{"path":"project.zip"}`, owner)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"entries":4`) {
		t.Fatalf("extract zip: code=%d body=%s", rec.Code, rec.Body)
	}
	if data, err := os.ReadFile(filepath.Join(workdir, "app", "index.js")); err != nil ||
		string(data) != "console.log('halo')\n" {
		t.Fatalf("extracted content: %q err=%v", data, err)
	}

	// tar.gz extracts too, into an explicit destination folder.
	if err := os.MkdirAll(filepath.Join(workdir, "tujuan"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTarGz(t, filepath.Join(workdir, "data.tar.gz"), []zipEntry{
		{name: "bot/", mode: os.ModeDir},
		{name: "bot/main.py", body: "print('halo')\n"},
	})
	rec = do(t, h, http.MethodPost, base+"/extract",
		`{"path":"data.tar.gz","destination":"tujuan"}`, owner)
	if rec.Code != http.StatusOK {
		t.Fatalf("extract tar.gz: code=%d body=%s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(workdir, "tujuan", "bot", "main.py")); err != nil {
		t.Fatalf("tar.gz content missing: %v", err)
	}

	// Zip-slip and friends are rejected before anything is written:
	// traversal, absolute, symlink entries, tar hardlink-style symlink.
	evil := []struct {
		file  string
		write func()
	}{
		{"slip.zip", func() {
			writeZip(t, filepath.Join(workdir, "slip.zip"), []zipEntry{
				{name: "aman.txt", body: "aman"},
				{name: "../evil.txt", body: "jahat"},
			})
		}},
		{"abs.zip", func() {
			writeZip(t, filepath.Join(workdir, "abs.zip"), []zipEntry{
				{name: "/tmp/evil.txt", body: "jahat"},
			})
		}},
		{"link.zip", func() {
			writeZip(t, filepath.Join(workdir, "link.zip"), []zipEntry{
				{name: "tautan", body: "/etc/passwd", mode: os.ModeSymlink | 0o777},
			})
		}},
		{"slip.tgz", func() {
			writeTarGz(t, filepath.Join(workdir, "slip.tgz"), []zipEntry{
				{name: "../../evil.txt", body: "jahat"},
			})
		}},
		{"link.tar.gz", func() {
			writeTarGz(t, filepath.Join(workdir, "link.tar.gz"), []zipEntry{
				{name: "tautan", body: "/etc/passwd", mode: os.ModeSymlink},
			})
		}},
	}
	for _, tc := range evil {
		tc.write()
		rec := do(t, h, http.MethodPost, base+"/extract",
			fmt.Sprintf(`{"path":%q}`, tc.file), owner)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("extract %s: code=%d body=%s", tc.file, rec.Code, rec.Body)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(workdir), "evil.txt")); !os.IsNotExist(err) {
		t.Fatalf("zip-slip wrote outside the workdir")
	}
	if _, err := os.Stat(filepath.Join(workdir, "aman.txt")); !os.IsNotExist(err) {
		t.Fatalf("rejected archive still wrote its safe entries")
	}
	if _, err := os.Lstat(filepath.Join(workdir, "tautan")); !os.IsNotExist(err) {
		t.Fatalf("symlink entry was created")
	}

	// A .gorvix.log entry never overwrites the live log.
	if err := os.WriteFile(filepath.Join(workdir, ".gorvix.log"), []byte("log asli\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeZip(t, filepath.Join(workdir, "log.zip"), []zipEntry{
		{name: ".gorvix.log", body: "log palsu\n"},
		{name: "lain.txt", body: "lain\n"},
	})
	rec = do(t, h, http.MethodPost, base+"/extract", `{"path":"log.zip"}`, owner)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"skipped":1`) {
		t.Fatalf("extract log.zip: code=%d body=%s", rec.Code, rec.Body)
	}
	if data, _ := os.ReadFile(filepath.Join(workdir, ".gorvix.log")); string(data) != "log asli\n" {
		t.Fatalf("protected log overwritten: %q", data)
	}

	// Non-archives and missing files are refused.
	if rec := do(t, h, http.MethodPost, base+"/extract", `{"path":"README.md"}`, owner); rec.Code != http.StatusBadRequest {
		t.Fatalf("extract non-archive: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, base+"/extract", `{"path":"tidak-ada.zip"}`, owner); rec.Code != http.StatusNotFound {
		t.Fatalf("extract missing: code=%d body=%s", rec.Code, rec.Body)
	}

	// Compress a folder, then extract the result elsewhere: roundtrip.
	rec = do(t, h, http.MethodPost, base+"/compress", `{"path":"app"}`, owner)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"path":"app.zip"`) {
		t.Fatalf("compress folder: code=%d body=%s", rec.Code, rec.Body)
	}
	if err := os.MkdirAll(filepath.Join(workdir, "hasil"), 0o755); err != nil {
		t.Fatal(err)
	}
	rec = do(t, h, http.MethodPost, base+"/extract",
		`{"path":"app.zip","destination":"hasil"}`, owner)
	if rec.Code != http.StatusOK {
		t.Fatalf("extract roundtrip: code=%d body=%s", rec.Code, rec.Body)
	}
	if data, err := os.ReadFile(filepath.Join(workdir, "hasil", "app", "index.js")); err != nil ||
		string(data) != "console.log('halo')\n" {
		t.Fatalf("roundtrip content: %q err=%v", data, err)
	}

	// Compressing again auto-renames instead of overwriting app.zip.
	before, _ := os.Stat(filepath.Join(workdir, "app.zip"))
	rec = do(t, h, http.MethodPost, base+"/compress", `{"path":"app"}`, owner)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"path":"app (1).zip"`) {
		t.Fatalf("compress again: code=%d body=%s", rec.Code, rec.Body)
	}
	after, _ := os.Stat(filepath.Join(workdir, "app.zip"))
	if before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		t.Fatalf("existing archive was overwritten")
	}

	// Compress a single file.
	rec = do(t, h, http.MethodPost, base+"/compress", `{"path":"README.md"}`, owner)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"path":"README.md.zip"`) {
		t.Fatalf("compress file: code=%d body=%s", rec.Code, rec.Body)
	}

	// Subuser with files.read only: extract and compress are 403.
	addSubuser(t, h, owner, srv.ID, `{"email":"sub@gorvix.local","permissions":["files.read"]}`)
	for _, path := range []string{"/extract", "/compress"} {
		rec := do(t, h, http.MethodPost, base+path, `{"path":"app.zip"}`, sub)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("subuser files.read %s: code=%d body=%s", path, rec.Code, rec.Body)
		}
	}
	// Grant files.write: both open up.
	rec = do(t, h, http.MethodGet, "/api/servers/"+srv.ID+"/subusers", "", owner)
	var subs struct {
		Subusers []struct {
			UserID int64 `json:"user_id"`
		} `json:"subusers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &subs); err != nil || len(subs.Subusers) != 1 {
		t.Fatalf("list subusers: %v body=%s", err, rec.Body)
	}
	rec = do(t, h, http.MethodPatch,
		fmt.Sprintf("/api/servers/%s/subusers/%d", srv.ID, subs.Subusers[0].UserID),
		`{"permissions":["files.read","files.write"]}`, owner)
	if rec.Code != http.StatusOK {
		t.Fatalf("grant files.write: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, base+"/compress", `{"path":"lain.txt"}`, sub); rec.Code != http.StatusCreated {
		t.Fatalf("subuser files.write compress: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, base+"/extract", `{"path":"lain.txt.zip"}`, sub); rec.Code != http.StatusOK {
		t.Fatalf("subuser files.write extract: code=%d body=%s", rec.Code, rec.Body)
	}
}

func TestFileBulkCompressDelete(t *testing.T) {
	h, _, owner, sub, _, srv, _ := stage7Setup(t)
	base := "/api/servers/" + srv.ID + "/files"
	workdir := srv.Workdir
	for name, body := range map[string]string{
		"a.txt": "a\n", "b.txt": "b\n", "app/index.js": "x\n", "lain/c.txt": "c\n",
	} {
		full := filepath.Join(workdir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Compress many: one archive.zip holding file + folder.
	rec := do(t, h, http.MethodPost, base+"/compress", `{"paths":["a.txt","app"]}`, owner)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"path":"archive.zip"`) {
		t.Fatalf("compress many: code=%d body=%s", rec.Code, rec.Body)
	}
	zr, err := zip.OpenReader(filepath.Join(workdir, "archive.zip"))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	zr.Close()
	if !names["a.txt"] || !names["app/"] || !names["app/index.js"] {
		t.Fatalf("archive.zip contents: %v", names)
	}
	// Again: auto-rename, never overwrite.
	rec = do(t, h, http.MethodPost, base+"/compress", `{"paths":["a.txt","b.txt"]}`, owner)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"path":"archive (1).zip"`) {
		t.Fatalf("compress many again: code=%d body=%s", rec.Code, rec.Body)
	}
	// Different folders and duplicates are refused.
	if rec := do(t, h, http.MethodPost, base+"/compress", `{"paths":["a.txt","lain/c.txt"]}`, owner); rec.Code != http.StatusBadRequest {
		t.Fatalf("compress many beda folder: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, base+"/compress", `{"paths":["a.txt","a.txt"]}`, owner); rec.Code != http.StatusBadRequest {
		t.Fatalf("compress many duplikat: code=%d body=%s", rec.Code, rec.Body)
	}

	// Subuser files.read: bulk compress and delete are 403.
	addSubuser(t, h, owner, srv.ID, `{"email":"sub@gorvix.local","permissions":["files.read"]}`)
	if rec := do(t, h, http.MethodPost, base+"/compress", `{"paths":["a.txt","b.txt"]}`, sub); rec.Code != http.StatusForbidden {
		t.Fatalf("subuser compress many: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, base+"/delete", `{"paths":["a.txt"]}`, sub); rec.Code != http.StatusForbidden {
		t.Fatalf("subuser delete many: code=%d body=%s", rec.Code, rec.Body)
	}

	// Protected log in the selection: refused, nothing deleted.
	if err := os.WriteFile(filepath.Join(workdir, ".gorvix.log"), []byte("log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if rec := do(t, h, http.MethodPost, base+"/delete", `{"paths":["a.txt",".gorvix.log"]}`, owner); rec.Code != http.StatusForbidden {
		t.Fatalf("delete many protected: code=%d body=%s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(workdir, "a.txt")); err != nil {
		t.Fatalf("a.txt ikut terhapus padahal seleksi ditolak: %v", err)
	}

	// Delete many works.
	rec = do(t, h, http.MethodPost, base+"/delete", `{"paths":["a.txt","b.txt","lain"]}`, owner)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"deleted":3`) {
		t.Fatalf("delete many: code=%d body=%s", rec.Code, rec.Body)
	}
	for _, name := range []string{"a.txt", "b.txt", "lain"} {
		if _, err := os.Lstat(filepath.Join(workdir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s masih ada setelah delete many", name)
		}
	}
}
