package auth

import (
	"github.com/jethroTLOU/tokigura/internal/core/database"
	"github.com/jethroTLOU/tokigura/internal/core/jwt"
	"github.com/jethroTLOU/tokigura/internal/identity/session"
	"github.com/jethroTLOU/tokigura/internal/identity/user"
	"github.com/jethroTLOU/tokigura/internal/server"
	"go.uber.org/fx"
)

var Module = fx.Module("auth",
	fx.Provide(
		func(
			u *user.Service,
			s *session.Service,
			j *jwt.Service,
			db *database.DB,
		) (userService, sessionService, jwtService, txRunner) {
			return u, s, j, db
		},
		fx.Annotate(
			NewService,
			fx.As(new(service)),
		),
		fx.Annotate(
			NewHandler,
			fx.As(new(server.Route)),
			fx.ResultTags(`group:"routes"`),
		),
	),
)
