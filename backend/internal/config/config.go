// Package config loads runtime configuration from environment variables.
//
// VeilKeeper never hardcodes secrets (DB credentials, JWT secrets, etc). All
// configuration must come from the environment (see .env.example at the repo
// root). This file only handles non-secret defaults for local convenience.
package config

import (
	"crypto/rand"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultTrustedProxyCIDRs are the direct-peer CIDRs trusted to supply
	// CF-Connecting-IP (loopback + standard Docker bridge range). Deliberately
	// excludes 192.168.0.0/16 so arbitrary LAN hosts cannot spoof client IPs.
	DefaultTrustedProxyCIDRs = "127.0.0.0/8,::1/128,172.16.0.0/12"

	// DefaultArgon2MaxConcurrent bounds simultaneous Argon2id hash/verify
	// operations (~19 MiB each) so a burst of auth requests cannot OOM the
	// 256 MiB API container.
	DefaultArgon2MaxConcurrent = 4

	// DefaultArgon2AcquireTimeout caps how long a request waits for an
	// Argon2id concurrency slot before failing fast with HTTP 503.
	DefaultArgon2AcquireTimeout = 3 * time.Second
)

// Config holds all runtime configuration for the API server.
type Config struct {
	// HTTPPort is the TCP port the HTTP server listens on inside the
	// container (mapped to host port 18091 in docker-compose.yml).
	HTTPPort string

	// ShutdownTimeout bounds how long graceful shutdown waits for
	// in-flight requests to finish.
	ShutdownTimeout time.Duration

	DB DBConfig

	Auth AuthConfig

	// AttachmentsDir is the root directory encrypted attachment blobs are
	// written to/read from (SPEC-BASE.md Section 7). Must match the
	// docker-compose.yml bind mount target (/data/attachments).
	AttachmentsDir string

	// CORSAllowedOrigins is an explicit allowlist of browser origins allowed
	// to make cross-origin requests (e.g. the Web client dev server, and
	// eventually its Sprint 8 internal/LAN deployment origin). Deliberately
	// never a wildcard, since this is a zero-knowledge auth backend, and
	// deliberately EMPTY by default (fail closed: no browser origin allowed
	// until CORS_ALLOWED_ORIGINS is set explicitly) -- see
	// CORS_ALLOWED_ORIGINS in .env.example and httpserver/cors.go. Requests
	// with no Origin header at all (e.g. the Android app's native HTTP
	// client) are unaffected regardless of this list's contents.
	CORSAllowedOrigins []string
}

// AuthConfig holds Sprint 1 authentication settings.
type AuthConfig struct {
	// ServerPepper is a server-side secret used only to derive a
	// deterministic *fake* KDF salt for /auth/prelogin anti-enumeration
	// (see CLAUDE.md Resolved Design Decision #1). It is never used to
	// derive or store any real cryptographic key material. It must NOT be
	// logged.
	ServerPepper []byte

	// SessionTTL is how long a session token remains valid after login.
	SessionTTL time.Duration
	// SessionMaxLifetime is an optional absolute cap on a session's total
	// life, measured from created_at (SESSION_MAX_HOURS). Sliding renewal
	// never pushes expires_at past created_at + SessionMaxLifetime. 0 (the
	// default) disables the cap. Should be >= SessionTTL when set.
	SessionMaxLifetime time.Duration

	// RateLimit settings for auth endpoints (SPEC-BASE.md Section 30).
	RateLimitRequestsPerWindow int
	RateLimitWindow            time.Duration

	// TrustedProxyCIDRs is the allowlist of direct-peer CIDRs (e.g. local
	// cloudflared / Docker bridge) whose CF-Connecting-IP header is trusted
	// when keying the per-IP rate limiter.
	TrustedProxyCIDRs []*net.IPNet

	// Argon2MaxConcurrent caps the number of Argon2id hash/verify operations
	// running concurrently (ARGON2_MAX_CONCURRENT, default 4).
	Argon2MaxConcurrent int

	// Argon2AcquireTimeout caps how long a request waits for an Argon2id
	// concurrency slot before failing fast with HTTP 503
	// (ARGON2_ACQUIRE_TIMEOUT_MS, default 3000ms).
	Argon2AcquireTimeout time.Duration

	// InviteCodes gates POST /auth/register (SPEC-BASE.md Section 43:
	// "fail clearly when required configuration is missing"). Unlike
	// CORSAllowedOrigins/other list settings, an unset/empty INVITE_CODES
	// deliberately produces an EMPTY slice here, not a fallback default --
	// registration must fail closed (reject everyone) rather than silently
	// falling back to some permissive default. Existing accounts/logins are
	// entirely unaffected by this setting; it only gates new registrations.
	InviteCodes []string
}

// DBConfig holds MySQL connection settings.
type DBConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	Name     string

	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

