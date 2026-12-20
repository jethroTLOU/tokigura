package logger

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"go.uber.org/fx"
	"gopkg.in/natefinch/lumberjack.v2"
)

type Config struct {
	LogsDir string
	Debug   bool
}

type (
	requestIDCtxKey struct{}
	userIDCtxKey    struct{}
)

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDCtxKey{}, id)
}

func RequestID(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(requestIDCtxKey{}).(string)
	return id, ok
}

func WithUserID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, userIDCtxKey{}, id)
}

func UserID(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(userIDCtxKey{}).(string)
	return id, ok
}

type contextHandler struct {
	next slog.Handler
}

func (h *contextHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *contextHandler) Handle(ctx context.Context, r slog.Record) error {
	reqID, hasReqID := RequestID(ctx)
	userID, hasUserID := UserID(ctx)
	if (hasReqID && reqID != "") || (hasUserID && userID != "") {
		r = r.Clone()
		if hasReqID && reqID != "" {
			r.AddAttrs(slog.String("request_id", reqID))
		}
		if hasUserID && userID != "" {
			r.AddAttrs(slog.String("user_id", userID))
		}
	}
	return h.next.Handle(ctx, r)
}

func (h *contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &contextHandler{next: h.next.WithAttrs(attrs)}
}

func (h *contextHandler) WithGroup(name string) slog.Handler {
	return &contextHandler{next: h.next.WithGroup(name)}
}

func New(lc fx.Lifecycle, cfg Config) *slog.Logger {
	log, closer := Init(cfg.LogsDir, cfg.Debug)
	if closer != nil {
		lc.Append(fx.Hook{
			OnStop: func(_ context.Context) error {
				return closer.Close()
			},
		})
	}
	return log
}

func Init(logDir string, debug bool) (*slog.Logger, io.Closer) {
	level := slog.LevelInfo
	if debug {
		level = slog.LevelDebug
	}

	var (
		writer io.Writer = os.Stdout
		closer io.Closer
	)

	if dir := strings.TrimSpace(logDir); dir != "" {
		logWriter := &lumberjack.Logger{
			Filename:   filepath.Join(dir, "app.log"),
			MaxSize:    50,
			MaxBackups: 5,
			MaxAge:     30,
			Compress:   true,
		}
		writer = io.MultiWriter(os.Stdout, logWriter)
		closer = logWriter
	}

	baseHandler := slog.NewTextHandler(writer, &slog.HandlerOptions{
		Level: level,
	})

	log := slog.New(&contextHandler{next: baseHandler})
	slog.SetDefault(log)

	return log, closer
}
