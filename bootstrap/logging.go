package bootstrap

import (
	"context"
	"log/slog"
	"regexp"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/support/errorjournal"
)

var accountLinkPath = regexp.MustCompile(`(/reset-password/|/register/activation/)[^\s"<>]+`)

func redactAccountLinkLogs(next slog.Handler, _ *config.Env) (slog.Handler, error) {
	return accountLinkLogHandler{next}, nil
}

// NewServer installs the process logger normally set by App.Run. Only the
// main HTTP application of a process may install the default logger.
func NewServer(options laravel.Options) (*laravel.App, error) {
	decorate := options.LogHandler
	var handler slog.Handler
	options.LogHandler = func(h slog.Handler, env *config.Env) (slog.Handler, error) {
		if decorate == nil {
			handler = h
			return h, nil
		}
		logger, err := decorate(h, env)
		handler = logger
		return logger, err
	}
	app, err := laravel.New(options)
	if err == nil && handler != nil {
		slog.SetDefault(slog.New(handler))
	}
	return app, err
}

func WithErrorJournal(writer *errorjournal.Writer) func(slog.Handler, *config.Env) (slog.Handler, error) {
	return func(next slog.Handler, env *config.Env) (slog.Handler, error) {
		return redactAccountLinkLogs(slog.NewMultiHandler(next, writer.Handler()), env)
	}
}

type accountLinkLogHandler struct {
	slog.Handler
}

func (h accountLinkLogHandler) Handle(ctx context.Context, record slog.Record) error {
	safe := slog.NewRecord(record.Time, record.Level, redactAccountLink(record.Message), record.PC)
	record.Attrs(func(attr slog.Attr) bool {
		safe.AddAttrs(redactAccountLinkAttr(attr))
		return true
	})
	return h.Handler.Handle(ctx, safe)
}

func (h accountLinkLogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	safe := make([]slog.Attr, 0, len(attrs))
	for _, attr := range attrs {
		safe = append(safe, redactAccountLinkAttr(attr))
	}
	return accountLinkLogHandler{h.Handler.WithAttrs(safe)}
}

func (h accountLinkLogHandler) WithGroup(name string) slog.Handler {
	return accountLinkLogHandler{h.Handler.WithGroup(name)}
}

func redactAccountLink(value string) string {
	return accountLinkPath.ReplaceAllString(value, "${1}[redacted]")
}

func redactAccountLinkAttr(attr slog.Attr) slog.Attr {
	switch attr.Value.Kind() {
	case slog.KindString:
		attr.Value = slog.StringValue(redactAccountLink(attr.Value.String()))
	case slog.KindGroup:
		children := make([]slog.Attr, 0, len(attr.Value.Group()))
		for _, child := range attr.Value.Group() {
			children = append(children, redactAccountLinkAttr(child))
		}
		attr.Value = slog.GroupValue(children...)
	}
	return attr
}
