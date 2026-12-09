package monitoring

import (
	"context"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/getsentry/sentry-go/attribute"
)

var enabled bool

// Init initializes Sentry from environment variables. No-op when SENTRY_DSN is unset.
// Env: SENTRY_DSN, APP_ENV/SENTRY_ENVIRONMENT, SENTRY_TRACES_SAMPLE_RATE.
func Init() {
	dsn := os.Getenv("SENTRY_DSN")
	if dsn == "" {
		slog.Info("sentry disabled: SENTRY_DSN is not set")
		return
	}

	environment := os.Getenv("APP_ENV")
	if environment == "" {
		environment = os.Getenv("SENTRY_ENVIRONMENT")
	}

	tracesSampleRate := 0.1
	if v := os.Getenv("SENTRY_TRACES_SAMPLE_RATE"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			slog.Warn("invalid SENTRY_TRACES_SAMPLE_RATE, using default", "value", v, "default", tracesSampleRate)
		} else {
			tracesSampleRate = f
		}
	}

	err := sentry.Init(sentry.ClientOptions{
		Dsn:              dsn,
		Environment:      environment,
		EnableTracing:    true,
		TracesSampleRate: tracesSampleRate,
		AttachStacktrace: true,
	})
	if err != nil {
		slog.Error("failed to initialize sentry", "error", err)
		return
	}

	enabled = true
	slog.Info("sentry initialized", "environment", environment, "traces_sample_rate", tracesSampleRate)
}

func Enabled() bool { return enabled }

func Flush(timeout time.Duration) {
	if enabled {
		sentry.Flush(timeout)
	}
}

func Count(name string, attrs map[string]string) {
	if !enabled {
		return
	}
	sentry.NewMeter(context.Background()).Count(name, 1, sentry.WithAttributes(builders(attrs)...))
}

func Distribution(name string, value float64, attrs map[string]string) {
	if !enabled {
		return
	}
	sentry.NewMeter(context.Background()).Distribution(name, value, sentry.WithAttributes(builders(attrs)...))
}

func builders(attrs map[string]string) []attribute.Builder {
	out := make([]attribute.Builder, 0, len(attrs))
	for k, v := range attrs {
		out = append(out, attribute.String(k, v))
	}
	return out
}
