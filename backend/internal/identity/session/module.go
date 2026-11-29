package session

import "go.uber.org/fx"

var Module = fx.Module("session",
	fx.Provide(
		NewService,
		fx.Annotate(
			NewRepository,
			fx.As(new(repository)),
		),
	),
	fx.Invoke(startCleanupWorker),
)
