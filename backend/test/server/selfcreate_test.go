package server_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestUserCreatesOwnServerWithinQuota(t *testing.T) {
	h := newTestServer(t)
	admin := loginCookie(t, h)
	user := createUserViaAPI(t, h, admin,
		`{"email":"sendiri@gorvix.local","password":"password-1","max_servers":2,"max_memory_mb":1024,"max_cpu_percent":200}`)
	cookie := loginAs(t, h, "sendiri@gorvix.local", "password-1")

	for _, egg := range []string{"python", "nodejs"} {
		rec := do(t, h, http.MethodPost, "/api/servers",
			fmt.Sprintf(`{"name":"srv-%s","egg":%q,"memory_limit_mb":512,"cpu_limit_percent":100}`, egg, egg), cookie)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create own egg %s: code=%d body=%s", egg, rec.Code, rec.Body)
		}
		srv := decodeOwnedServer(t, rec.Body.Bytes())
		if srv.UserID != user.ID || srv.Egg != egg {
			t.Fatalf("own server egg %s: %+v", egg, srv)
		}
	}

	rec := do(t, h, http.MethodPost, "/api/servers",
		`{"name":"ketiga","egg":"nodejs","memory_limit_mb":128,"cpu_limit_percent":10}`, cookie)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "kuota server") {
		t.Fatalf("over server quota: code=%d body=%s", rec.Code, rec.Body)
	}
}

func TestUserCreateQuotaLimits(t *testing.T) {
	h := newTestServer(t)
	admin := loginCookie(t, h)
	cases := []struct {
		email string
		quota string
		body  string
		want  string
	}{
		{"ram-sendiri@gorvix.local",
			`"max_servers":5,"max_memory_mb":512,"max_cpu_percent":400`,
			`{"name":"x","egg":"nodejs","memory_limit_mb":1024,"cpu_limit_percent":100}`,
			"kuota RAM"},
		{"cpu-sendiri@gorvix.local",
			`"max_servers":5,"max_memory_mb":4096,"max_cpu_percent":100`,
			`{"name":"x","egg":"nodejs","memory_limit_mb":128,"cpu_limit_percent":200}`,
			"kuota CPU"},
		{"nol-sendiri@gorvix.local",
			`"max_servers":0,"max_memory_mb":0,"max_cpu_percent":0`,
			`{"name":"x","egg":"nodejs","memory_limit_mb":128,"cpu_limit_percent":10}`,
			"kuota server"},
	}
	for _, tc := range cases {
		createUserViaAPI(t, h, admin,
			fmt.Sprintf(`{"email":%q,"password":"password-1",%s}`, tc.email, tc.quota))
		cookie := loginAs(t, h, tc.email, "password-1")
		rec := do(t, h, http.MethodPost, "/api/servers", tc.body, cookie)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("%s: code=%d body=%s, want 403 %s", tc.email, rec.Code, rec.Body, tc.want)
		}
	}
}
