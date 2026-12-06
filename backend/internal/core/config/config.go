package config

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	defaultPort                 = 6969
	defaultAccessTokenDuration  = 15
	defaultRefreshTokenDuration = 30
	secretBytes                 = 32
	minJWTSecretLen             = 32
)

var defaultAllowOrigins = []string{"http://localhost:5173", "http://127.0.0.1:5173"}

type AuthConfig struct {
	JWTSecret            string `json:"jwtSecret"`
	SecureCookies        bool   `json:"secureCookies"`
	AccessTokenDuration  int    `json:"accessTokenDuration"`  // minutes
	RefreshTokenDuration int    `json:"refreshTokenDuration"` // days
}

func (a AuthConfig) AccessTokenTTL() time.Duration {
	return time.Duration(a.AccessTokenDuration) * time.Minute
}

func (a AuthConfig) RefreshTokenTTL() time.Duration {
	return time.Duration(a.RefreshTokenDuration) * 24 * time.Hour
}

type ServerConfig struct {
	Port           int      `json:"port"`
	AllowOrigins   []string `json:"allowOrigins"`
	TrustedProxies []string `json:"trustedProxies"`
}

func (s ServerConfig) Addr() string {
	return fmt.Sprintf(":%d", s.Port)
}

type Config struct {
	Auth     AuthConfig   `json:"auth"`
	Server   ServerConfig `json:"server"`
	Database string       `json:"database"` // empty resolves to default SQLite DSN in app dir
	Debug    bool         `json:"debug"`
	LogsDir  string       `json:"logsDir"` // empty resolves to default logs dir in app dir
}

func Load() (*Config, error) {
	configRoot, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("resolve user config dir: %w", err)
	}

	appDir := filepath.Join(configRoot, AppName())
	if err := os.MkdirAll(appDir, 0o750); err != nil {
		return nil, fmt.Errorf("create app dir: %w", err)
	}

	cfg := defaultConfig()
	configPath := filepath.Join(appDir, "config.json")
	if err := loadOrCreateConfig(configPath, cfg); err != nil {
		return nil, err
	}

	if strings.TrimSpace(cfg.Database) == "" {
		cfg.Database = defaultDSN(filepath.Join(appDir, "database.db"))
	}
	if strings.TrimSpace(cfg.LogsDir) == "" {
		cfg.LogsDir = filepath.Join(appDir, "logs")
	}

	if err := os.MkdirAll(cfg.LogsDir, 0o750); err != nil {
		return nil, fmt.Errorf("create logs dir: %w", err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	return cfg, nil
}

func (c *Config) Validate() error {
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return fmt.Errorf("server.port must be between 1 and 65535, got %d", c.Server.Port)
	}
	if len(c.Auth.JWTSecret) < minJWTSecretLen {
		return fmt.Errorf("auth.jwtSecret must be at least %d characters", minJWTSecretLen)
	}
	if c.Auth.AccessTokenDuration <= 0 {
		return fmt.Errorf(
			"auth.accessTokenDuration must be positive, got %d",
			c.Auth.AccessTokenDuration,
		)
	}
	if c.Auth.RefreshTokenDuration <= 0 {
		return fmt.Errorf(
			"auth.refreshTokenDuration must be positive, got %d",
			c.Auth.RefreshTokenDuration,
		)
	}

	if strings.TrimSpace(c.Database) == "" {
		return errors.New("database must not be empty")
	}

	if strings.TrimSpace(c.LogsDir) == "" {
		return errors.New("logsDir must not be empty")
	}

	for _, raw := range c.Server.TrustedProxies {
		if _, err := ParseProxyPrefix(raw); err != nil {
			return fmt.Errorf("server.trustedProxies %q: %w", raw, err)
		}
	}

	return nil
}

func ParseProxyPrefix(raw string) (netip.Prefix, error) {
	s := strings.TrimSpace(raw)
	if strings.Contains(s, "/") {
		return netip.ParsePrefix(s)
	}

	addr, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}, err
	}

	return netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen()), nil
}

func defaultConfig() *Config {
	return &Config{
		Debug: false,
		Server: ServerConfig{
			Port:           defaultPort,
			AllowOrigins:   append([]string(nil), defaultAllowOrigins...),
			TrustedProxies: []string{},
		},
		Auth: AuthConfig{
			JWTSecret:            generateSecret(),
			SecureCookies:        false,
			AccessTokenDuration:  defaultAccessTokenDuration,
			RefreshTokenDuration: defaultRefreshTokenDuration,
		},
	}
}

func loadOrCreateConfig(configPath string, cfg *Config) error {
	data, err := os.ReadFile(configPath) //nolint:gosec // path built from config dir
	if err == nil {
		if err = json.Unmarshal(data, cfg); err != nil {
			return fmt.Errorf("parse config file %s: %w", configPath, err)
		}

		return nil
	}

	if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read config file %s: %w", configPath, err)
	}

	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal default config: %w", err)
	}
	raw = append(raw, '\n')

	if err := os.WriteFile(
		configPath,
		raw,
		0o600,
	); err != nil { //nolint:gosec // path built from config dir
		return fmt.Errorf("write config file %s: %w", configPath, err)
	}

	return nil
}

func defaultDSN(dbPath string) string {
	return fmt.Sprintf(
		"file:%s?_foreign_keys=on&_journal_mode=WAL&_busy_timeout=5000&_synchronous=NORMAL&_txlock=immediate&_dqs=false",
		filepath.ToSlash(dbPath),
	)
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

func generateSecret() string {
	b := make([]byte, secretBytes)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
