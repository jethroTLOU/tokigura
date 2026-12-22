package main

import (
	"go.uber.org/fx"

	"github.com/jethroTLOU/tokigura/internal/core/config"
	"github.com/jethroTLOU/tokigura/internal/core/database"
	"github.com/jethroTLOU/tokigura/internal/core/jwt"
	"github.com/jethroTLOU/tokigura/internal/core/logger"
	"github.com/jethroTLOU/tokigura/internal/identity/auth"
	"github.com/jethroTLOU/tokigura/internal/identity/session"
	"github.com/jethroTLOU/tokigura/internal/identity/user"
	"github.com/jethroTLOU/tokigura/internal/server"
)

type moduleConfigs struct {
	fx.Out

	Logger   logger.Config
	Server   server.Config
	Database database.Config
	Jwt      jwt.Config
	Session  session.Config
	Auth     auth.Config
}

func main() {
	app := fx.New(
		config.Module,
		fx.Provide(
			provideModuleConfigs,
			func(db *database.DB) server.HealthChecker { return db },
		),
		logger.Module,
		database.Module,
		jwt.Module,
		server.Module,
		user.Module,
		session.Module,
		auth.Module,
	)

	app.Run()
}

func provideModuleConfigs(cfg *config.Config) moduleConfigs {
	return moduleConfigs{
		Logger: logger.Config{
			LogsDir: cfg.LogsDir,
			Debug:   cfg.Debug || config.IsDevMode(),
		},
		Server: server.Config{
			Addr:           cfg.Server.Addr(),
			AllowOrigins:   cfg.Server.AllowOrigins,
			TrustedProxies: cfg.Server.TrustedProxies,
		},
		Database: database.Config{
			DSN: cfg.Database,
		},
		Jwt: jwt.Config{
			Secret:         cfg.Auth.JWTSecret,
			Issuer:         config.AppName(),
			AccessTokenTTL: cfg.Auth.AccessTokenTTL,
		},
		Session: session.Config{
			TTL:             cfg.Auth.RefreshTokenTTL,
			CleanupInterval: cfg.Session.CleanupInterval,
		},
		Auth: auth.Config{
			SecureCookies: cfg.Auth.SecureCookies,
		},
	}
}
