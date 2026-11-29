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
	"strconv"
	"strings"
	"time"

	"github.com/adrg/xdg"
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
	TrustedProxies []string `json:"trustedProxies,omitempty"`
}

func (s ServerConfig) Addr() string {
	return fmt.Sprintf(":%d", s.Port)
}

type Config struct {
	Auth     AuthConfig   `json:"auth"`
	Server   ServerConfig `json:"server"`
	Database string       `json:"database"`
	Debug    bool         `json:"debug"`
	LogsDir  string       `json:"logsDir"`
}

func Load() (*Config, error) {
	appName := AppName()

	configDir := filepath.Join(xdg.ConfigHome, appName)
	dataDir := filepath.Join(xdg.DataHome, appName)

	configPath := filepath.Join(configDir, "config.json")
	dbPath := filepath.Join(dataDir, "database.db")
	logsDir := filepath.Join(dataDir, "logs")

	if err := os.MkdirAll(configDir, 0o750); err != nil {
		return nil, fmt.Errorf("create config dir: %w", err)
	}
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}

	cfg := defaultConfig(dbPath, logsDir)

	fileData, err := os.ReadFile(configPath) //nolint:gosec // path built from XDG config dir
	switch {
	case err == nil:
		if unmarshalErr := json.Unmarshal(fileData, cfg); unmarshalErr != nil {
			return nil, fmt.Errorf("parse config file %s: %w", configPath, unmarshalErr)
		}
	case errors.Is(err, os.ErrNotExist):
		if saveErr := saveConfig(configPath, cfg); saveErr != nil {
			return nil, saveErr
		}
	default:
		return nil, fmt.Errorf("read config file %s: %w", configPath, err)
	}

	if err := applyEnvOverrides(cfg); err != nil {
		return nil, err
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
		return fmt.Errorf("auth.accessTokenDuration must be positive, got %d", c.Auth.AccessTokenDuration)
	}
	if c.Auth.RefreshTokenDuration <= 0 {
		return fmt.Errorf("auth.refreshTokenDuration must be positive, got %d", c.Auth.RefreshTokenDuration)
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

func defaultConfig(dbPath, logsDir string) *Config {
	return &Config{
		Database: defaultDSN(dbPath),
		Debug:    false,
		LogsDir:  logsDir,
		Server: ServerConfig{
			Port:         defaultPort,
			AllowOrigins: append([]string(nil), defaultAllowOrigins...),
		},
		Auth: AuthConfig{
			JWTSecret:            generateSecret(),
			SecureCookies:        false,
			AccessTokenDuration:  defaultAccessTokenDuration,
			RefreshTokenDuration: defaultRefreshTokenDuration,
		},
	}
}

func defaultDSN(dbPath string) string {
	return fmt.Sprintf(
		"file:%s?_foreign_keys=on&_journal_mode=WAL&_busy_timeout=5000&_synchronous=NORMAL&_txlock=immediate&_dqs=false",
		filepath.ToSlash(dbPath),
	)
}

func saveConfig(configPath string, cfg *Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal default config: %w", err)
	}
	if err := os.WriteFile(configPath, data, 0o600); err != nil {
		return fmt.Errorf("write config file %s: %w", configPath, err)
	}
	return nil
}

func applyEnvOverrides(cfg *Config) error {
	if v, ok := os.LookupEnv("TOKIGURA_PORT"); ok && v != "" {
		port, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("parse TOKIGURA_PORT: %w", err)
		}
		cfg.Server.Port = port
	}
	if v, ok := os.LookupEnv("TOKIGURA_ALLOW_ORIGINS"); ok {
		cfg.Server.AllowOrigins = splitCSV(v)
	}
	if v, ok := os.LookupEnv("TOKIGURA_TRUSTED_PROXIES"); ok {
		cfg.Server.TrustedProxies = splitCSV(v)
	}
	if v, ok := os.LookupEnv("TOKIGURA_DATABASE"); ok && v != "" {
		cfg.Database = v
	}
	if v, ok := os.LookupEnv("TOKIGURA_LOGS_DIR"); ok && v != "" {
		cfg.LogsDir = v
	}
	if v, ok := os.LookupEnv("TOKIGURA_JWT_SECRET"); ok && v != "" {
		cfg.Auth.JWTSecret = v
	}
	if v, ok := os.LookupEnv("TOKIGURA_SECURE_COOKIES"); ok && v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("parse TOKIGURA_SECURE_COOKIES: %w", err)
		}
		cfg.Auth.SecureCookies = b
	}
	if v, ok := os.LookupEnv("TOKIGURA_DEBUG"); ok && v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("parse TOKIGURA_DEBUG: %w", err)
		}
		cfg.Debug = b
	}
	if v, ok := os.LookupEnv("TOKIGURA_ACCESS_TOKEN_MINUTES"); ok && v != "" {
		mins, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("parse TOKIGURA_ACCESS_TOKEN_MINUTES: %w", err)
		}
		cfg.Auth.AccessTokenDuration = mins
	}
	if v, ok := os.LookupEnv("TOKIGURA_REFRESH_TOKEN_DAYS"); ok && v != "" {
		days, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("parse TOKIGURA_REFRESH_TOKEN_DAYS: %w", err)
		}
		cfg.Auth.RefreshTokenDuration = days
	}

	return nil
}

func splitCSV(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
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
