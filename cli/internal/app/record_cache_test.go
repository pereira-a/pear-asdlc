package app

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/runstate"
)

func TestRecordCacheReadsOnlyOnNewStamp(t *testing.T) {
	dir := t.TempDir()
	started := time.Date(2027, 1, 2, 9, 12, 0, 0, time.UTC)
	require.NoError(t, runstate.Write(dir, runstate.State{Phase: "one1", StartedAt: started}))
	path := runstate.StatePath(dir)
	stamp, err := os.Stat(path)
	require.NoError(t, err)
	var cache recordCache

	state, exists := cache.read(dir, snapshot(dir, ""))
	require.True(t, exists)
	assert.Equal(t, "one1", state.Phase)

	require.NoError(t, runstate.Write(dir, runstate.State{Phase: "two2", StartedAt: started}))
	require.NoError(t, os.Chtimes(path, stamp.ModTime(), stamp.ModTime()))
	state, exists = cache.read(dir, snapshot(dir, ""))
	require.True(t, exists)
	assert.Equal(t, "one1", state.Phase, "the same stamp is not read again")

	require.NoError(t, os.Chtimes(path, stamp.ModTime().Add(time.Second), stamp.ModTime().Add(time.Second)))
	state, exists = cache.read(dir, snapshot(dir, ""))
	require.True(t, exists)
	assert.Equal(t, "two2", state.Phase)

	require.NoError(t, os.Remove(path))
	_, exists = cache.read(dir, snapshot(dir, ""))
	assert.False(t, exists)
	cache.reset()
	_, exists = cache.read(dir, snapshot(dir, ""))
	assert.False(t, exists)
}
