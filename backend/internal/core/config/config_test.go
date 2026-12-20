package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	testDatabaseDSN = "postgres://localhost:5432/tokigura_test?sslmode=disable"
	testJWTSecret   = "test-jwt-secret-with-at-least-32-chars"
)

var configEnvKeys = []string{
	"GO_DEV",
	"SERVER_HOST",
	"SERVER_PORT",
	"ALLOW_ORIGINS",
	"TRUSTED_PROXIES",
	"DATABASE_URL",
	"JWT_SECRET",
	"SECURE_COOKIES",
	"ACCESS_TOKEN_TTL",
	"REFRESH_TOKEN_TTL",
	"SESSION_CLEANUP_INTERVAL",
	"DEBUG",
	"LOGS_DIR",
}

func unsetEnv(t *testing.T, key string) {
	t.Helper()

	t.Setenv(key, "")
	if err := os.Unsetenv(key); err != nil {
		t.Fatalf("unset env %s: %v", key, err)
	}
}

func clearConfigEnv(t *testing.T) {
	t.Helper()

	for _, key := range configEnvKeys {
		unsetEnv(t, key)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestLoadDefaults(t *testing.T) {
	clearConfigEnv(t)
	t.Chdir(t.TempDir())

	t.Setenv("DATABASE_URL", testDatabaseDSN)
	t.Setenv("JWT_SECRET", testJWTSecret)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	if cfg.Server.Host != "" {
		t.Errorf("Server.Host = %q, want empty", cfg.Server.Host)
	}
	if cfg.Server.Port != 6969 {
		t.Errorf("Server.Port = %d, want 6969", cfg.Server.Port)
	}
	wantOrigins := []string{"http://localhost:5173", "http://127.0.0.1:5173"}
	if !slices.Equal(cfg.Server.AllowOrigins, wantOrigins) {
		t.Errorf("Server.AllowOrigins = %v, want %v", cfg.Server.AllowOrigins, wantOrigins)
	}
	if cfg.Auth.AccessTokenTTL != 15*time.Minute {
		t.Errorf("Auth.AccessTokenTTL = %s, want 15m", cfg.Auth.AccessTokenTTL)
	}
	if cfg.Auth.RefreshTokenTTL != 720*time.Hour {
		t.Errorf("Auth.RefreshTokenTTL = %s, want 720h", cfg.Auth.RefreshTokenTTL)
	}
	if cfg.Session.CleanupInterval != 24*time.Hour {
		t.Errorf("Session.CleanupInterval = %s, want 24h", cfg.Session.CleanupInterval)
	}
	if cfg.Auth.SecureCookies {
		t.Error("Auth.SecureCookies = true, want false")
	}
	if cfg.Debug {
		t.Error("Debug = true, want false")
	}
	if cfg.LogsDir != "" {
		t.Errorf("LogsDir = %q, want empty", cfg.LogsDir)
	}
	if cfg.Database != testDatabaseDSN {
		t.Errorf("Database = %q, want %q", cfg.Database, testDatabaseDSN)
	}
	if cfg.Auth.JWTSecret != testJWTSecret {
		t.Errorf("Auth.JWTSecret = %q, want %q", cfg.Auth.JWTSecret, testJWTSecret)
	}
}

func TestLoadDotEnvAndDevPrecedence(t *testing.T) {
	t.Run("loads .env when not in dev mode", func(t *testing.T) {
		clearConfigEnv(t)
		dir := t.TempDir()
		t.Chdir(dir)

		writeFile(t, filepath.Join(dir, ".env"), strings.Join([]string{
			"DATABASE_URL=" + testDatabaseDSN,
			"JWT_SECRET=" + testJWTSecret,
			"SERVER_PORT=8080",
			"DEBUG=true",
		}, "\n"))

		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() unexpected error: %v", err)
		}
		if cfg.Server.Port != 8080 {
			t.Errorf("Server.Port = %d, want 8080", cfg.Server.Port)
		}
		if !cfg.Debug {
			t.Error("Debug = false, want true")
		}
	})

	t.Run("GO_DEV prefers .env.dev with .env fallback", func(t *testing.T) {
		clearConfigEnv(t)
		dir := t.TempDir()
		t.Chdir(dir)

		writeFile(
			t,
			filepath.Join(dir, ".env.dev"),
			"DATABASE_URL=postgres://localhost:5432/from_dev?sslmode=disable\nSERVER_PORT=7001",
		)
		writeFile(t, filepath.Join(dir, ".env"), strings.Join([]string{
			"DATABASE_URL=postgres://localhost:5432/from_env?sslmode=disable",
			"JWT_SECRET=" + testJWTSecret,
			"SERVER_PORT=7002",
			"SECURE_COOKIES=true",
		}, "\n"))

		t.Setenv("GO_DEV", "1")
		// Ensure cleanup restores keys populated by godotenv.Load during this test.
		t.Setenv("SERVER_PORT", "")
		t.Setenv("SECURE_COOKIES", "")
		t.Setenv("DATABASE_URL", "")
		t.Setenv("JWT_SECRET", "")
		if err := os.Unsetenv("SERVER_PORT"); err != nil {
			t.Fatalf("unset SERVER_PORT: %v", err)
		}
		if err := os.Unsetenv("SECURE_COOKIES"); err != nil {
			t.Fatalf("unset SECURE_COOKIES: %v", err)
		}
		if err := os.Unsetenv("DATABASE_URL"); err != nil {
			t.Fatalf("unset DATABASE_URL: %v", err)
		}
		if err := os.Unsetenv("JWT_SECRET"); err != nil {
			t.Fatalf("unset JWT_SECRET: %v", err)
		}

		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() unexpected error: %v", err)
		}
		if cfg.Database != "postgres://localhost:5432/from_dev?sslmode=disable" {
			t.Errorf("Database = %q, want from_dev DSN", cfg.Database)
		}
		if cfg.Server.Port != 7001 {
			t.Errorf("Server.Port = %d, want 7001 from .env.dev", cfg.Server.Port)
		}
		if cfg.Auth.JWTSecret != testJWTSecret {
			t.Errorf("Auth.JWTSecret = %q, want fallback from .env", cfg.Auth.JWTSecret)
		}
		if !cfg.Auth.SecureCookies {
			t.Error("Auth.SecureCookies = false, want true fallback from .env")
		}
	})

	t.Run("shell env overrides .env.dev", func(t *testing.T) {
		clearConfigEnv(t)
		dir := t.TempDir()
		t.Chdir(dir)

		writeFile(t, filepath.Join(dir, ".env.dev"), strings.Join([]string{
			"DATABASE_URL=postgres://localhost:5432/from_dev?sslmode=disable",
			"JWT_SECRET=dev-file-secret-with-at-least-32-chars",
			"SERVER_PORT=7001",
		}, "\n"))

		t.Setenv("GO_DEV", "1")
		t.Setenv("SERVER_PORT", "9090")
		t.Setenv("DATABASE_URL", testDatabaseDSN)
		t.Setenv("JWT_SECRET", testJWTSecret)

		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() unexpected error: %v", err)
		}
		if cfg.Server.Port != 9090 {
			t.Errorf("Server.Port = %d, want 9090 from shell env", cfg.Server.Port)
		}
		if cfg.Database != testDatabaseDSN {
			t.Errorf("Database = %q, want %q from shell env", cfg.Database, testDatabaseDSN)
		}
		if cfg.Auth.JWTSecret != testJWTSecret {
			t.Errorf("Auth.JWTSecret = %q, want shell env value", cfg.Auth.JWTSecret)
		}
	})
}

