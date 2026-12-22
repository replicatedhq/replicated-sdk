package apiserver

import (
	"errors"
	"testing"
	"time"

	"github.com/cenkalti/backoff/v7"
	"github.com/stretchr/testify/require"
)

// TestBootstrapWithRetry_RetriesUntilSuccess verifies transient bootstrap
// failures are retried without limit, as v4 RetryNotify did: the operation
// eventually succeeds and no default attempt or elapsed-time cap stops the
// loop early.
func TestBootstrapWithRetry_RetriesUntilSuccess(t *testing.T) {
	attempts := 0
	err := bootstrapWithRetry(func() error {
		attempts++
		if attempts < 50 {
			return errors.New("transient bootstrap failure")
		}
		return nil
	}, time.Millisecond)
	require.NoError(t, err)
	require.Equal(t, 50, attempts)
}

// TestBootstrapWithRetry_FirstAttemptAlwaysRuns pins the v4 semantics that a
// retry-stopping condition cannot skip the operation before its first run;
// v7 Retry driven by context.Background() is never cancelled, unlike a
// pre-cancelled caller context.
func TestBootstrapWithRetry_FirstAttemptAlwaysRuns(t *testing.T) {
	attempts := 0
	err := bootstrapWithRetry(func() error {
		attempts++
		return nil
	}, time.Second)
	require.NoError(t, err)
	require.Equal(t, 1, attempts)
}

// TestBootstrapWithRetry_PermanentErrorSurfacesRealError verifies that when
// bootstrap fails permanently, the returned error wraps the real bootstrap
// error (for the Fatal log) rather than a context or retry-machinery error.
func TestBootstrapWithRetry_PermanentErrorSurfacesRealError(t *testing.T) {
	attempts := 0
	bootstrapErr := errors.New("license is expired")
	err := bootstrapWithRetry(func() error {
		attempts++
		return backoff.Permanent(bootstrapErr)
	}, time.Millisecond)
	require.Error(t, err)
	require.ErrorIs(t, err, bootstrapErr)
	require.Equal(t, 1, attempts)
}
