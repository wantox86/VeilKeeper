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
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		if isAPIEndpoint(r.URL.Path) {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// isAPIEndpoint reports whether path is under /api/v1. API responses carry
// session tokens, wrapped keys and vault ciphertext/metadata, so none of them
// (errors and preflights included) may be cached by browsers or
// intermediaries, hence Cache-Control: no-store.
func isAPIEndpoint(path string) bool {
	return path == "/api/v1" || strings.HasPrefix(path, "/api/v1/")
}
