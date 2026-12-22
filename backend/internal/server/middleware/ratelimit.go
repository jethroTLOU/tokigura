package middleware

import (
	"time"

	"github.com/labstack/echo/v5"
	echoMiddleware "github.com/labstack/echo/v5/middleware"

	"github.com/jethroTLOU/tokigura/internal/core/apperr"
)

func RateLimit(maxRequests int, window time.Duration) echo.MiddlewareFunc {
	if maxRequests <= 0 {
		maxRequests = 1
	}

	if window <= 0 {
		window = time.Minute
	}

	expiresIn := max(window*3, 3*time.Minute)
	store := echoMiddleware.NewRateLimiterMemoryStoreWithConfig(
		echoMiddleware.RateLimiterMemoryStoreConfig{
			Rate:      float64(maxRequests) / window.Seconds(),
			Burst:     maxRequests,
			ExpiresIn: expiresIn,
		},
	)

	return echoMiddleware.RateLimiterWithConfig(echoMiddleware.RateLimiterConfig{
		Store: store,
		DenyHandler: func(_ *echo.Context, _ string, _ error) error {
			return apperr.TooManyRequests("RATE_LIMIT_EXCEEDED", "Too many requests")
		},
	})
}
