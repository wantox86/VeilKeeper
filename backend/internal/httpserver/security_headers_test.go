package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func assertSecurityHeaders(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("expected X-Content-Type-Options: nosniff, got %q", got)
	}
	if got := rec.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("expected Referrer-Policy: no-referrer, got %q", got)
	}
	if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("expected X-Frame-Options: DENY, got %q", got)
	}
	const csp = "default-src 'none'; frame-ancestors 'none'"
	if got := rec.Header().Get("Content-Security-Policy"); got != csp {
		t.Errorf("expected Content-Security-Policy: %s, got %q", csp, got)
	}
	if got := rec.Header().Get("Strict-Transport-Security"); got != "" {
		t.Errorf("Strict-Transport-Security must not be set (TLS terminated by Cloudflare), got %q", got)
	}
}

func TestSecurityHeadersMiddleware_SuccessResponse(t *testing.T) {
	h := securityHeadersMiddleware(newTestHandler())

	req := httptest.NewRequest(http.MethodGet, "/api/v1/categories", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	assertSecurityHeaders(t, rec)
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("API endpoint must get Cache-Control: no-store, got %q", got)
	}
}

func TestSecurityHeadersMiddleware_ErrorResponse(t *testing.T) {
	h := securityHeadersMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusInternalServerError, "internal_error", "Something went wrong.")
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/vault/items", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	assertSecurityHeaders(t, rec)
}

func TestSecurityHeadersMiddleware_AuthEndpointNoStoreSuccess(t *testing.T) {
	h := securityHeadersMiddleware(newTestHandler())

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	assertSecurityHeaders(t, rec)
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("expected Cache-Control: no-store on auth endpoint, got %q", got)
	}
}

func TestSecurityHeadersMiddleware_AuthEndpointNoStoreError(t *testing.T) {
	h := securityHeadersMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "invalid email or auth key")
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
	assertSecurityHeaders(t, rec)
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("expected Cache-Control: no-store on auth error response, got %q", got)
	}
}

func TestNewMux_SecurityHeadersOnSuccessAndError(t *testing.T) {
	mux := NewMux(fakePinger{}, nil, discardLogger(), testAuthConfig(), t.TempDir(), nil)

	// Success: /health.
	healthRec := httptest.NewRecorder()
	mux.ServeHTTP(healthRec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if healthRec.Code != http.StatusOK {
		t.Fatalf("health: expected 200, got %d", healthRec.Code)
	}
	assertSecurityHeaders(t, healthRec)
	if got := healthRec.Header().Get("Cache-Control"); got != "" {
		t.Errorf("health must not get Cache-Control: no-store, got %q", got)
	}

	// Error: auth login with malformed JSON -> 400.
	loginRec := httptest.NewRecorder()
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", http.NoBody)
	loginReq.Header.Set("Content-Type", "application/json")
	mux.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusBadRequest {
		t.Fatalf("login malformed: expected 400, got %d", loginRec.Code)
	}
	assertSecurityHeaders(t, loginRec)
	if got := loginRec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("auth error must get Cache-Control: no-store, got %q", got)
	}
}

// VK-3: every /api/v1/* response, success or error, preflight included, must
// carry Cache-Control: no-store; non-API routes must not.
func TestSecurityHeaders_NoStoreOnAllAPIRoutes(t *testing.T) {
	deps, fs := testDeps()
	const origin = "https://app.example.com"
	mux := NewMux(fakePinger{}, fs, discardLogger(), deps.cfg, t.TempDir(), []string{origin})

	cases := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/vault/items"},
		{http.MethodGet, "/api/v1/vault/items/1"},
		{http.MethodPost, "/api/v1/vault/items"},
		{http.MethodGet, "/api/v1/categories"},
		{http.MethodGet, "/api/v1/devices"},
		{http.MethodDelete, "/api/v1/devices/1"},
		{http.MethodPost, "/api/v1/vault/items/1/attachments"},
		{http.MethodGet, "/api/v1/vault/items/1/attachments/1"},
		{http.MethodPost, "/api/v1/auth/login"},
		{http.MethodGet, "/api/v1/does-not-exist"},
		{http.MethodPatch, "/api/v1/categories"},
		{http.MethodOptions, "/api/v1/vault/items"},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, c.path, http.NoBody)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s %s (status %d): Cache-Control = %q, want no-store", c.method, c.path, rec.Code, got)
		}
	}

	// Successful authenticated response.
	token := loginAndGetToken(t, deps, "nostore@example.com")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/vault/items", http.NoBody)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("vault list: status %d, Cache-Control %q", rec.Code, rec.Header().Get("Cache-Control"))
	}

	for _, path := range []string{"/health", "/ready", "/api/v10/x"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, http.NoBody))
		if got := rec.Header().Get("Cache-Control"); got != "" {
			t.Errorf("%s: unexpected Cache-Control %q", path, got)
		}
	}
}

// VK-3 item 2: the full header set, checked by value through the real mux on a
// success, a 401, a 404 and a CORS preflight.
func TestSecurityHeaders_ValuesByResponseKind(t *testing.T) {
	deps, fs := testDeps()
	const origin = "https://app.example.com"
	mux := NewMux(fakePinger{}, fs, discardLogger(), deps.cfg, t.TempDir(), []string{origin})
	token := loginAndGetToken(t, deps, "headers@example.com")

	cases := []struct {
		name, method, path, token string
		status                    int
	}{
		{"success", http.MethodGet, "/api/v1/vault/items", token, http.StatusOK},
		{"unauthorized", http.MethodGet, "/api/v1/vault/items", "", http.StatusUnauthorized},
		{"resource not found", http.MethodGet, "/api/v1/vault/items/999", token, http.StatusNotFound},
		{"route not found", http.MethodGet, "/api/v1/does-not-exist", "", http.StatusNotFound},
		{"preflight", http.MethodOptions, "/api/v1/vault/items", "", http.StatusNoContent},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(c.method, c.path, http.NoBody)
			req.Header.Set("Origin", origin)
			if c.token != "" {
				req.Header.Set("Authorization", "Bearer "+c.token)
			}
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != c.status {
				t.Fatalf("expected %d, got %d", c.status, rec.Code)
			}
			assertSecurityHeaders(t, rec)
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("expected Cache-Control: no-store, got %q", got)
			}
		})
	}
}
