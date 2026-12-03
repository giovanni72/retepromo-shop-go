package bootstrap

import (
	"context"
	"log/slog"
	"regexp"

	"go.laravel.com/config"
)

var passwordResetPath = regexp.MustCompile(`(/reset-password/)[^\s]+`)

func redactPasswordResetLogs(next slog.Handler, _ *config.Env) (slog.Handler, error) {
	return passwordResetLogHandler{next}, nil
}

type passwordResetLogHandler struct {
	slog.Handler
}

func (h passwordResetLogHandler) Handle(ctx context.Context, record slog.Record) error {
	record.Message = passwordResetPath.ReplaceAllString(record.Message, "${1}[redacted]")
	return h.Handler.Handle(ctx, record)
}

func (h passwordResetLogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return passwordResetLogHandler{h.Handler.WithAttrs(attrs)}
}

func (h passwordResetLogHandler) WithGroup(name string) slog.Handler {
	return passwordResetLogHandler{h.Handler.WithGroup(name)}
}
