package pi_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pereira-a/pear-asdlc/cli/internal/pi"
)

func TestRunStopsWhenLogWriteFails(t *testing.T) {
	if _, err := os.Stat("/dev/full"); err != nil {
		t.Skip("needs /dev/full")
	}
	dir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "logs", "x-1.jsonl")
	require.NoError(t, os.MkdirAll(filepath.Dir(logPath), 0o755))
	require.NoError(t, os.Symlink("/dev/full", logPath))
	writeFakePi(t, `set -e
printf '{"type":"session","version":3,"id":"s1","cwd":"/tmp"}\n'
i=0
while [ $i -lt 60 ]; do
  /bin/echo '{"type":"agent_start"}'
  i=$((i + 1))
  sleep 0.05
done
`)
	start := time.Now()
	_, err := pi.Run(context.Background(), pi.Session{
		Dir: dir, Model: "provider/model", Prompt: "prompt", LogPath: logPath,
	})
	elapsed := time.Since(start)

	require.Error(t, err)
	assert.Less(t, elapsed, 2*time.Second, "pi kept working for %v with a broken log", elapsed)
}