func TestLoadValidationErrors(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantSub string
	}{
		{
			name: "missing DATABASE_URL",
			env: map[string]string{
				"JWT_SECRET": testJWTSecret,
			},
			wantSub: "DATABASE_URL",
		},
		{
			name: "non-postgres DSN",
			env: map[string]string{
				"DATABASE_URL": "sqlite://./test.db",
				"JWT_SECRET":   testJWTSecret,
			},
			wantSub: "PostgreSQL DSN",
		},
		{
			name: "short JWT_SECRET",
			env: map[string]string{
				"DATABASE_URL": testDatabaseDSN,
				"JWT_SECRET":   "too-short",
			},
			wantSub: "JWT_SECRET",
		},
		{
			name: "SERVER_PORT zero",
			env: map[string]string{
				"DATABASE_URL": testDatabaseDSN,
				"JWT_SECRET":   testJWTSecret,
				"SERVER_PORT":  "0",
			},
			wantSub: "SERVER_PORT",
		},
		{
			name: "SERVER_PORT too high",
			env: map[string]string{
				"DATABASE_URL": testDatabaseDSN,
				"JWT_SECRET":   testJWTSecret,
				"SERVER_PORT":  "70000",
			},
			wantSub: "SERVER_PORT",
		},
		{
			name: "non-positive ACCESS_TOKEN_TTL",
			env: map[string]string{
				"DATABASE_URL":     testDatabaseDSN,
				"JWT_SECRET":       testJWTSecret,
				"ACCESS_TOKEN_TTL": "0s",
			},
			wantSub: "ACCESS_TOKEN_TTL",
		},
		{
			name: "non-positive REFRESH_TOKEN_TTL",
			env: map[string]string{
				"DATABASE_URL":      testDatabaseDSN,
				"JWT_SECRET":        testJWTSecret,
				"REFRESH_TOKEN_TTL": "-1h",
			},
			wantSub: "REFRESH_TOKEN_TTL",
		},
		{
			name: "non-positive SESSION_CLEANUP_INTERVAL",
			env: map[string]string{
				"DATABASE_URL":             testDatabaseDSN,
				"JWT_SECRET":               testJWTSecret,
				"SESSION_CLEANUP_INTERVAL": "0m",
			},
			wantSub: "SESSION_CLEANUP_INTERVAL",
		},
		{
			name: "invalid TRUSTED_PROXIES",
			env: map[string]string{
				"DATABASE_URL":    testDatabaseDSN,
				"JWT_SECRET":      testJWTSecret,
				"TRUSTED_PROXIES": "not-an-ip",
			},
			wantSub: "TRUSTED_PROXIES",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clearConfigEnv(t)
			t.Chdir(t.TempDir())

			for k, v := range tc.env {
				t.Setenv(k, v)
			}

			_, err := Load()
			if err == nil {
				t.Fatalf("Load() succeeded, want error containing %q", tc.wantSub)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Errorf("Load() error = %q, want substring %q", err.Error(), tc.wantSub)
			}
		})
	}
}