// Load reads configuration from environment variables, applying sane
// defaults for local development. It does not fail on missing DB
// credentials at load time -- connectivity is verified separately by
// /ready, per SPEC-BASE.md Section 53/54.
//
// logger is used only to warn about non-fatal misconfiguration (e.g. a
// missing SERVER_PEPPER). It may be nil, in which case warnings are
// silently skipped (used by tests).
func Load(logger *slog.Logger) (Config, error) {
	pepper := loadPepper(logger)

	trustedCIDRs, err := parseTrustedProxyCIDRs(os.Getenv("TRUSTED_PROXY_CIDRS"))
	if err != nil {
		return Config{}, err
	}

	argon2MaxConcurrent, err := parsePositiveIntEnv("ARGON2_MAX_CONCURRENT", DefaultArgon2MaxConcurrent)
	if err != nil {
		return Config{}, err
	}

	argon2AcquireTimeoutMs, err := parsePositiveIntEnv("ARGON2_ACQUIRE_TIMEOUT_MS", int(DefaultArgon2AcquireTimeout/time.Millisecond))
	if err != nil {
		return Config{}, err
	}

	return Config{
		HTTPPort:        getEnv("HTTP_PORT", "8080"),
		ShutdownTimeout: 10 * time.Second,
		DB: DBConfig{
			Host:            getEnv("DB_HOST", "mysql"),
			Port:            getEnv("DB_PORT", "3306"),
			User:            getEnv("DB_USER", "veilkeeper"),
			Password:        getEnv("DB_PASSWORD", ""),
			Name:            getEnv("DB_NAME", "veilkeeper"),
			MaxOpenConns:    10,
			MaxIdleConns:    5,
			ConnMaxLifetime: 5 * time.Minute,
		},
		Auth: AuthConfig{
			ServerPepper:               pepper,
			SessionTTL:                 getEnvDuration("SESSION_TTL_HOURS", 720) * time.Hour,
			SessionMaxLifetime:         getEnvDuration("SESSION_MAX_HOURS", 0) * time.Hour,
			RateLimitRequestsPerWindow: getEnvInt("AUTH_RATE_LIMIT_REQUESTS", 20),
			RateLimitWindow:            time.Minute,
			TrustedProxyCIDRs:          trustedCIDRs,
			Argon2MaxConcurrent:        argon2MaxConcurrent,
			Argon2AcquireTimeout:       time.Duration(argon2AcquireTimeoutMs) * time.Millisecond,
			InviteCodes:                parseCommaListStrict(os.Getenv("INVITE_CODES")),
		},
		AttachmentsDir:     getEnv("ATTACHMENTS_DIR", "/data/attachments"),
		CORSAllowedOrigins: parseCommaListStrict(os.Getenv("CORS_ALLOWED_ORIGINS")),
	}, nil
}

// loadPepper reads SERVER_PEPPER (expected: base64 or any opaque string, at
// least 16 bytes) from the environment. If unset, it generates a random
// ephemeral pepper for this process only and logs a warning -- acceptable
// for a single-instance homelab dev deployment (see CLAUDE.md), but
// production deployments should set SERVER_PEPPER explicitly so the
// anti-enumeration fake-salt behavior stays stable across restarts. Never
// logs the pepper value itself.
func loadPepper(logger *slog.Logger) []byte {
	if v := os.Getenv("SERVER_PEPPER"); v != "" {
		return []byte(v)
	}

	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		// crypto/rand failing is fatal-grade, but Load() has no error
		// return; panic here is acceptable since this only happens on a
		// broken OS entropy source.
		panic("config: failed to generate ephemeral SERVER_PEPPER: " + err.Error())
	}
	if logger != nil {
		logger.Warn("SERVER_PEPPER not set; using an ephemeral random pepper for this process (set SERVER_PEPPER explicitly in production)")
	}
	return buf
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func getEnvDuration(key string, fallbackHours int) time.Duration {
	return time.Duration(getEnvInt(key, fallbackHours))
}

// DSN builds a go-sql-driver/mysql compatible DSN. Never log the return
// value -- it contains the DB password.
func (c DBConfig) DSN() string {
	return fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true&multiStatements=false",
		c.User, c.Password, c.Host, c.Port, c.Name)
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// getEnvList reads a comma-separated env var into a trimmed, non-empty
// string slice. Falls back if the var is unset; an explicitly-set-but-empty
// value ("") also falls back rather than producing an allow-nothing list,
// since that's almost certainly not what an operator intended.
func getEnvList(key string, fallback []string) []string {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}

	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return fallback
	}
	return out
}

// parseCommaListStrict is like getEnvList but with no fallback: an
// unset/empty value returns an empty (nil) slice rather than substituting a
// default. Used for INVITE_CODES (nothing configured means registration is
// closed) and CORS_ALLOWED_ORIGINS (nothing configured means no browser
// origin is allowed) -- both must fail closed, never fall back to some
// permissive default list.
func parseCommaListStrict(v string) []string {
	if v == "" {
		return nil
	}

	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseTrustedProxyCIDRs(raw string) ([]*net.IPNet, error) {
	if strings.TrimSpace(raw) == "" {
		raw = DefaultTrustedProxyCIDRs
	}

	parts := strings.Split(raw, ",")
	cidrs := make([]*net.IPNet, 0, len(parts))
	for _, p := range parts {
		entry := strings.TrimSpace(p)
		if entry == "" {
			return nil, fmt.Errorf("config: invalid TRUSTED_PROXY_CIDRS: empty CIDR entry in %q", raw)
		}
		_, ipNet, err := net.ParseCIDR(entry)
		if err != nil {
			return nil, fmt.Errorf("config: invalid TRUSTED_PROXY_CIDRS entry %q: %w", entry, err)
		}
		cidrs = append(cidrs, ipNet)
	}
	return cidrs, nil
}

func parsePositiveIntEnv(key string, fallback int) (int, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("config: %s must be a positive integer, got %q", key, v)
	}
	return n, nil
}
