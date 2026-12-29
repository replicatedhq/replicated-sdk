package apiserver

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cenkalti/backoff/v7"
	"github.com/stretchr/testify/require"
)

// TestBootstrapWithRetry_RetriesUntilSuccess verifies transient bootstrap
// failures are retried without limit while the context is live, as v4
// RetryNotify did: no default attempt or elapsed-time cap stops the loop
// early (WithMaxElapsedTime(0)).
func TestBootstrapWithRetry_RetriesUntilSuccess(t *testing.T) {
	attempts := 0
	err := bootstrapWithRetry(context.Background(), func() error {
		attempts++
		if attempts < 50 {
			return errors.New("transient bootstrap failure")
		}
		return nil
	}, time.Millisecond)
	require.NoError(t, err)
	require.Equal(t, 50, attempts)
}

// TestBootstrapWithRetry_PermanentErrorSurfacesRealError verifies that when
// bootstrap fails permanently, the returned error wraps the real bootstrap
// error (for the Fatal log) and is not misclassified as cancellation.
func TestBootstrapWithRetry_PermanentErrorSurfacesRealError(t *testing.T) {
	attempts := 0
	bootstrapErr := errors.New("license is expired")
	err := bootstrapWithRetry(context.Background(), func() error {
		attempts++
		return backoff.Permanent(bootstrapErr)
	}, time.Millisecond)
	require.Error(t, err)
	require.ErrorIs(t, err, bootstrapErr)
	require.False(t, bootstrapCancelled(err))
	require.Equal(t, 1, attempts)
}

// TestBootstrapWithRetry_PreCancelledContextStopsImmediately verifies that a
// pre-cancelled caller context still allows exactly one attempt (v7 Retry
// checks the context only between attempts, never before the first) and then
// stops the loop without waiting the full backoff period, classifying the
// result as graceful shutdown rather than a bootstrap failure.
func TestBootstrapWithRetry_PreCancelledContextStopsImmediately(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	attempts := 0
	err := bootstrapWithRetry(ctx, func() error {
		attempts++
		return errors.New("transient bootstrap failure")
	}, time.Hour)
	require.Error(t, err)
	require.Equal(t, 1, attempts)
	require.True(t, bootstrapCancelled(err))
}

// TestBootstrapWithRetry_CancellationStopsLoopAndKeepsLastError verifies the
// shutdown path: cancelling the context mid-retry stops the loop (attempts
// stop increasing, so shutdown cannot hang the process), the result is
// classified as graceful shutdown, and the returned RetryError still carries
// the last real bootstrap error rather than a bare "context canceled".
func TestBootstrapWithRetry_CancellationStopsLoopAndKeepsLastError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())

	attempts := 0
	bootstrapErr := errors.New("apiserver not ready yet")
	err := bootstrapWithRetry(ctx, func() error {
		attempts++
		if attempts >= 3 {
			cancel()
		}
		return bootstrapErr
	}, 10*time.Millisecond)
	require.Error(t, err)
	require.True(t, bootstrapCancelled(err))

	var retryErr *backoff.RetryError
	require.ErrorAs(t, err, &retryErr)
	require.ErrorIs(t, retryErr.LastErr, bootstrapErr)

	// The loop must have stopped shortly after cancellation rather than
	// retrying forever.
	require.LessOrEqual(t, attempts, 4)
}
