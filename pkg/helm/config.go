package helm

import (
	"context"
	"log/slog"

	"github.com/pkg/errors"
	"github.com/replicatedhq/replicated-sdk/pkg/k8sutil"
	"github.com/replicatedhq/replicated-sdk/pkg/logger"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"helm.sh/helm/v4/pkg/action"
)

var cfg *action.Configuration

// slogHandler routes helm v4's log/slog output into the SDK's zap logger.
// helm v4's action.Configuration no longer accepts a log function in Init;
// it derives its loggers from the slog.Handler set on the Configuration,
// and a zero-value Configuration discards all log output, so a handler must
// be set explicitly.
type slogHandler struct {
	zap *zap.Logger
}

var _ slog.Handler = &slogHandler{}

// Enabled reports whether the wrapped zap logger accepts records at the
// mapped level; level filtering stays owned by the SDK logger.
func (h *slogHandler) Enabled(_ context.Context, level slog.Level) bool {
	return h.zap.Core().Enabled(slogLevelToZap(level))
}

// Handle writes a slog record to the wrapped zap logger.
func (h *slogHandler) Handle(_ context.Context, r slog.Record) error {
	fields := make([]zap.Field, 0, r.NumAttrs())
	r.Attrs(func(a slog.Attr) bool {
		fields = append(fields, zap.Any(a.Key, a.Value.Any()))
		return true
	})
	h.zap.Log(slogLevelToZap(r.Level), r.Message, fields...)
	return nil
}

// WithAttrs returns a handler whose records carry the given attributes.
func (h *slogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	fields := make([]zap.Field, 0, len(attrs))
	for _, a := range attrs {
		fields = append(fields, zap.Any(a.Key, a.Value.Any()))
	}
	return &slogHandler{zap: h.zap.With(fields...)}
}

// WithGroup returns a handler that names the wrapped zap logger.
func (h *slogHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	return &slogHandler{zap: h.zap.Named(name)}
}

// slogLevelToZap maps slog levels onto zap levels.
func slogLevelToZap(level slog.Level) zapcore.Level {
	switch {
	case level >= slog.LevelError:
		return zapcore.ErrorLevel
	case level >= slog.LevelWarn:
		return zapcore.WarnLevel
	case level >= slog.LevelInfo:
		return zapcore.InfoLevel
	default:
		return zapcore.DebugLevel
	}
}

func init() {
	if !IsHelmManaged() {
		return // not running in a helm environment
	}

	cfg = &action.Configuration{}
	// Set the handler before Init so the clients and the storage driver
	// that Init creates log through the SDK logger.
	cfg.SetLogger(&slogHandler{zap: logger.Underlying().Named("helm")})
	if err := cfg.Init(k8sutil.ProxyBypassRESTClientGetter(k8sutil.KubernetesConfigFlags), GetReleaseNamespace(), GetHelmDriver()); err != nil {
		panic(errors.Wrap(err, "failed to init helm action config"))
	}
}
