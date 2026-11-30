package helm

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/pkg/errors"
	"github.com/replicatedhq/replicated-sdk/pkg/k8sutil"
	"github.com/replicatedhq/replicated-sdk/pkg/logger"
	"helm.sh/helm/v4/pkg/action"
)

var cfg *action.Configuration

func init() {
	if !IsHelmManaged() {
		return // not running in a helm environment
	}

	cfg = new(action.Configuration)
	// helm v4 dropped the log-callback argument from Init and defaults its
	// embedded LogHolder to a discard logger. Route helm's structured logs
	// to the SDK debug logger, as the v3 Init(logger.Debugf) callback did.
	// SetLogger must run before Init: Init passes cfg.Logger().Handler() to
	// the kube client and storage drivers it constructs.
	cfg.SetLogger(sdkLogHandler{})

	if err := cfg.Init(k8sutil.ProxyBypassRESTClientGetter(k8sutil.KubernetesConfigFlags), GetReleaseNamespace(), GetHelmDriver()); err != nil {
		panic(errors.Wrap(err, "failed to init helm action config"))
	}
}

// sdkLogHandler adapts the SDK debug logger to the slog.Handler interface
// expected by helm v4's action.Configuration (via its embedded LogHolder).
type sdkLogHandler struct{}

func (sdkLogHandler) Enabled(context.Context, slog.Level) bool {
	return true
}

func (sdkLogHandler) Handle(_ context.Context, r slog.Record) error {
	attrs := make([]string, 0, r.NumAttrs())
	r.Attrs(func(a slog.Attr) bool {
		attrs = append(attrs, fmt.Sprintf("%s=%v", a.Key, a.Value))
		return true
	})
	if len(attrs) == 0 {
		logger.Debugf("%s", r.Message)
	} else {
		logger.Debugf("%s %s", r.Message, strings.Join(attrs, " "))
	}
	return nil
}

func (h sdkLogHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h sdkLogHandler) WithGroup(string) slog.Handler      { return h }
