package pi_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/pi"
)

func TestLastSession(t *testing.T) {
	older := time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 12, 28, 16, 0, 0, 0, time.UTC)

	t.Run("newest log gives id and modification time", func(t *testing.T) {
		dir := t.TempDir()
		writeSessionLog(t, dir, "plan-20261228T150000Z.jsonl", `{"type":"session","id":"s-old"}`+"\n", older)
		writeSessionLog(t, dir, "plan-20261228T160000Z.jsonl", `{"type":"session","id":"s-new"}`+"\n", newer)

		got, err := pi.LastSession(dir, "plan")

		require.NoError(t, err)
		assert.Equal(t, "s-new", got.ID)
		assert.True(t, got.LastRun.Equal(newer), "LastRun is %v, want %v", got.LastRun, newer)
	})

	t.Run("newest log is empty", func(t *testing.T) {
		dir := t.TempDir()
		writeSessionLog(t, dir, "plan-20261228T150000Z.jsonl", `{"type":"session","id":"s-old"}`+"\n", older)
		writeSessionLog(t, dir, "plan-20261228T160000Z.jsonl", "", newer)

		got, err := pi.LastSession(dir, "plan")

		require.NoError(t, err)
		assert.Equal(t, "s-old", got.ID)
		assert.True(t, got.LastRun.Equal(older), "LastRun is %v, want %v", got.LastRun, older)
	})

	t.Run("newest log has no header", func(t *testing.T) {
		dir := t.TempDir()
		writeSessionLog(t, dir, "plan-20261228T150000Z.jsonl", `{"type":"session","id":"s-old"}`+"\n", older)
		writeSessionLog(t, dir, "plan-20261228T160000Z.jsonl", `{"type":"agent_start"}`+"\n", newer)

		got, err := pi.LastSession(dir, "plan")

		require.NoError(t, err)
		assert.Equal(t, "s-old", got.ID)
		assert.True(t, got.LastRun.Equal(older), "LastRun is %v, want %v", got.LastRun, older)
	})

	t.Run("log of another phase does not count", func(t *testing.T) {
		dir := t.TempDir()
		writeSessionLog(t, dir, "research-20261228T160000Z.jsonl", `{"type":"session","id":"s-research"}`+"\n", newer)

		got, err := pi.LastSession(dir, "plan")

		require.NoError(t, err)
		assert.Equal(t, pi.SavedSession{}, got)
	})

	t.Run("missing folder", func(t *testing.T) {
		got, err := pi.LastSession(filepath.Join(t.TempDir(), "missing"), "plan")

		require.NoError(t, err)
		assert.Equal(t, pi.SavedSession{}, got)
	})
}

// writeSessionLog writes a log file and sets its modification time.
func writeSessionLog(t *testing.T, dir, name, content string, mtime time.Time) {
	t.Helper()

	require.NoError(t, os.MkdirAll(dir, 0o755))
	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	require.NoError(t, os.Chtimes(path, mtime, mtime))
}
