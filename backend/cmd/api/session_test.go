package main

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"factiq/internal/config"
)

const adminLogin = `{"username":"admin","password":"password"}`

// sessionCookie returns the one cookie that rec sets, failing without it.
func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	cookies := rec.Result().Cookies()
	if rec.Code >= 300 || len(cookies) != 1 {
		t.Fatalf("expected a session cookie: %d %v %s", rec.Code, cookies, rec.Body)
	}
	return cookies[0]
}

func TestNewHandler_SessionCookie(t *testing.T) {
	cases := []struct {
		env, name string
		secure    bool
	}{
		{"development", "factiq_session", false},
		{"production", "__Host-factiq_session", true},
	}
	for _, tc := range cases {
		cfg := config.Config{
			Env: tc.env, AllowDemoData: true,
			JWTSecret: strings.Repeat("s", 32), TokenTTL: time.Hour,
		}
		handler, err := newHandler(cfg, slog.New(slog.DiscardHandler))
		if err != nil {
			t.Fatal(err)
		}
		do := func(method, target, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
			req := httptest.NewRequest(method, target, strings.NewReader(body))
			for _, cookie := range cookies {
				req.AddCookie(cookie)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			return rec
		}

		login := do(http.MethodPost, "/api/v1/auth/login", adminLogin)
		cookie := sessionCookie(t, login)
		if cookie.Name != tc.name || cookie.Secure != tc.secure || !cookie.HttpOnly ||
			cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" ||
			cookie.Domain != "" || cookie.MaxAge != 3600 {
			t.Errorf("%s: unexpected cookie %s", tc.env, cookie)
		}
		if strings.Contains(login.Body.String(), cookie.Value) || strings.Contains(login.Body.String(), "token") {
			t.Errorf("%s: login body must not carry the token: %s", tc.env, login.Body)
		}
		if got := do(http.MethodGet, "/api/v1/auth/me", "", cookie); got.Code != http.StatusOK {
			t.Errorf("%s: me with cookie: %d", tc.env, got.Code)
		}
		forged := &http.Cookie{Name: cookie.Name, Value: "forged"}
		for name, got := range map[string]*httptest.ResponseRecorder{
			"no cookie":     do(http.MethodGet, "/api/v1/auth/me", ""),
			"forged cookie": do(http.MethodGet, "/api/v1/auth/me", "", forged),
		} {
			if got.Code != http.StatusUnauthorized {
				t.Errorf("%s: %s: status %d, want 401", tc.env, name, got.Code)
			}
		}

		logout := do(http.MethodPost, "/api/v1/auth/logout", "")
		cleared := sessionCookie(t, logout)
		if cleared.Name != tc.name || cleared.Value != "" || cleared.MaxAge >= 0 ||
			cleared.Path != "/" || cleared.Secure != tc.secure {
			t.Errorf("%s: logout must expire the cookie, got %s", tc.env, cleared)
		}
	}
}

func TestNewHandler_CrossOriginProtection(t *testing.T) {
	cfg := config.Config{
		JWTSecret: strings.Repeat("s", 32), TokenTTL: time.Hour,
		AllowedOrigins: []string{"https://oee.example.com"},
	}
	handler, err := newHandler(cfg, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, origin, fetchSite string
		want                    int
	}{
		{"non-browser client", "", "", http.StatusOK},
		{"same origin", "http://app.internal", "same-origin", http.StatusOK},
		{"listed origin", "https://oee.example.com", "cross-site", http.StatusOK},
		{"other site", "https://evil.example", "cross-site", http.StatusForbidden},
		{"sibling subdomain", "https://evil.example.com", "same-site", http.StatusForbidden},
		{"old browser, other origin", "https://evil.example", "", http.StatusForbidden},
	}
	for _, tc := range cases {
		for _, path := range []string{"/api/v1/auth/login", "/api/v1/auth/logout"} {
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(adminLogin))
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if tc.fetchSite != "" {
				req.Header.Set("Sec-Fetch-Site", tc.fetchSite)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			want := tc.want
			if want == http.StatusOK && path == "/api/v1/auth/logout" {
				want = http.StatusNoContent
			}
			if rec.Code != want {
				t.Errorf("%s %s: status %d, want %d", tc.name, path, rec.Code, want)
			}
			if tc.want == http.StatusForbidden && len(rec.Result().Cookies()) != 0 {
				t.Errorf("%s %s: a rejected request must not touch cookies", tc.name, path)
			}
			if rec.Header().Get("Access-Control-Allow-Credentials") != "" {
				t.Errorf("%s %s: CORS credentials must stay off", tc.name, path)
			}
		}
	}

	cfg.AllowedOrigins = []string{"https://oee.example.com/"}
	if _, err := newHandler(cfg, slog.New(slog.DiscardHandler)); err == nil {
		t.Error("an origin with a path must stop startup")
	}
}
