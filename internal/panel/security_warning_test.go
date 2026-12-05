package panel

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestSecurityWarningTracksTransportAndAccessPath(t *testing.T) {
	s, _ := newTestPanel(t)
	s.config.SecureCookie = true
	s.config.AllowedHosts = []string{"vpn.example.com"}
	var err error
	s.trustedProxies, err = parseTrustedProxies([]string{"172.30.80.3"})
	if err != nil {
		t.Fatal(err)
	}
	cookie, csrf := signInTestPanel(t, s)

	const proxy = "172.30.80.3:40000"
	const banner = `id="security-warning-title"`
	const pathAction = `#access-heading"`
	const httpsAction = `#https-guide"`
	checkSettings := func(t *testing.T, target, remote string, proto []string, wantHTTP, wantPath bool) {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, target, nil)
		r.RemoteAddr = remote
		r.AddCookie(cookie)
		for _, value := range proto {
			r.Header.Add("X-Forwarded-Proto", value)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		body := w.Body.String()
		if w.Code != http.StatusOK {
			t.Fatalf("unexpected settings status %d", w.Code)
		}
		if strings.Contains(body, httpsAction) != wantHTTP || strings.Contains(body, pathAction) != wantPath {
			t.Fatalf("warning actions differ from expected HTTP=%t, missing path=%t", wantHTTP, wantPath)
		}
		wantBanners := 0
		if wantHTTP || wantPath {
			wantBanners = 1
		}
		if got := strings.Count(body, banner); got != wantBanners {
			t.Fatalf("got %d warning banners, want %d", got, wantBanners)
		}
	}

	checkSettings(t, "http://localhost/settings", "127.0.0.1:40000", nil, true, true)
	checkSettings(t, "http://vpn.example.com:8443/settings", proxy, []string{"https"}, false, true)
	const accessPath = "Private_Admin_2026"
	values := url.Values{"access_path": {accessPath}, "csrf": {csrf}}
	got := request(s, http.MethodPost, "/settings/access-path", values, cookie)
	if got.Code != http.StatusSeeOther {
		t.Fatalf("saving access path returned %d", got.Code)
	}

	for _, tc := range []struct {
		name, scheme, remote string
		proto                []string
		wantHTTP             bool
	}{
		{"direct HTTP", "http", "203.0.113.10:40000", nil, true},
		{"direct TLS", "https", "203.0.113.10:40000", nil, false},
		{"HTTPS from trusted nginx", "http", proxy, []string{"https"}, false},
		{"HTTP from trusted proxy", "http", proxy, []string{"http"}, true},
		{"missing forwarded protocol", "http", proxy, nil, true},
		{"ambiguous forwarded protocol", "http", proxy, []string{"https", "https"}, true},
		{"forwarded protocol list", "http", proxy, []string{"https, http"}, true},
		{"forwarded protocol from untrusted peer", "http", "172.30.80.4:40000", []string{"https"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkSettings(t, tc.scheme+"://vpn.example.com:8443/"+accessPath+"/settings", tc.remote, tc.proto, tc.wantHTTP, false)
		})
	}
}

func TestSecurityWarningOnAuthenticatedPages(t *testing.T) {
	s, _ := newTestPanel(t)
	cookie, csrf := signInTestPanel(t, s)
	if err := s.settings.setLanguage("ru"); err != nil {
		t.Fatal(err)
	}
	const prefix = "/Private_Admin_2026"
	got := request(s, http.MethodPost, "/settings/access-path", url.Values{"access_path": {prefix}, "csrf": {csrf}}, cookie)
	if got.Code != http.StatusSeeOther {
		t.Fatalf("saving access path returned %d", got.Code)
	}
	for _, route := range []string{"/", "/users", "/logs", "/settings", "/users/export?username=alice"} {
		got := request(s, http.MethodGet, prefix+route, nil, cookie)
		body := got.Body.String()
		if got.Code != http.StatusOK || !strings.Contains(body, "Недостаточный уровень защиты") ||
			!strings.Contains(body, `href="`+prefix+`/settings#https-guide"`) || !strings.Contains(body, "SSH шифрует трафик внутри туннеля") {
			t.Errorf("missing localized HTTP warning or help link on %s (status %d)", route, got.Code)
		}
	}
	login := request(s, http.MethodGet, prefix+"/login", nil)
	if login.Code != http.StatusOK || strings.Contains(login.Body.String(), `id="security-warning-title"`) {
		t.Fatalf("unexpected security warning on login page (status %d)", login.Code)
	}
}
