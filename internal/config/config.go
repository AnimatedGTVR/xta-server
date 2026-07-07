package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	ListenAddr  string
	DBPath      string
	JWTSecret   []byte
	AdminToken  string
	TokenTTL    time.Duration
	RefreshTTL  time.Duration
	LogRequests bool
}

func Load() (*Config, error) {
	cfg := &Config{
		ListenAddr:  envOr("XTA_LISTEN", ":8743"),
		DBPath:      envOr("XTA_DB_PATH", "/var/lib/xta-server/xta.db"),
		TokenTTL:    envDuration("XTA_TOKEN_TTL", 8*time.Hour),
		RefreshTTL:  envDuration("XTA_REFRESH_TTL", 30*24*time.Hour),
		LogRequests: envBool("XTA_LOG_REQUESTS", true),
	}

	if raw := os.Getenv("XTA_JWT_SECRET"); raw != "" {
		cfg.JWTSecret = []byte(raw)
	} else {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return nil, fmt.Errorf("generating ephemeral JWT secret: %w", err)
		}
		cfg.JWTSecret = b
		fmt.Fprintln(os.Stderr, "[xta-server] WARNING: XTA_JWT_SECRET not set — using ephemeral secret; existing sessions will be invalidated on restart")
	}

	if raw := os.Getenv("XTA_ADMIN_TOKEN"); raw != "" {
		cfg.AdminToken = raw
	} else {
		b := make([]byte, 24)
		rand.Read(b) //nolint:errcheck
		cfg.AdminToken = hex.EncodeToString(b)
		fmt.Fprintf(os.Stderr, "[xta-server] WARNING: XTA_ADMIN_TOKEN not set — generated ephemeral token: %s\n", cfg.AdminToken)
		fmt.Fprintln(os.Stderr, "[xta-server] Set XTA_ADMIN_TOKEN in your environment to keep this stable.")
	}

	return cfg, nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envDuration(key string, def time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}

func envBool(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}
