package server

import (
	"go.uber.org/fx"

	"github.com/jethroTLOU/tokigura/internal/core/jwt"
	"github.com/jethroTLOU/tokigura/internal/server/middleware"
)

var Module = fx.Module("server",
	fx.Provide(
		New,
		func(tokens *jwt.Service) *middleware.AuthMiddleware {
			return middleware.NewAuthMiddleware(tokens)
		},
		func(cfg Config) (*middleware.CSRFMiddleware, error) {
			return middleware.NewCSRFMiddleware(cfg.AllowOrigins)
		},
	),
	fx.Invoke(RegisterRoutes),
)
