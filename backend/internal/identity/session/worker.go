package session

import (
	"context"
	"log/slog"
	"time"

	"go.uber.org/fx"
)

const cleanupTimeout = 30 * time.Second

func startCleanupWorker(lc fx.Lifecycle, s *Service, cfg Config) {
	interval := cfg.CleanupInterval
	if interval <= 0 {
		interval = defaultCleanupInterval
	}

	workerCtx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			slog.InfoContext(ctx, "Starting session cleanup worker...", "interval", interval)
			go func() {
				defer close(done)

				ticker := time.NewTicker(interval)
				defer ticker.Stop()

				deleteExpired(workerCtx, s)

				for {
					select {
					case <-ticker.C:
						deleteExpired(workerCtx, s)
					case <-workerCtx.Done():
						return
					}
				}
			}()

			return nil
		},
		OnStop: func(stopCtx context.Context) error {
			slog.InfoContext(stopCtx, "Stopping session cleanup worker...")
			cancel()

			select {
			case <-done:
				return nil
			case <-stopCtx.Done():
				return stopCtx.Err()
			}
		},
	})
}

func deleteExpired(parent context.Context, s *Service) {
	ctx, cancel := context.WithTimeout(parent, cleanupTimeout)
	defer cancel()

	if err := s.DeleteExpired(ctx); err != nil {
		slog.ErrorContext(ctx, "failed to clean up expired sessions", "err", err)
		return
	}

	slog.DebugContext(ctx, "cleaned up expired sessions")
}
