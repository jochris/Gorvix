package server_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestPatchServerSettings(t *testing.T) {
	h, admin, owner, sub, stranger, srv, _ := stage7Setup(t)
	base := "/api/servers/" + srv.ID
	addSubuser(t, h, owner, srv.ID,
		`{"email":"sub@gorvix.local","permissions":["console.view"]}`)

	body := `{"name":"bot-baru","startup_command":"npm run start","memory_limit_mb":512,"cpu_limit_percent":100}`
	if rec := do(t, h, http.MethodPatch, base, body, sub); rec.Code != http.StatusForbidden {
		t.Fatalf("subuser patch settings: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPatch, base, body, stranger); rec.Code != http.StatusNotFound {
		t.Fatalf("stranger patch settings: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPatch, base, `{"name":"  "}`, owner); rec.Code != http.StatusBadRequest {
		t.Fatalf("patch empty name: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPatch, base, `{"startup_command":""}`, owner); rec.Code != http.StatusBadRequest {
		t.Fatalf("patch empty startup: code=%d body=%s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPatch, base, `{"memory_limit_mb":999999}`, owner); rec.Code != http.StatusForbidden ||
		!strings.Contains(rec.Body.String(), "kuota RAM") {
		t.Fatalf("patch over quota: code=%d body=%s", rec.Code, rec.Body)
	}

	rec := do(t, h, http.MethodPatch, base, body, owner)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner patch settings: code=%d body=%s", rec.Code, rec.Body)
	}
	updated := decodeOwnedServer(t, rec.Body.Bytes())
	if updated.Name != "bot-baru" || updated.MemoryLimitMB != 512 || updated.CPULimitPercent != 100 {
		t.Fatalf("updated settings: %+v", updated)
	}
	if got := decodeAccessServer(t, rec.Body.Bytes()); got.Startup != "npm run start" {
		t.Fatalf("updated startup: %+v", got)
	}

	rec = do(t, h, http.MethodPatch, base, `{"startup_command":"node index.js"}`, admin)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin patch startup: code=%d body=%s", rec.Code, rec.Body)
	}
	if got := decodeAccessServer(t, rec.Body.Bytes()); got.Startup != "node index.js" {
		t.Fatalf("admin updated startup: %+v", got)
	}
	if got := decodeOwnedServer(t, rec.Body.Bytes()); got.Name != "bot-baru" || got.MemoryLimitMB != 512 {
		t.Fatalf("partial patch clobbered fields: %+v", got)
	}
}
