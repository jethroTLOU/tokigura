package auth

import (
	"go.uber.org/fx"

	"github.com/jethroTLOU/tokigura/internal/server"
)

var Module = fx.Module("auth",
	fx.Provide(
		NewService,
		fx.Annotate(
			NewHandler,
			fx.As(new(server.Route)),
			fx.ResultTags(`group:"routes"`),
		),
	),
)
