package runstate_test

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

func TestAcquireAndRelease(t *testing.T) {
	dir := t.TempDir()
	lock, err := runstate.Acquire(context.Background(), dir)
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(dir, "run.lock"))
	assert.Same(t, lock.File(), lock.File())

	held, err := runstate.Held(dir)
	require.NoError(t, err)
	assert.True(t, held)

	require.NoError(t, lock.Release())
	held, err = runstate.Held(dir)
	require.NoError(t, err)
	assert.False(t, held)
	assert.FileExists(t, filepath.Join(dir, "run.lock"), "the lock file stays")
	require.NoError(t, lock.Release(), "a second release does nothing")
}

func TestHeldDoesNotCreateFile(t *testing.T) {
	dir := t.TempDir()
	held, err := runstate.Held(dir)
	require.NoError(t, err)
	assert.False(t, held)
	_, statErr := os.Stat(filepath.Join(dir, "run.lock"))
	assert.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestHeldReadersDoNotBlockEachOther(t *testing.T) {
	dir := t.TempDir()
	lock, err := runstate.Acquire(context.Background(), dir)
	require.NoError(t, err)
	defer func() { _ = lock.Release() }()

	done := make(chan bool, 2)
	for range 2 {
		go func() {
			held, err := runstate.Held(dir)
			if err == nil {
				done <- held
				return
			}
			done <- false
		}()
	}
	for range 2 {
		select {
		case held := <-done:
			assert.True(t, held)
		case <-time.After(time.Second):
			t.Fatal("Held blocked")
		}
	}
}

func TestAcquireRefusesWhileHeld(t *testing.T) {
	dir := t.TempDir()
	lock, err := runstate.Acquire(context.Background(), dir)
	require.NoError(t, err)
	defer func() { _ = lock.Release() }()

	start := time.Now()
	_, err = runstate.Acquire(context.Background(), dir)

	require.ErrorIs(t, err, runstate.ErrHeld)
	assert.GreaterOrEqual(t, time.Since(start), 900*time.Millisecond)
	assert.Less(t, time.Since(start), 3*time.Second)
}

func TestAcquireStopsWithContext(t *testing.T) {
	dir := t.TempDir()
	lock, err := runstate.Acquire(context.Background(), dir)
	require.NoError(t, err)
	defer func() { _ = lock.Release() }()

	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = runstate.Acquire(ctx, dir)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(start), 500*time.Millisecond)
}

func TestReaderForTwoHundredMillisecondsDoesNotStopStart(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "run.lock")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	require.NoError(t, err)
	require.NoError(t, syscall.Flock(int(file.Fd()), syscall.LOCK_SH))
	released := make(chan struct{})
	go func() {
		time.Sleep(200 * time.Millisecond)
		_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
		_ = file.Close()
		close(released)
	}()

	start := time.Now()
	lock, err := runstate.Acquire(context.Background(), dir)
	elapsed := time.Since(start)
	<-released

	require.NoError(t, err)
	defer func() { _ = lock.Release() }()
	assert.GreaterOrEqual(t, elapsed, 150*time.Millisecond)
	assert.Less(t, elapsed, time.Second)
}

func TestProcessStart(t *testing.T) {
	got := runstate.ProcessStart(os.Getpid())
	require.NotEmpty(t, got)
	_, err := strconv.ParseUint(got, 10, 64)
	require.NoError(t, err)
	fields := strings.Fields(got)
	assert.Len(t, fields, 1, "the start time is one field")
	assert.Empty(t, runstate.ProcessStart(0))
}
