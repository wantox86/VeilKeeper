package httpserver

import (
	"net/http"
	"strings"
)

// securityHeadersMiddleware adds defensive response headers to every API
// response (success or error). Applied as the outermost middleware in
// NewMuxWithContext so wrapped handlers, CORS preflight, rate limiter and auth
// error responses all carry the headers.
//
// Deliberately no Strict-Transport-Security: TLS is terminated by Cloudflare
// in front of the API, so HSTS is managed there, not by this server.
func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		if isAuthEndpoint(r.URL.Path) {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// isAuthEndpoint reports whether path is under /api/v1/auth (prelogin,
// register, login, logout). Auth responses must never be cached by browsers
// or intermediaries, hence Cache-Control: no-store.
func isAuthEndpoint(path string) bool {
	return path == "/api/v1/auth" || strings.HasPrefix(path, "/api/v1/auth/")
}
