package server_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileMoveMany(t *testing.T) {
	h, _, owner, sub, _, srv, _ := stage7Setup(t)
	base := "/api/servers/" + srv.ID + "/files"
	workdir := srv.Workdir
	write := func(name, body string) {
		t.Helper()
		full := filepath.Join(workdir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	exists := func(name string) bool {
		_, err := os.Lstat(filepath.Join(workdir, filepath.FromSlash(name)))
		return err == nil
	}

	write("project/a.txt", "a\n")
	write("project/sub/b.txt", "b\n")
	write("project/folder/c.txt", "c\n")
	rec := do(t, h, http.MethodPost, base+"/move",
		`{"paths":["project/a.txt","project/sub","project/folder"],"directory":"project","destination":"../"}`, owner)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"moved":3`) ||
		!strings.Contains(rec.Body.String(), `"destination":""`) {
		t.Fatalf("move contents to root: code=%d body=%s", rec.Code, rec.Body)
	}
	for _, name := range []string{"a.txt", "sub/b.txt", "folder/c.txt"} {
		if !exists(name) {
			t.Fatalf("moved item missing at root: %s", name)
		}
	}
	for _, name := range []string{"project/a.txt", "project/sub", "project/folder"} {
		if exists(name) {
			t.Fatalf("moved item still in project: %s", name)
		}
	}

	rec = do(t, h, http.MethodPost, base+"/move",
		`{"paths":["a.txt","sub"],"directory":"","destination":"folder"}`, owner)
	if rec.Code != http.StatusOK || !exists("folder/a.txt") || !exists("folder/sub/b.txt") {
		t.Fatalf("move to subfolder: code=%d body=%s", rec.Code, rec.Body)
	}
	rec = do(t, h, http.MethodPost, base+"/move",
		`{"paths":["folder/a.txt"],"directory":"folder","destination":"/project"}`, owner)
	if rec.Code != http.StatusOK || !exists("project/a.txt") {
		t.Fatalf("move to absolute root path: code=%d body=%s", rec.Code, rec.Body)
	}

	write("deep/one/x.txt", "x\n")
	write("deep/one/y.txt", "y\n")
	rec = do(t, h, http.MethodPost, base+"/move",
		`{"paths":["deep/one/x.txt","deep/one/y.txt"],"directory":"deep/one","destination":"../../"}`, owner)
	if rec.Code != http.StatusOK || !exists("x.txt") || !exists("y.txt") {
		t.Fatalf("move two levels up: code=%d body=%s", rec.Code, rec.Body)
	}

	for _, body := range []string{
		`{"paths":["x.txt"],"directory":"","destination":"../"}`,
		`{"paths":["deep/one"],"directory":"deep","destination":"../../../"}`,
		`{"paths":["x.txt"],"directory":"","destination":"/folder/../../"}`,
	} {
		if rec := do(t, h, http.MethodPost, base+"/move", body, owner); rec.Code != http.StatusBadRequest {
			t.Fatalf("move outside workdir %s: code=%d body=%s", body, rec.Code, rec.Body)
		}
	}
	if !exists("x.txt") || !exists("deep/one") {
		t.Fatalf("outside move changed files")
	}

	write("conflict.txt", "root\n")
	write("src/conflict.txt", "src\n")
	write("src/other.txt", "other\n")
	rec = do(t, h, http.MethodPost, base+"/move",
		`{"paths":["src/other.txt","src/conflict.txt"],"directory":"src","destination":"../"}`, owner)
	if rec.Code != http.StatusConflict {
		t.Fatalf("move conflict: code=%d body=%s", rec.Code, rec.Body)
	}
	if !exists("src/other.txt") || !exists("src/conflict.txt") {
		t.Fatalf("conflict move was not atomic")
	}
	if raw, _ := os.ReadFile(filepath.Join(workdir, "conflict.txt")); string(raw) != "root\n" {
		t.Fatalf("conflict target overwritten: %q", raw)
	}

	write("one/same.txt", "one\n")
	write("two/same.txt", "two\n")
	if err := os.MkdirAll(filepath.Join(workdir, "target"), 0o755); err != nil {
		t.Fatal(err)
	}
	rec = do(t, h, http.MethodPost, base+"/move",
		`{"paths":["one/same.txt","two/same.txt"],"directory":"","destination":"target"}`, owner)
	if rec.Code != http.StatusConflict || !exists("one/same.txt") || !exists("two/same.txt") || exists("target/same.txt") {
		t.Fatalf("duplicate target basenames: code=%d body=%s", rec.Code, rec.Body)
	}

	if err := os.MkdirAll(filepath.Join(workdir, "folder", "inner"), 0o755); err != nil {
		t.Fatal(err)
	}
	rec = do(t, h, http.MethodPost, base+"/move",
		`{"paths":["folder"],"directory":"","destination":"/folder/inner"}`, owner)
	if rec.Code != http.StatusBadRequest || !exists("folder/c.txt") {
		t.Fatalf("move folder into itself: code=%d body=%s", rec.Code, rec.Body)
	}

	write("hidden/.gorvix.log", "hidden log\n")
	write(".gorvix.log", "root log\n")
	rec = do(t, h, http.MethodPost, base+"/move",
		`{"paths":["hidden/.gorvix.log"],"directory":"hidden","destination":"../"}`, owner)
	if rec.Code != http.StatusForbidden || !exists("hidden/.gorvix.log") {
		t.Fatalf("move over protected log: code=%d body=%s", rec.Code, rec.Body)
	}
	rec = do(t, h, http.MethodPost, base+"/move",
		`{"paths":[".gorvix.log"],"directory":"","destination":"hidden"}`, owner)
	if rec.Code != http.StatusForbidden || !exists(".gorvix.log") {
		t.Fatalf("move protected log: code=%d body=%s", rec.Code, rec.Body)
	}
	if raw, _ := os.ReadFile(filepath.Join(workdir, ".gorvix.log")); string(raw) != "root log\n" {
		t.Fatalf("protected log changed: %q", raw)
	}

	rec = do(t, h, http.MethodPost, base+"/move",
		`{"paths":["x.txt"],"directory":"","destination":"tidak-ada"}`, owner)
	if rec.Code != http.StatusNotFound || !exists("x.txt") {
		t.Fatalf("move missing destination: code=%d body=%s", rec.Code, rec.Body)
	}
	rec = do(t, h, http.MethodPost, base+"/move",
		`{"paths":["x.txt"],"directory":"","destination":"y.txt"}`, owner)
	if rec.Code != http.StatusBadRequest || !exists("x.txt") {
		t.Fatalf("move destination file: code=%d body=%s", rec.Code, rec.Body)
	}

	addSubuser(t, h, owner, srv.ID, `{"email":"sub@gorvix.local","permissions":["files.read"]}`)
	rec = do(t, h, http.MethodPost, base+"/move",
		`{"paths":["x.txt"],"directory":"","destination":"target"}`, sub)
	if rec.Code != http.StatusForbidden || !exists("x.txt") || exists("target/x.txt") {
		t.Fatalf("subuser files.read move: code=%d body=%s", rec.Code, rec.Body)
	}
}
