package session

import (
	"context"
	"log/slog"
	"time"

	"go.uber.org/fx"
)

func startCleanupWorker(lc fx.Lifecycle, s *Service) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	lc.Append(fx.Hook{
		OnStart: func(_ context.Context) error {
			slog.Info("Starting session cleanup worker...")
			go func() {
				defer close(done)

				ticker := time.NewTicker(24 * time.Hour)
				defer ticker.Stop()

				deleteExpired(ctx, s)

				for {
					select {
					case <-ticker.C:
						deleteExpired(ctx, s)
					case <-ctx.Done():
						return
					}
				}
			}()
			return nil
		},
		OnStop: func(stopCtx context.Context) error {
			slog.Info("Stopping session cleanup worker...")
			cancel()

			select {
			case <-done:
			case <-stopCtx.Done():
				return stopCtx.Err()
			}
			return nil
		},
	})
}

func deleteExpired(ctx context.Context, s *Service) {
	if err := s.DeleteExpired(ctx); err != nil {
		slog.ErrorContext(ctx, "failed to clean up expired sessions", "err", err)
	} else {
		slog.DebugContext(ctx, "cleaned up expired sessions")
	}
}
