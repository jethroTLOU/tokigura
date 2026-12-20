package server

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	echoMiddleware "github.com/labstack/echo/v5/middleware"
	"go.uber.org/fx"

	"github.com/jethroTLOU/tokigura/internal/core/config"
	"github.com/jethroTLOU/tokigura/internal/core/logger"
)

const (
	maxBodyBytes      = 1 << 20 // 1 MB
	requestTimeout    = 15 * time.Second
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	writeTimeout      = 20 * time.Second
	idleTimeout       = 120 * time.Second
	gracefulTimeout   = 10 * time.Second
)

type HealthChecker interface {
	Ping(ctx context.Context) error
}

type Config struct {
	Addr           string
	AllowOrigins   []string
	TrustedProxies []string
}

type Params struct {
	fx.In
	Lifecycle   fx.Lifecycle
	Config      Config
	Logger      *slog.Logger
	HealthCheck HealthChecker `optional:"true"`
}

type structValidator struct{}

func (structValidator) Validate(i any) error {
	if v, ok := i.(interface{ Validate() error }); ok {
		return v.Validate()
	}

	return nil
}

func New(p Params) (*echo.Echo, *echo.Group, error) {
	ipExtractor, err := buildIPExtractor(p.Config.TrustedProxies)
	if err != nil {
		return nil, nil, err
	}

	log := p.Logger
	if log == nil {
		log = slog.Default()
	}

	e := echo.NewWithConfig(echo.Config{
		Logger:           log,
		HTTPErrorHandler: newErrorHandler(),
		Validator:        structValidator{},
		IPExtractor:      ipExtractor,
	})

	e.Use(echoMiddleware.RequestIDWithConfig(echoMiddleware.RequestIDConfig{
		Generator: rand.Text,
		RequestIDHandler: func(c *echo.Context, requestID string) {
			req := c.Request()
			c.SetRequest(req.WithContext(logger.WithRequestID(req.Context(), requestID)))
		},
	}))

	e.Use(echoMiddleware.RequestLoggerWithConfig(echoMiddleware.RequestLoggerConfig{
		LogLatency:  true,
		LogRemoteIP: true,
		LogMethod:   true,
		LogURIPath:  true,
		LogStatus:   true,
		HandleError: true,
		LogValuesFunc: func(c *echo.Context, v echoMiddleware.RequestLoggerValues) error {
			level := slog.LevelInfo
			if v.Status >= http.StatusInternalServerError {
				level = slog.LevelError
			}

			slog.LogAttrs(c.Request().Context(), level, "http request",
				slog.String("method", v.Method),
				slog.String("path", v.URIPath),
				slog.Int("status", v.Status),
				slog.Duration("duration", v.Latency),
				slog.String("ip", v.RemoteIP),
			)

			return nil
		},
	}))

	e.Use(echoMiddleware.RecoverWithConfig(echoMiddleware.RecoverConfig{
		DisableStackAll: true,
	}))

	if len(p.Config.AllowOrigins) > 0 {
		slog.Info("Registering CORS", "allowed_origins", strings.Join(p.Config.AllowOrigins, ", "))
		e.Use(echoMiddleware.CORSWithConfig(echoMiddleware.CORSConfig{
			AllowOrigins:     p.Config.AllowOrigins,
			AllowCredentials: true,
			AllowHeaders: []string{
				echo.HeaderOrigin,
				echo.HeaderContentType,
				echo.HeaderAccept,
				echo.HeaderAuthorization,
			},
			AllowMethods: []string{
				http.MethodGet,
				http.MethodPost,
				http.MethodHead,
				http.MethodPut,
				http.MethodDelete,
				http.MethodPatch,
				http.MethodOptions,
			},
			MaxAge: 86400,
		}))
	}

	e.Use(echoMiddleware.BodyLimit(maxBodyBytes))
	e.Use(echoMiddleware.ContextTimeout(requestTimeout))

	api := e.Group("/api")
	api.GET("/health", func(c *echo.Context) error {
		if p.HealthCheck != nil {
			if pingErr := p.HealthCheck.Ping(c.Request().Context()); pingErr != nil {
				return echo.ErrServiceUnavailable.Wrap(pingErr)
			}
		}

		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	srvCtx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	p.Lifecycle.Append(fx.Hook{
		OnStart: func(startCtx context.Context) error {
			ln, listenErr := (&net.ListenConfig{}).Listen(startCtx, "tcp", p.Config.Addr)
			if listenErr != nil {
				return fmt.Errorf("listen %s: %w", p.Config.Addr, listenErr)
			}

			go func() {
				defer close(done)
				sc := echo.StartConfig{
					Listener:        ln,
					HideBanner:      true,
					GracefulTimeout: gracefulTimeout,
					BeforeServeFunc: func(s *http.Server) error {
						s.ReadHeaderTimeout = readHeaderTimeout
						s.ReadTimeout = readTimeout
						s.WriteTimeout = writeTimeout
						s.IdleTimeout = idleTimeout
						return nil
					},
				}

				if startErr := sc.Start(srvCtx, e); startErr != nil {
					slog.ErrorContext(srvCtx, "HTTP server stopped with error", "err", startErr)
				}
			}()

			return nil
		},
		OnStop: func(stopCtx context.Context) error {
			slog.InfoContext(stopCtx, "Stopping HTTP server...")
			cancel()

			select {
			case <-done:
				return nil
			case <-stopCtx.Done():
				return stopCtx.Err()
			}
		},
	})

	return e, api, nil
}

func buildIPExtractor(trusted []string) (echo.IPExtractor, error) {
	if len(trusted) == 0 {
		return echo.ExtractIPDirect(), nil
	}

	opts := make([]echo.TrustOption, 0, 3+len(trusted))
	opts = append(opts,
		echo.TrustLoopback(false),
		echo.TrustLinkLocal(false),
		echo.TrustPrivateNet(false),
	)

	for _, raw := range trusted {
		prefix, err := config.ParseProxyPrefix(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy %q: %w", raw, err)
		}

		_, ipNet, err := net.ParseCIDR(prefix.String())
		if err != nil {
			return nil, fmt.Errorf("parse CIDR %q: %w", prefix, err)
		}

		opts = append(opts, echo.TrustIPRange(ipNet))
	}

	return echo.ExtractIPFromXFFHeader(opts...), nil
}
