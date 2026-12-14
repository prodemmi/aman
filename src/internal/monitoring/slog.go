package monitoring

import (
	"context"
	"log/slog"
	"os"

	"github.com/getsentry/sentry-go"
)

// sentryHandler forwards warn+ slog records to Sentry while delegating all
// output to the wrapped handler, so stdout/stderr logs are unchanged.
type sentryHandler struct {
	next slog.Handler
}

func NewSentryHandler(next slog.Handler) slog.Handler {
	return &sentryHandler{next: next}
}

// SetupSlog installs the Sentry-forwarding handler as the default slog logger.
// The wrapped handler writes straight to stderr: delegating to
// slog.Default().Handler() routes through the std log package, which bridges
// back into slog and can deadlock on the std log mutex.
func SetupSlog() {
	next := slog.NewTextHandler(os.Stderr, nil)
	slog.SetDefault(slog.New(NewSentryHandler(next)))
}

func (h *sentryHandler) Enabled(ctx context.Context, l slog.Level) bool {
	return h.next.Enabled(ctx, l)
}

func (h *sentryHandler) Handle(ctx context.Context, r slog.Record) error {
	if enabled && r.Level >= slog.LevelWarn {
		hub := sentry.CurrentHub().Clone()
		hub.WithScope(func(scope *sentry.Scope) {
			if r.Level >= slog.LevelError {
				scope.SetLevel(sentry.LevelError)
			} else {
				scope.SetLevel(sentry.LevelWarning)
			}
			attrs := map[string]interface{}{}
			r.Attrs(func(a slog.Attr) bool {
				attrs[a.Key] = a.Value.Any()
				return true
			})
			if len(attrs) > 0 {
				scope.SetContext("slog", attrs)
			}
			hub.CaptureMessage(r.Message)
		})
	}
	return h.next.Handle(ctx, r)
}

func (h *sentryHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &sentryHandler{next: h.next.WithAttrs(attrs)}
}

func (h *sentryHandler) WithGroup(name string) slog.Handler {
	return &sentryHandler{next: h.next.WithGroup(name)}
}
