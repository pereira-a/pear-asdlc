package worktree

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLockRepoWaitsAndStopsWithContext(t *testing.T) {
	target, err := Dir(t.TempDir(), "M9")
	require.NoError(t, err)
	first, err := lockRepo(context.Background(), target)
	require.NoError(t, err)
	released := false
	defer func() {
		if !released {
			first.Release()
		}
	}()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		second, err := lockRepo(ctx, target)
		if second != nil {
			second.Release()
		}
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("second lock returned before the first was released: %v", err)
	case <-time.After(120 * time.Millisecond):
	}
	cancel()
	select {
	case err := <-done:
		assert.ErrorIs(t, err, context.Canceled)
	case <-time.After(time.Second):
		t.Fatal("lockRepo did not stop with the context")
	}

	first.Release()
	released = true
	second, err := lockRepo(context.Background(), target)
	require.NoError(t, err)
	second.Release()
}
