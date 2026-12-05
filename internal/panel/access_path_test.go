package panel

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAccessPathRotationAndRestart(t *testing.T) {
	s, calls := newTestPanel(t)
	s.config.SecureCookie = true
	s.config.AllowedHosts = []string{"vpn.example.com"}
	cookie, csrf := signInTestPanel(t, s)
	if !cookie.Secure || cookie.Path != "/" || cookie.Name != "__Host-tp_session" {
		t.Fatal("HTTPS login did not issue a root-scoped Secure cookie")
	}
	if err := s.settings.setLanguage("ru"); err != nil {
		t.Fatal(err)
	}
	const saveRoute = "/settings/access-path"
	const first = "/Private_Admin_2026"
	const second = "/9edeb6d22e3a8aaf43615ad152eecd99"
	values := url.Values{"access_path": {first}}
	if got := request(s, http.MethodPost, saveRoute, values, cookie); got.Code != http.StatusForbidden {
		t.Fatalf("save without CSRF returned %d", got.Code)
	}
	values.Set("csrf", csrf)
	if got := request(s, http.MethodPost, saveRoute, values); got.Code != http.StatusSeeOther || got.Header().Get("Location") != "/login" {
		t.Fatalf("anonymous save returned %d with Location %q", got.Code, got.Header().Get("Location"))
	}
	for _, invalid := range []string{"", "/login", "/two/segments-are-invalid", "%2fpath-encoded-value", strings.Repeat("a", 65)} {
		values.Set("access_path", invalid)
		if got := request(s, http.MethodPost, saveRoute, values, cookie); got.Code != http.StatusBadRequest {
			t.Fatalf("invalid value %q returned %d", invalid, got.Code)
		}
	}
	values.Set("access_path", first)
	if got := request(s, http.MethodPost, saveRoute, values, cookie); got.Code != http.StatusSeeOther || got.Header().Get("Location") != first+"/settings?notice=access-path" {
		t.Fatalf("first save returned %d with Location %q", got.Code, got.Header().Get("Location"))
	}
	if calls.Load() != 0 || s.settings.snapshot().Language != "ru" {
		t.Fatal("saving the path contacted the endpoint or changed the language")
	}

	for _, tc := range []struct{ route, want string }{
		{"/settings", `action="` + first + saveRoute + `"`},
		{"/settings", `value="` + first + `/" data-absolute-url`},
		{"/login", `action="` + first + `/login"`},
		{"/login", `src="` + first + `/static/app.js"`},
		{"/users", `action="` + first + `/users/add"`},
		{"/users/export?username=alice", `src="` + first + `/users/qr?username=alice"`},
		{"/static/style.css", "settings-access"},
	} {
		got := request(s, http.MethodGet, first+tc.route, nil, cookie)
		if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), tc.want) {
			t.Fatalf("prefixed %s: status %d, missing %q", tc.route, got.Code, tc.want)
		}
	}
	if got := request(s, http.MethodGet, first+"/users/qr?username=alice", nil, cookie); got.Code != http.StatusOK || !bytes.HasPrefix(got.Body.Bytes(), []byte("\x89PNG")) {
		t.Fatalf("prefixed QR code returned %d", got.Code)
	}
	if got := request(s, http.MethodGet, first, nil); got.Code != http.StatusSeeOther || got.Header().Get("Location") != first+"/login" {
		t.Fatalf("prefixed root returned %d with Location %q", got.Code, got.Header().Get("Location"))
	}
	if got := request(s, http.MethodPost, first+"/settings/preferences", url.Values{"language": {"en"}, "csrf": {csrf}}, cookie); got.Code != http.StatusSeeOther || got.Header().Get("Location") != first+"/settings?notice=preferences" {
		t.Fatalf("prefixed settings save returned %d with Location %q", got.Code, got.Header().Get("Location"))
	}
	callsBeforeRotation := calls.Load()
	values.Set("access_path", strings.TrimPrefix(second, "/"))
	if got := request(s, http.MethodPost, first+saveRoute, values, cookie); got.Code != http.StatusSeeOther || got.Header().Get("Location") != second+"/settings?notice=access-path" {
		t.Fatalf("rotation returned %d with Location %q", got.Code, got.Header().Get("Location"))
	}
	if calls.Load() != callsBeforeRotation || s.settings.snapshot().Language != "en" {
		t.Fatal("rotating the path contacted the endpoint or reverted the language")
	}

	for _, target := range []string{
		"/", "/login", "/static/app.js", "/healthz", first + "/login", second + "x/login",
		second + "/../login", second + "//login", second + "%2flogin", second + "/static",
	} {
		r := httptest.NewRequest(http.MethodGet, "https://vpn.example.com:8443"+target, nil)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != http.StatusNotFound || w.Header().Get("Location") != "" || w.Header().Get("Set-Cookie") != "" || w.Body.String() != "404 page not found\n" {
			t.Errorf("%q disclosed a panel response: status %d, headers %v", target, w.Code, w.Header())
		}
	}
	if got := request(s, http.MethodGet, "/healthz", nil); got.Code != http.StatusOK || got.Body.String() != "ok\n" {
		t.Fatalf("local health check returned %d", got.Code)
	}
	audit, err := os.ReadFile(filepath.Join(s.config.StateDir, "audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(audit, []byte(`"action":"settings/access-path"`)) || bytes.Contains(audit, []byte(first[1:])) || bytes.Contains(audit, []byte(second[1:])) {
		t.Fatal("access path audit is missing or contains a path value")
	}

	restarted, err := New(s.config)
	if err != nil {
		t.Fatal(err)
	}
	if got := request(restarted, http.MethodGet, first+"/login", nil); got.Code != http.StatusNotFound {
		t.Fatalf("restart reopened the previous login URL: %d", got.Code)
	}
	newCookie, _ := signInTestPanel(t, restarted)
	if got := request(restarted, http.MethodGet, second+"/settings", nil, newCookie); got.Code != http.StatusOK {
		t.Fatalf("restart lost the new settings URL: %d", got.Code)
	}
}

func TestAccessPathSaveDoesNotPublishOnWriteFailure(t *testing.T) {
	s, calls := newTestPanel(t)
	cookie, csrf := signInTestPanel(t, s)
	if err := os.Mkdir(s.settings.path, 0700); err != nil {
		t.Fatal(err)
	}
	const next = "NewPrivatePath2026"
	got := request(s, http.MethodPost, "/settings/access-path", url.Values{"access_path": {next}, "csrf": {csrf}}, cookie)
	if got.Code != http.StatusInternalServerError || got.Header().Get("Location") != "" || calls.Load() != 0 {
		t.Fatalf("failed save returned %d with Location %q", got.Code, got.Header().Get("Location"))
	}
	if got := request(s, http.MethodGet, "/login", nil); got.Code != http.StatusOK || s.settings.snapshot().AccessPath != "" {
		t.Fatalf("failed save changed the login URL: %d", got.Code)
	}
}
