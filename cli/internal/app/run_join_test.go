package app

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

func TestJoinRunRereadsLockAndRecordBeforeInterrupted(t *testing.T) {
	t.Run("a run starts between the two reads", func(t *testing.T) {
		dir := t.TempDir()
		state := runstate.State{Phase: "plan", StartedAt: time.Now().UTC()}
		require.NoError(t, runstate.Write(dir, state))
		lock, err := runstate.Acquire(context.Background(), dir)
		require.NoError(t, err)
		defer func() { _ = lock.Release() }()

		info := joinRun(dir, false, state, true, nil)

		assert.True(t, info.Running)
		assert.False(t, info.Interrupted)
	})

	t.Run("a run ends between the two reads", func(t *testing.T) {
		dir := t.TempDir()
		started := time.Now().UTC().Add(-time.Minute)
		stale := runstate.State{Phase: "plan", StartedAt: started}
		ended := stale
		ended.EndedAt = started.Add(time.Second)
		ended.Result = runstate.ResultEnded
		require.NoError(t, runstate.Write(dir, ended))

		info := joinRun(dir, false, stale, true, nil)

		assert.False(t, info.Running)
		assert.False(t, info.Interrupted)
		assert.True(t, info.HasPhase)
	})

	t.Run("still interrupted without a lock", func(t *testing.T) {
		dir := t.TempDir()
		state := runstate.State{Phase: "plan", StartedAt: time.Now().UTC()}
		require.NoError(t, runstate.Write(dir, state))

		info := joinRun(dir, false, state, true, nil)

		assert.True(t, info.Interrupted)
	})
}
