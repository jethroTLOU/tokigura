package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

const minJWTSecretLen = 32

type AuthConfig struct {
	JWTSecret       string        `env:"JWT_SECRET,required"`
	SecureCookies   bool          `env:"SECURE_COOKIES"      envDefault:"false"`
	AccessTokenTTL  time.Duration `env:"ACCESS_TOKEN_TTL"    envDefault:"15m"`
	RefreshTokenTTL time.Duration `env:"REFRESH_TOKEN_TTL"   envDefault:"720h"`
}

type SessionConfig struct {
	CleanupInterval time.Duration `env:"SESSION_CLEANUP_INTERVAL" envDefault:"24h"`
}

type ServerConfig struct {
	Host           string   `env:"SERVER_HOST"`
	Port           int      `env:"SERVER_PORT"     envDefault:"6969"`
	AllowOrigins   []string `env:"ALLOW_ORIGINS"   envDefault:"http://localhost:5173,http://127.0.0.1:5173"`
	TrustedProxies []string `env:"TRUSTED_PROXIES"`
}

func (s ServerConfig) Addr() string {
	return net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
}

type Config struct {
	Auth     AuthConfig
	Session  SessionConfig
	Server   ServerConfig
	Database string `env:"DATABASE_URL,required"`
	Debug    bool   `env:"DEBUG"                 envDefault:"false"`
	LogsDir  string `env:"LOGS_DIR"`
}

func Load() (*Config, error) {
	if err := loadDotEnv(); err != nil {
		return nil, err
	}

	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return nil, fmt.Errorf("parse env config: %w", err)
	}

	cfg.Database = strings.TrimSpace(cfg.Database)
	cfg.LogsDir = strings.TrimSpace(cfg.LogsDir)
	cfg.Server.Host = strings.TrimSpace(cfg.Server.Host)
	cfg.Server.AllowOrigins = trimNonEmpty(cfg.Server.AllowOrigins)
	cfg.Server.TrustedProxies = trimNonEmpty(cfg.Server.TrustedProxies)

	if cfg.LogsDir != "" {
		if err := os.MkdirAll(cfg.LogsDir, 0o750); err != nil {
			return nil, fmt.Errorf("create logs dir: %w", err)
		}
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	return &cfg, nil
}

func (c *Config) Validate() error {
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return fmt.Errorf("SERVER_PORT must be between 1 and 65535, got %d", c.Server.Port)
	}

	if len(c.Auth.JWTSecret) < minJWTSecretLen {
		return fmt.Errorf("JWT_SECRET must be at least %d characters", minJWTSecretLen)
	}

	if c.Auth.AccessTokenTTL <= 0 {
		return fmt.Errorf("ACCESS_TOKEN_TTL must be positive, got %s", c.Auth.AccessTokenTTL)
	}

	if c.Auth.RefreshTokenTTL <= 0 {
		return fmt.Errorf("REFRESH_TOKEN_TTL must be positive, got %s", c.Auth.RefreshTokenTTL)
	}

	if c.Session.CleanupInterval <= 0 {
		return fmt.Errorf(
			"SESSION_CLEANUP_INTERVAL must be positive, got %s",
			c.Session.CleanupInterval,
		)
	}

	dsn := strings.TrimSpace(c.Database)
	if dsn == "" {
		return errors.New("DATABASE_URL must not be empty")
	}
	if !strings.HasPrefix(dsn, "postgres://") && !strings.HasPrefix(dsn, "postgresql://") {
		return errors.New(
			"DATABASE_URL must be a PostgreSQL DSN starting with postgres:// or postgresql://",
		)
	}

	for _, raw := range c.Server.TrustedProxies {
		if _, err := ParseProxyPrefix(raw); err != nil {
			return fmt.Errorf("TRUSTED_PROXIES %q: %w", raw, err)
		}
	}

	return nil
}

func ParseProxyPrefix(raw string) (netip.Prefix, error) {
	s := strings.TrimSpace(raw)
	if strings.Contains(s, "/") {
		prefix, err := netip.ParsePrefix(s)
		if err != nil {
			return netip.Prefix{}, fmt.Errorf("parse proxy prefix: %w", err)
		}

		return prefix, nil
	}

	addr, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}, fmt.Errorf("parse proxy address: %w", err)
	}

	return netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen()), nil
}

func AppName() string {
	if IsDevMode() {
		return "tokigura_dev"
	}

	return "tokigura"
}

func IsDevMode() bool {
	return os.Getenv("GO_DEV") != ""
}

func loadDotEnv() error {
	files := []string{".env"}
	if IsDevMode() {
		files = []string{".env.dev", ".env"}
	}

	for _, file := range files {
		if _, err := os.Stat(file); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}

			return fmt.Errorf("stat %s: %w", file, err)
		}

		if err := godotenv.Load(file); err != nil {
			return fmt.Errorf("load %s: %w", file, err)
		}
	}

	return nil
}

func trimNonEmpty(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			out = append(out, trimmed)
		}
	}

	return out
}