func TestLoadCreatesLogsDir(t *testing.T) {
	clearConfigEnv(t)
	dir := t.TempDir()
	t.Chdir(dir)

	logsDir := filepath.Join(dir, "nested", "logs")
	t.Setenv("DATABASE_URL", testDatabaseDSN)
	t.Setenv("JWT_SECRET", testJWTSecret)
	t.Setenv("LOGS_DIR", logsDir)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if cfg.LogsDir != logsDir {
		t.Errorf("LogsDir = %q, want %q", cfg.LogsDir, logsDir)
	}

	info, statErr := os.Stat(logsDir)
	if statErr != nil {
		t.Fatalf("stat logs dir: %v", statErr)
	}
	if !info.IsDir() {
		t.Fatalf("%s is not a directory", logsDir)
	}
}

func TestParseProxyPrefix(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "ipv4 host", input: "10.0.0.1", want: "10.0.0.1/32"},
		{name: "ipv6 host", input: "2001:db8::1", want: "2001:db8::1/128"},
		{name: "ipv4-mapped ipv6", input: "::ffff:192.0.2.1", want: "192.0.2.1/32"},
		{name: "cidr range", input: " 192.168.1.0/24 ", want: "192.168.1.0/24"},
		{name: "invalid input", input: "not-a-prefix", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseProxyPrefix(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ParseProxyPrefix(%q) = %s, want error", tc.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseProxyPrefix(%q) unexpected error: %v", tc.input, err)
			}
			if got.String() != tc.want {
				t.Errorf("ParseProxyPrefix(%q) = %q, want %q", tc.input, got.String(), tc.want)
			}
		})
	}
}
