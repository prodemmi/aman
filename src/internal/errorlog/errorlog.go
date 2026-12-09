package errorlog

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"runtime"

	"aman/internal/monitoring"

	"github.com/getsentry/sentry-go"
	"github.com/getsentry/sentry-go/attribute"
)

// Error logs and reports a handled error. It captures a Sentry exception and
// increments avan.errors.handled (named to match the existing dashboard/alerts).
func Error(err error) {
	ErrorWith(err, "handled error")
}

func ErrorWith(err error, msg string, attrs ...any) {
	if err == nil {
		return
	}
	source, caller := callSites()
	args := append([]any{"error", err, "source", source, "caller", caller}, attrs...)
	slog.Error(msg, args...)

	monitoring.Count("aman.errors.handled", map[string]string{"source": source})

	if !monitoring.Enabled() {
		return
	}
	sentry.WithScope(func(scope *sentry.Scope) {
		scope.SetTag("source", source)
		scope.SetTag("caller", caller)
		if len(attrs) > 0 {
			scope.SetContext("fields", toMap(attrs))
		}
		sentry.CaptureException(err)
	})
	// Also emit to Sentry Logs.
	logger := sentry.NewLogger(context.Background())
	entry := logger.Error().String("source", source).String("caller", caller)
	for k, v := range toMap(attrs) {
		entry = entry.String(k, fmt.Sprint(v))
	}
	entry.String("error", err.Error()).Emit(msg)
}

// Warn logs a warning and records it as a Sentry breadcrumb/log.
func Warn(msg string, attrs ...any) {
	slog.Warn(msg, attrs...)
	if !monitoring.Enabled() {
		return
	}
	sentry.AddBreadcrumb(&sentry.Breadcrumb{
		Message:  msg,
		Level:    sentry.LevelWarning,
		Category: "app",
		Data:     toMap(attrs),
	})
	logger := sentry.NewLogger(context.Background())
	entry := logger.Warn()
	for k, v := range toMap(attrs) {
		entry = entry.String(k, fmt.Sprint(v))
	}
	entry.Emit(msg)
}

func callSites() (source, caller string) {
	// callSites(0) <- ErrorWith(1) <- [Error(2)] <- handler <- caller
	_, file, line, _ := runtime.Caller(2)
	callerSkip := 3
	if filepath.Base(filepath.Dir(file)) == "errorlog" {
		_, file, line, _ = runtime.Caller(3)
		callerSkip = 4
	}
	_, cFile, cLine, _ := runtime.Caller(callerSkip)
	return fmt.Sprintf("%s:%d", filepath.Base(file), line),
		fmt.Sprintf("%s:%d", filepath.Base(cFile), cLine)
}

func toMap(attrs []any) map[string]interface{} {
	if len(attrs) == 0 {
		return nil
	}
	out := make(map[string]interface{}, len(attrs)/2+1)
	for i := 0; i < len(attrs)-1; i += 2 {
		k, ok := attrs[i].(string)
		if !ok {
			k = fmt.Sprint(attrs[i])
		}
		out[k] = attrs[i+1]
	}
	if len(attrs)%2 == 1 {
		out["arg"] = attrs[len(attrs)-1]
	}
	return out
}

// AttrString is a tiny helper for metric/log attributes when needed.
func AttrString(k, v string) attribute.Builder { return attribute.String(k, v) }
