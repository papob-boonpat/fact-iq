// Package config loads and validates runtime settings from the environment.
package config

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	envDevelopment = "development"
	envProduction  = "production"

	// devJWTSecret is only accepted outside production.
	devJWTSecret    = "factiq-dev-secret-2026-change-in-prod"
	minSecretLength = 32
)

type Config struct {
	Env            string
	Port           string
	JWTSecret      string
	TokenTTL       time.Duration
	AllowedOrigins []string
	// AllowDemoData lets production start on the built-in demo data store.
	AllowDemoData bool
	// TrustedProxies are the reverse proxies whose X-Forwarded-For is believed.
	TrustedProxies []netip.Prefix
	// DataStore selects where dashboard data comes from: DataStoreMemory (demo
	// data, the default) or DataStorePostgres (DatabaseURL). Accounts are always
	// the built-in ones for now.
	DataStore   string
	DatabaseURL string
}

const (
	DataStoreMemory   = "memory"
	DataStorePostgres = "postgres"
)

// IsProduction reports whether APP_ENV is "production".
func (c Config) IsProduction() bool { return c.Env == envProduction }

// Load reads the environment and fails fast on unsafe or malformed settings.
//
//	APP_ENV          "development" (default) or "production" (HTTPS-only cookie)
//	PORT             listen port (default 8080)
//	JWT_SECRET       required in production, at least 32 characters
//	TOKEN_TTL        token and session cookie lifetime (default 24h)
//	CORS_ORIGIN      comma-separated exact origins; required in production
//	ALLOW_DEMO_DATA  "true" lets production run on demo data and accounts
//	TRUSTED_PROXIES  comma-separated proxy addresses or CIDRs (default none)
//	DATA_STORE       "memory" (default, demo data) or "postgres" (needs DATABASE_URL)
func Load() (Config, error) {
	cfg := Config{
		Env:       getenv("APP_ENV", envDevelopment),
		Port:      getenv("PORT", "8080"),
		JWTSecret: os.Getenv("JWT_SECRET"),
	}

	var errs []error

	// A typo such as "prod" must not silently select the development defaults.
	if cfg.Env != envDevelopment && cfg.Env != envProduction {
		errs = append(errs, fmt.Errorf("APP_ENV %q must be %q or %q", cfg.Env, envDevelopment, envProduction))
	}

	allowDemo, err := strconv.ParseBool(getenv("ALLOW_DEMO_DATA", "false"))
	if err != nil {
		errs = append(errs, errors.New("ALLOW_DEMO_DATA must be true or false"))
	}
	cfg.AllowDemoData = allowDemo

	if port, err := strconv.Atoi(cfg.Port); err != nil || port < 1 || port > 65535 {
		errs = append(errs, fmt.Errorf("PORT %q is not a valid port", cfg.Port))
	}

	ttl, err := time.ParseDuration(getenv("TOKEN_TTL", "24h"))
	if err != nil || ttl <= 0 {
		errs = append(errs, errors.New("TOKEN_TTL must be a positive duration such as 24h"))
	}
	cfg.TokenTTL = ttl

	cfg.DataStore = getenv("DATA_STORE", DataStoreMemory)
	cfg.DatabaseURL = os.Getenv("DATABASE_URL")
	switch cfg.DataStore {
	case DataStoreMemory:
	case DataStorePostgres:
		if cfg.DatabaseURL == "" {
			errs = append(errs, errors.New("DATABASE_URL is required when DATA_STORE=postgres"))
		}
	default:
		errs = append(errs, fmt.Errorf("DATA_STORE %q must be %q or %q", cfg.DataStore, DataStoreMemory, DataStorePostgres))
	}

	cfg.AllowedOrigins = splitList(os.Getenv("CORS_ORIGIN"))

	for _, item := range splitList(os.Getenv("TRUSTED_PROXIES")) {
		prefix, err := parseProxy(item)
		if err != nil {
			errs = append(errs, fmt.Errorf("TRUSTED_PROXIES entry %q: %w", item, err))
			continue
		}
		cfg.TrustedProxies = append(cfg.TrustedProxies, prefix)
	}

	if cfg.IsProduction() {
		if len(cfg.JWTSecret) < minSecretLength || cfg.JWTSecret == devJWTSecret {
			errs = append(errs, fmt.Errorf("JWT_SECRET must be set to a private value of at least %d characters in production", minSecretLength))
		}
		if len(cfg.AllowedOrigins) == 0 {
			errs = append(errs, errors.New("CORS_ORIGIN must be set in production"))
		}
	} else {
		if cfg.JWTSecret == "" {
			cfg.JWTSecret = devJWTSecret
		}
		if len(cfg.AllowedOrigins) == 0 {
			cfg.AllowedOrigins = []string{"http://localhost:5173"}
		}
		// Local dev and preview servers are always allowed outside production.
		cfg.AllowedOrigins = append(cfg.AllowedOrigins, "http://127.0.0.1:5173", "http://localhost:4173")
	}

	return cfg, errors.Join(errs...)
}

// TargetMachines lists TARGET_MACHINES (comma-separated mc_code), in order.
func TargetMachines() []string { return splitList(os.Getenv("TARGET_MACHINES")) }

// parseProxy accepts a single address or a CIDR range. It is strict because a
// range that is wider than intended lets those hosts forge their address.
func parseProxy(item string) (netip.Prefix, error) {
	var prefix netip.Prefix
	if strings.Contains(item, "/") {
		parsed, err := netip.ParsePrefix(item)
		if err != nil {
			return prefix, errors.New("not a valid CIDR range")
		}
		prefix = parsed
	} else {
		addr, err := netip.ParseAddr(item)
		if err != nil || addr.Zone() != "" {
			return prefix, errors.New("not an IP address or CIDR range")
		}
		prefix = netip.PrefixFrom(addr, addr.BitLen())
	}
	switch {
	case prefix.Addr().Is4In6():
		return prefix, errors.New("write IPv4 addresses in IPv4 form")
	case prefix.Bits() == 0:
		return prefix, errors.New("trusting every address is not allowed")
	case prefix != prefix.Masked():
		return prefix, fmt.Errorf("has host bits set; use %s or a single address", prefix.Masked())
	}
	return prefix, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func splitList(s string) []string {
	var out []string
	for item := range strings.SplitSeq(s, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}
